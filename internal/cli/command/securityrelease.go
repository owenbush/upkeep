package command

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/release"
	"github.com/owenbush/upkeep/internal/security"
	"github.com/owenbush/upkeep/internal/workflow"
)

// SecurityReleaser builds a security release's commit from a checkout and
// pushes it. adapter.ReleasePusher in production.
type SecurityReleaser interface {
	PrepareSecurityRelease(request adapter.SecurityReleaseRequest) (*adapter.PreparedSecurityRelease, error)
	PushSecurityRelease(prepared *adapter.PreparedSecurityRelease, push adapter.ReleasePush, branch string) error
}

// defaultSecurityMessage is the commit message: it says a security release
// happened and nothing about what it fixes, as the Security Team asks.
const defaultSecurityMessage = "Security fix"

// securityReleaseNow is the clock the release window is read from; a
// variable so a test can stand at a given time.
var securityReleaseNow = time.Now

// NewSecurityRelease builds security:release (#106, step 3).
func NewSecurityRelease(
	clients cli.GitlabClients, issues IssueClients, prompts func(*cobra.Command) cli.Prompt, releaser SecurityReleaser,
) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security:release <version>",
		Short: "Release the fix in the security checkout you are standing in",
		Long: `Applies the fix in the security checkout holding the current directory to the
public project's release branch, as one commit with a generic message, and
pushes that commit and its tag together.

  cd <the security checkout>
  upkeep security:release 2.0.5
  upkeep security:release 2.0.5 --dry-run

Run it only once the Security Team has given the go-ahead. The fix is the
checkout's last commit: everything it has that the release branch does not,
squashed, so the fork's own history and commit messages stay private. Commit
the fix first, and push it to the fork so the commit released is the commit
reviewed; upkeep warns when the checkout's branch is ahead of the fork.

Needs no token: the fix comes from the checkout on this machine, the release
branch is cloned anonymously, and the push is over SSH, as release does. The
version follows release's rules, and the line's branch must already exist.

Warns, without refusing, outside the usual window (a Tuesday after 17:00 UTC)
and when the fix includes test files, which the Security Team asks to be
committed after the advisory. Shows the commit before pushing and asks; needs a
person at a terminal, and has no --yes. --dry-run builds and shows the commit,
and pushes nothing. Ends with the link for creating the release on drupal.org,
where "Security update" must be ticked.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesRemote,
		Credential: cli.CredentialNone,
	})
	cli.AddCockpit(cmd)
	cmd.Flags().String("message", defaultSecurityMessage,
		"The commit message; keep it generic, it is public before the advisory is")
	cmd.Flags().Bool("dry-run", false, "Build and show the commit, and push nothing")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runSecurityRelease(cmd, clients, issues, prompts, releaser, args[0])
	})

	return cmd
}

func runSecurityRelease(
	cmd *cobra.Command, clients cli.GitlabClients, issues IssueClients,
	prompts func(*cobra.Command) cli.Prompt, releaser SecurityReleaser, versionName string,
) (int, error) {
	prompt := prompts(cmd)
	if !prompt.Interactive() {
		return 0, errors.New(
			"security:release needs a person at a terminal, and has no --yes: it publishes a " +
				"security fix, which only the maintainer decides, with the Security Team's go-ahead. " +
				"Run it yourself, in your own terminal",
		)
	}
	if releaser == nil {
		return 0, errors.New("this build of upkeep has no way to push a release")
	}

	dir, err := workingDirectory()
	if err != nil {
		return 0, err
	}
	fork, err := forkHolding(dir)
	if err != nil {
		return 0, err
	}
	version, err := release.Parse(versionName)
	if err != nil {
		return 0, err
	}
	message := strings.TrimSpace(cli.Flag(cmd, "message"))
	if message == "" {
		return 0, errors.New("--message is empty; the commit needs a message, and a generic one")
	}

	plan, err := planSecurityRelease(cmd, clients, fork, version)
	if err != nil {
		return 0, err
	}

	prepared, err := releaser.PrepareSecurityRelease(adapter.SecurityReleaseRequest{
		Checkout: dir,
		FetchURL: adapter.HTTPSURL(plan.project.PathWithNamespace),
		Branch:   plan.branch,
		Tip:      plan.sha,
		Message:  message,
		Building: func() { cli.Progressf(cmd, "Building the release commit") },
	})
	if err != nil {
		return 0, err
	}
	defer prepared.Remove()

	describeSecurityRelease(cmd, plan, prepared, message)
	warnAboutSecurityRelease(cmd, prepared)

	if cli.Switched(cmd, "dry-run") {
		fmt.Fprintln(cmd.ErrOrStderr(), "\nDry run: nothing was pushed.")

		return workflow.OK, nil
	}
	question := fmt.Sprintf("Push this commit to %s of %s, with tag %s?",
		plan.branch, plan.project.PathWithNamespace, plan.version.Name)
	if prompt.Choose(question, releaseAnswers) != "yes" {
		fmt.Fprintln(cmd.ErrOrStderr(), "Nothing was pushed.")

		return workflow.OK, nil
	}

	push := adapter.ReleasePush{
		FetchURL: adapter.HTTPSURL(plan.project.PathWithNamespace),
		PushURL:  plan.project.SSHURL,
		SHA:      prepared.SHA,
		Tag:      plan.version.Name,
	}
	if err := releaser.PushSecurityRelease(prepared, push, plan.branch); err != nil {
		return 0, err
	}

	stderr := cmd.ErrOrStderr()
	fmt.Fprintf(stderr, "\nPushed %s to %s and tagged it %s.\n", short(prepared.SHA), plan.branch, plan.version.Name)
	link := "https://www.drupal.org/project/" + plan.project.Path
	if nid, known := issues.Issues().ProjectNid(plan.project.Path); known {
		link = fmt.Sprintf("https://www.drupal.org/node/add/project-release/%d", nid)
	}
	fmt.Fprintf(stderr, "Create the release on drupal.org, choosing tag %s, and tick \"Security update\". "+
		"Keep the notes to the advisory link; the Security Team publishes the advisory:\n  %s\n",
		plan.version.Name, link)

	return workflow.OK, nil
}

// forkHolding is the private fork whose checkout holds dir, read from its
// remotes. A directory in no security checkout is a refusal naming where to
// stand.
func forkHolding(dir string) (security.Fork, error) {
	remote := security.PrivateForkRemote(dir)
	if remote == "" {
		return security.Fork{}, errors.New(
			"security:release runs in the security checkout holding the fix, and this directory " +
				"is not inside one. cd into the checkout (the path upkeep security:checkout printed)",
		)
	}
	_, url, _ := strings.Cut(remote, " ")

	return security.ParseFork(url)
}

// planSecurityRelease applies release's rules to the public project: the
// version is new on its line, and the line's branch exists. A security fix is
// released on a line people are already using, so creating one is refused
// rather than offered.
func planSecurityRelease(
	cmd *cobra.Command, clients cli.GitlabClients, fork security.Fork, version release.Version,
) (releasePlan, error) {
	client := cli.ReadingClient(cmd, clients)
	project, failure := client.Project(notesProjectPath(cmd, fork.Module))
	if failure != nil {
		return releasePlan{}, fmt.Errorf("project lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	plan := releasePlan{version: version, project: *project}
	if project.SSHURL == "" {
		return plan, fmt.Errorf("GitLab advertised no SSH URL for %s, so there is nowhere to push to",
			project.PathWithNamespace)
	}

	tags, failure := client.Tags(*project)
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

	branches, failure := client.BranchNames(*project)
	if failure != nil {
		return plan, fmt.Errorf("branch list failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	branch, exists := version.Branch(branches)
	if !exists {
		return plan, fmt.Errorf("%s has no branch %s for %s. A security release goes on a line that "+
			"already exists; create a new line with upkeep release after the advisory",
			project.PathWithNamespace, strings.Join(version.Branches(), " or "), version.Name)
	}
	plan.branch = branch

	tip, failure := client.CommitSHA(*project, branch)
	if failure != nil {
		return plan, fmt.Errorf("branch lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
	}
	plan.sha = tip

	return plan, nil
}

// describeSecurityRelease is what will be pushed, said before it is. It goes
// to the terminal of the person about to push, and names files: nothing here
// leaves the machine.
func describeSecurityRelease(
	cmd *cobra.Command, plan releasePlan, prepared *adapter.PreparedSecurityRelease, message string,
) {
	fmt.Fprintf(cmd.ErrOrStderr(),
		"Security release %s of %s\n  Tag:     %s\n  Commit:  %s (%q)\n  On:      %s, at its tip %s\n"+
			"  Fix:     %s in the checkout\n  Push to: %s\n\n%s\n",
		plan.version.Name, plan.project.PathWithNamespace, plan.version.Name, prepared.SHA, message,
		plan.branch, short(plan.sha), short(prepared.Fix), plan.project.SSHURL, prepared.Stat)
}

// warnAboutSecurityRelease says what a person should stop and think about,
// and refuses none of it: the go-ahead and the judgement are theirs.
func warnAboutSecurityRelease(cmd *cobra.Command, prepared *adapter.PreparedSecurityRelease) {
	if prepared.Unpushed {
		cli.Warnf(cmd, "the checkout's commit %s is on no branch of the fork (as of git's last "+
			"fetch), so the Security Team cannot have reviewed it. Push it to the fork first if it "+
			"should be.", short(prepared.Fix))
	}
	if prepared.Upstream != "" {
		cli.Warnf(cmd, "the checkout's commit %s is not the tip of its branch in the fork, which is "+
			"at %s, so it may not be the fix the Security Team reviewed. Pull first if it should be.",
			short(prepared.Fix), short(prepared.Upstream))
	}
	if tests := testFiles(prepared.Files); len(tests) > 0 {
		cli.Warnf(cmd, "the fix includes tests (%s). The Security Team asks for tests that reveal the "+
			"exploit to be committed after the advisory, not with the fix.", strings.Join(tests, ", "))
	}
	now := securityReleaseNow().UTC()
	if now.Weekday() != time.Tuesday || now.Hour() < 17 {
		cli.Warnf(cmd, "it is %s UTC. Security releases usually go out on a Tuesday after 17:00 UTC, "+
			"on the day agreed with the Security Team. Push only with their go-ahead.",
			now.Format("Monday 15:04"))
	}
}

// testFiles are the paths that look like tests: under a tests directory, or
// a PHPUnit class.
func testFiles(files []string) []string {
	tests := []string{}
	for _, file := range files {
		if strings.HasSuffix(file, "Test.php") || strings.HasPrefix(file, "tests/") ||
			strings.Contains(file, "/tests/") {
			tests = append(tests, file)
		}
	}

	return tests
}
