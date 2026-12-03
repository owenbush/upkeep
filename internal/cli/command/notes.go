package command

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/config"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/notes"
	"github.com/owenbush/upkeep/internal/workflow"
)

// NewNotes builds the notes command.
//
// Drafts release notes for a module: what merged since its last tag, as
// paste-ready Markdown or HTML on stdout.
//
// Strictly read-only, and deliberately so: tagging is `release`'s job, which
// drafts its notes through the same draftNotes. There are no tag or release
// flags here — this drafts the text a human reads, edits and publishes.
func NewNotes(clients cli.GitlabClients) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release:notes <module>",
		Short: "Draft paste-ready release notes: merged MRs since the branch's last tag",
		Long: `Drafts release notes for a module — every merge request merged into a
release branch since the last tag on that branch, on stdout ready to paste into
a release.

  upkeep release:notes pathauto
  upkeep release:notes liquid_voting --branch=2.0.x
  upkeep release:notes liquid_voting --format=html
  upkeep release:notes project/conditions_helper > notes.md

--format=html is the body of a drupal.org release node: h3, ul, li and a only,
the tags drupal.org's release text format keeps, with titles and names escaped.
It leaves out the heading — drupal.org shows the project, version and date —
and says the range it covers on stderr instead.

What is new is decided by git history: a merge request is listed when the
commit it landed as is in <last tag>..<branch>. Without --branch the newest
release branch (2.1.x over 2.0.x, 2.x over 8.x-1.x) is used, falling back to
the project's default branch; the heading names the branch either way.

Drafts; it never tags (upkeep release does that). The module is resolved
through the cockpit registry when there is one, and taken as a project path
when there is not.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesNothing,
		Credential: cli.CredentialNone,
	})
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)
	cmd.Flags().String("branch", "",
		"Release branch to draft for (default: the newest release branch, else the default branch)")
	cmd.Flags().String("format", string(notes.Markdown), "Output format: markdown or html (drupal.org's release node)")
	_ = cmd.RegisterFlagCompletionFunc("format",
		func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			names := make([]string, 0, len(notes.Formats))
			for _, format := range notes.Formats {
				names = append(names, string(format))
			}

			return names, cobra.ShellCompDirectiveNoFileComp
		})

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runNotes(cmd, clients, args[0])
	})

	return cmd
}

func runNotes(cmd *cobra.Command, clients cli.GitlabClients, moduleName string) (int, error) {
	// Checked before any request: a typo should not cost a round of reads.
	format, err := notes.ParseFormat(cli.Flag(cmd, "format"))
	if err != nil {
		return 0, err
	}

	projectPath := notesProjectPath(cmd, moduleName)

	// Read-only, so no credential is required: git.drupalcode.org serves a
	// public project's tags and merged merge requests anonymously.
	client := cli.ReadingClient(cmd, clients)

	project, failure := client.Project(projectPath)
	if failure != nil {
		return 0, fmt.Errorf("project lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	branch, err := notesBranch(cmd, client, *project)
	if err != nil {
		return 0, err
	}

	// The module as it was asked for, not the project path: the heading names
	// the thing being released, and "project/pathauto" is where it lives.
	draft, err := draftNotes(client, *project, moduleName, noteRange{branch: branch, head: branch, target: branch})
	if err != nil {
		return 0, err
	}

	printDraft(cmd, draft, format)

	return workflow.OK, nil
}

// printDraft writes a draft out. Markdown is whole on stdout. HTML is only the
// body, which is what gets pasted, so what it covers goes to stderr — and
// nothing merged leaves stdout empty rather than pasting an empty list.
func printDraft(cmd *cobra.Command, draft notes.Draft, format notes.Format) {
	if format == notes.Markdown {
		cli.Println(cmd, draft.Markdown())

		return
	}
	fmt.Fprintln(cmd.ErrOrStderr(), draft.Context())
	if body := draft.HTML(); body != "" {
		cli.Println(cmd, body)
	}
}

// noteRange is what a draft covers: the history up to head, headed as branch,
// counting merge requests that targeted target ("" for any).
//
// notes drafts a branch as it stands, so all three are the branch. A release
// cutting a new branch from a commit drafts up to that commit, under the
// branch it is creating, from merge requests that targeted wherever the
// commit came from — which is why the three are separate.
type noteRange struct {
	branch, head, target string
}

// draftNotes renders the release notes for a range.
//
// The boundary is the newest tag in head's history, not the newest tag: a
// module with two release lines tags both, and 2.0.x's last tag says nothing
// about what is new on 2.1.x. Undated tags cannot be ordered and are left
// out.
func draftNotes(client *gitlab.Client, project gitlab.Project, module string, span noteRange) (notes.Draft, error) {
	tags, failure := client.Tags(project)
	if failure != nil {
		return notes.Draft{}, fmt.Errorf("tag list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	var latest gitlab.Tag
	tagged := false
	for _, tag := range notes.TagsNewestFirst(tags) {
		reachable, failure := client.TagReachable(project, tag.Name, span.head)
		if failure != nil {
			return notes.Draft{}, fmt.Errorf("tag history check failed [%s]: %s", failure.ShortCode(), failure.Message)
		}
		if reachable {
			latest, tagged = tag, true

			break
		}
	}

	merged, err := mergedSinceTag(client, project, span, latest, tagged)
	if err != nil {
		return notes.Draft{}, err
	}

	return notes.NewGenerator(config.BotPatternForCore("")).
		Generate(module, span.branch, latest, tagged, merged), nil
}

// mergedSinceTag is what merged into branch after tag: the merge requests
// whose commits are in tag..branch.
//
// History decides, not dates. The merge request that produced a tagged commit
// is updated at or after that commit's date, so a date boundary always listed
// the release's own last change as new (#86). Dates still bound the listing —
// a day before the tag's commit, because a commit's date is the committer's
// clock — and the history filter does the deciding.
func mergedSinceTag(
	client *gitlab.Client, project gitlab.Project, span noteRange, tag gitlab.Tag, tagged bool,
) ([]gitlab.MergeRequest, error) {
	if !tagged {
		merged, failure := client.MergedInto(project, span.target, time.Time{})
		if failure != nil {
			return nil, fmt.Errorf("merged-MR list failed [%s]: %s", failure.ShortCode(), failure.Message)
		}

		return merged, nil
	}

	shas, failure := client.CommitsBetween(project, tag.Name, span.head)
	if failure != nil {
		return nil, fmt.Errorf("commit list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	if len(shas) == 0 {
		return nil, nil
	}

	merged, failure := client.MergedInto(project, span.target, tag.CreatedAt.Add(-commitClockSkew))
	if failure != nil {
		return nil, fmt.Errorf("merged-MR list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	return notes.InHistory(merged, shas), nil
}

// commitClockSkew is how far before a tag's commit date the merged listing
// starts. A commit's date comes from whoever made it, so it can run ahead of
// the server that later records the merge.
const commitClockSkew = 24 * time.Hour

// notesBranch is the release branch to draft from: --branch when given, which
// must exist, else the newest release line (notes.ReleaseBranch).
func notesBranch(cmd *cobra.Command, client *gitlab.Client, project gitlab.Project) (string, error) {
	names, failure := client.BranchNames(project)
	if failure != nil {
		return "", fmt.Errorf("branch list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	named := cli.Flag(cmd, "branch")
	if named == "" {
		return notes.ReleaseBranch(names, project.DefaultBranch), nil
	}
	for _, name := range names {
		if name == named {
			return named, nil
		}
	}

	return "", fmt.Errorf("%s has no branch %q", project.PathWithNamespace, named)
}

// notesProjectPath is the GitLab project to draft from.
//
// The registry's path wins where there is one; otherwise the argument *is* the
// project path. This is the one place a missing registry is not an error —
// `upkeep release:notes project/conditions_helper` is a supported way to run this from
// anywhere, so a cockpit that cannot be read means the argument stands as
// given rather than that the command cannot proceed.
func notesProjectPath(cmd *cobra.Command, moduleName string) string {
	where, err := cli.Cockpit(cmd)
	if err != nil {
		return moduleName
	}
	// Checked rather than relying on an unreadable registry yielding an empty
	// map: the two are the same answer here today, and they are the same
	// answer by coincidence rather than by contract.
	modules, err := cli.Modules(where)
	if err != nil {
		return moduleName
	}
	if module, registered := modules[moduleName]; registered {
		return module.Project
	}

	return moduleName
}
