package command

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/notes"
	"github.com/owenbush/upkeep/internal/release"
	"github.com/owenbush/upkeep/internal/workflow"
)

// ReleasePusher pushes a release tag, and the branch to create with it.
// adapter.ReleasePusher in production; the seam keeps git out of the tests
// that are about what is pushed rather than how.
type ReleasePusher interface {
	PushRelease(push adapter.ReleasePush) error
}

// releaseAnswers are the prompt's answers. The first is the default, taken
// on an empty reply, so it is the one that does nothing.
var releaseAnswers = []string{"no", "yes"}

// NewRelease builds the release command (#87).
//
// Cutting a release was three hand-typed git commands — branch, tag, push —
// with drupal.org's rules held in somebody's head: a tag on its own line's
// branch, newer than the last one there, at that branch's tip. This holds the
// rules and shows exactly what will be pushed before anything is.
//
// It stops at the tag. The release node on drupal.org is created in the
// browser, so the command ends by printing the link to do that with and the
// notes to paste into it, as HTML — drafted by the same code as `release:notes`.
func NewRelease(clients cli.GitlabClients, issues IssueClients, prompts func(*cobra.Command) cli.Prompt,
	pusher ReleasePusher,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release <module> <version>",
		Short: "Tag a release on drupal.org: check the version, push the tag, print the notes",
		Long: `Tags a release of a module on git.drupalcode.org, after checking it against
drupal.org's rules, and prints the link for creating the release node with the
release notes ready to paste.

  upkeep release liquid_voting 2.1.3
  upkeep release liquid_voting 2.2.0 --ref=2.1.x
  upkeep release liquid_voting 2.1.3 --dry-run

The version must be newer than the latest release on its line, and is tagged
on that line's branch — X.Y.Z on X.Y.x (or X.x), 8.x-1.5 on 8.x-1.x — at the
branch's tip. When the branch does not exist yet, --ref names the commit to
create it from, and the branch and tag are pushed together.

Shows the tag, commit, branch and draft notes first. The notes go to stdout as
HTML for the release node's body (as notes --format=html writes them);
everything else goes to stderr. Pushes over SSH, as publish does, and needs no
token and no environment.

This writes to drupal.org under your name, so it asks before pushing, and with
no terminal to ask at it refuses unless --yes is passed. --dry-run checks and
shows everything and pushes nothing.`,
		Args: cobra.ExactArgs(2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesRemote,
		Credential: cli.CredentialNone,
	})
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)
	addWriteConfirmation(cmd, "pushing a release tag")
	cmd.Flags().String("ref", "",
		"Commit, tag or branch to create the release branch from, when it does not exist yet")
	cmd.Flags().Bool("dry-run", false, "Check and show everything, and push nothing")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runRelease(cmd, clients, issues, prompts, pusher, args[0], args[1])
	})

	return cmd
}

// releasePlan is what a release will push, decided before anything is.
type releasePlan struct {
	version   release.Version
	project   gitlab.Project
	branch    string
	newBranch bool
	sha       string
}

func runRelease(
	cmd *cobra.Command, clients cli.GitlabClients, issues IssueClients,
	prompts func(*cobra.Command) cli.Prompt, pusher ReleasePusher, moduleName, versionName string,
) (int, error) {
	version, err := release.Parse(versionName)
	if err != nil {
		return 0, err
	}
	dryRun, confirmed := cli.Switched(cmd, "dry-run"), cli.Switched(cmd, "yes")
	// The gate, asked before any request as publish asks it before the
	// credential: a caller told the wrong refusal fixes the wrong thing. Asked
	// of the prompt rather than of stdin directly, as merge does, because the
	// prompt is what will have to be answered — and it is the same terminal
	// test underneath.
	var prompt cli.Prompt
	if !dryRun && !confirmed {
		prompt = prompts(cmd)
		if !prompt.Interactive() {
			return 0, fmt.Errorf(
				"Releasing %s pushes a tag to drupal.org, and there is no terminal here to confirm at. "+
					"Re-run with --yes if that is what you meant, or --dry-run to see what it would push",
				versionName)
		}
	}

	// Every read is anonymous; the push is SSH.
	client := cli.ReadingClient(cmd, clients)
	project, failure := client.Project(notesProjectPath(cmd, moduleName))
	if failure != nil {
		return 0, fmt.Errorf("project lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	plan, err := planRelease(cmd, client, *project, version)
	if err != nil {
		return 0, err
	}

	warnAboutPipeline(cmd, client, plan)

	span := noteRange{branch: plan.branch, head: plan.sha, target: plan.branch}
	if plan.newBranch {
		// A new branch has no merge requests of its own yet: what it releases
		// was merged into whichever branch --ref came from, and history decides.
		span.target = ""
	}
	draft, err := draftNotes(client, plan.project, moduleName, span)
	if err != nil {
		return 0, err
	}

	describeRelease(cmd, plan)
	// HTML, because the one place these are pasted is the release node.
	printDraft(cmd, draft, notes.HTML)

	if dryRun {
		fmt.Fprintln(cmd.ErrOrStderr(), "\nDry run: nothing was pushed.")

		return workflow.OK, nil
	}
	if !confirmed {
		question := "Push tag " + plan.version.Name + " to " + plan.project.PathWithNamespace
		if plan.newBranch {
			question += " and create branch " + plan.branch
		}
		if prompt.Choose(question+"?", releaseAnswers) != "yes" {
			fmt.Fprintln(cmd.ErrOrStderr(), "Nothing was pushed.")

			return workflow.OK, nil
		}
	}

	return pushRelease(cmd, issues, pusher, plan)
}

// planRelease applies drupal.org's rules to the project as it stands: the
// version is new on its line, and the commit is the tip of the branch it goes
// on, or — the branch not existing — the commit --ref names.
func planRelease(
	cmd *cobra.Command, client *gitlab.Client, project gitlab.Project, version release.Version,
) (releasePlan, error) {
	plan := releasePlan{version: version, project: project}

	if project.SSHURL == "" {
		return plan, fmt.Errorf("GitLab advertised no SSH URL for %s, so there is nowhere to push to",
			project.PathWithNamespace)
	}

	tags, failure := client.Tags(project)
	if failure != nil {
		return plan, fmt.Errorf("tag list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	if err := version.Check(names); err != nil {
		return plan, err
	}

	branches, failure := client.BranchNames(project)
	if failure != nil {
		return plan, fmt.Errorf("branch list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	branch, exists := version.Branch(branches)
	plan.branch, plan.newBranch = branch, !exists

	ref := cli.Flag(cmd, "ref")
	if !exists && ref == "" {
		return plan, fmt.Errorf(
			"%s has no branch %s for %s. Pass --ref=<commit, tag or branch> to create it from that commit "+
				"(for a new minor, usually the tip of the previous line's branch)",
			project.PathWithNamespace, strings.Join(version.Branches(), " or "), version.Name)
	}

	if exists {
		tip, failure := client.CommitSHA(project, branch)
		if failure != nil {
			return plan, fmt.Errorf("branch lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
		}
		plan.sha = tip
	}
	if ref != "" {
		sha, failure := client.CommitSHA(project, ref)
		if failure != nil {
			return plan, fmt.Errorf("--ref lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
		}
		// drupal.org releases a branch's tip: a tag behind it would publish a
		// release that leaves out commits the branch already has.
		if exists && sha != plan.sha {
			return plan, fmt.Errorf(
				"%s already exists, and a release is tagged at its tip (%s), not at %s (%s). "+
					"Leave out --ref to release the tip",
				branch, short(plan.sha), ref, short(sha))
		}
		plan.sha = sha
	}

	return plan, nil
}

// warnAboutPipeline says when the commit's CI is not clean, including the jobs
// allowed to fail: drupal.org's phpcs and phpstan are, so a green pipeline is
// not the same as a clean one. Never a refusal — releasing over a known
// warning is the maintainer's call — and a pipeline that cannot be read is
// said rather than guessed at.
func warnAboutPipeline(cmd *cobra.Command, client *gitlab.Client, plan releasePlan) {
	pipeline, failure := client.CommitPipeline(plan.project, plan.sha)
	if failure != nil {
		cli.Warnf(cmd, "could not read CI for %s [%s]: %s", short(plan.sha), failure.ShortCode(), failure.Message)

		return
	}
	if pipeline == nil {
		cli.Warnf(cmd, "no CI pipeline has run on %s.", short(plan.sha))

		return
	}

	jobs, failure := client.PipelineJobs(*pipeline)
	if failure != nil {
		cli.Warnf(cmd, "could not read the jobs of pipeline %d [%s]: %s",
			pipeline.ID, failure.ShortCode(), failure.Message)

		return
	}
	failed := []string{}
	for _, job := range jobs {
		if !job.Failed() {
			continue
		}
		if job.AllowFailure {
			failed = append(failed, job.Name+" (allowed to fail)")
		} else {
			failed = append(failed, job.Name)
		}
	}
	if len(failed) > 0 {
		cli.Warnf(cmd, "CI on %s has failed jobs: %s — %s",
			short(plan.sha), strings.Join(failed, ", "), pipeline.WebURL)
	} else if pipeline.RawStatus != "success" {
		cli.Warnf(cmd, "CI on %s is %s, not success — %s", short(plan.sha), pipeline.RawStatus, pipeline.WebURL)
	}
}

// describeRelease is what will be pushed, said before it is.
func describeRelease(cmd *cobra.Command, plan releasePlan) {
	branch := plan.branch + " (its tip)"
	if plan.newBranch {
		branch = plan.branch + " (new — created at this commit)"
	}

	fmt.Fprintf(cmd.ErrOrStderr(),
		"Release %s of %s\n  Tag:     %s\n  Commit:  %s\n  Branch:  %s\n  Push to: %s\n\nRelease notes:\n\n",
		plan.version.Name, plan.project.PathWithNamespace, plan.version.Name, plan.sha, branch, plan.project.SSHURL)
}

// pushRelease pushes, and then says where to create the release node.
func pushRelease(cmd *cobra.Command, issues IssueClients, pusher ReleasePusher, plan releasePlan) (int, error) {
	if pusher == nil {
		return 0, errors.New("this build of upkeep has no way to push a release")
	}

	push := adapter.ReleasePush{
		FetchURL: adapter.HTTPSURL(plan.project.PathWithNamespace),
		PushURL:  plan.project.SSHURL,
		SHA:      plan.sha,
		Tag:      plan.version.Name,
	}
	if plan.newBranch {
		push.NewBranch = plan.branch
	}
	if err := pusher.PushRelease(push); err != nil {
		return 0, err
	}

	stderr := cmd.ErrOrStderr()
	fmt.Fprintf(stderr, "\nPushed tag %s at %s", plan.version.Name, short(plan.sha))
	if plan.newBranch {
		fmt.Fprintf(stderr, " and created branch %s", plan.branch)
	}
	fmt.Fprintln(stderr, ".")

	// The release node is drupal.org's and the API is read-only, so this is a
	// link, not a write.
	link := "https://www.drupal.org/project/" + plan.project.Path
	if nid, known := issues.Issues().ProjectNid(plan.project.Path); known {
		link = fmt.Sprintf("https://www.drupal.org/node/add/project-release/%d", nid)
	}
	fmt.Fprintf(stderr, "Create the release on drupal.org, choosing tag %s, and paste the notes above:\n  %s\n",
		plan.version.Name, link)

	return workflow.OK, nil
}

// short is a commit's abbreviated SHA, for messages.
func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}

	return sha
}
