package command

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/patches"
	"github.com/owenbush/upkeep/internal/workflow"
)

// NewMrDiff builds the mr:diff command.
//
// Reading the change is the part of a review upkeep did not do: `mr:check`
// gives a verdict and `mr:review` a running site, and the code itself meant a
// browser. This prints GitLab's own diff for the merge request — the one its
// Changes tab shows and its inline comments attach to — from the API,
// anonymously, with no environment.
func NewMrDiff(clients cli.GitlabClients, reviews ReviewOpener) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mr:diff <module> <mr>",
		Short: "Print a merge request's changes as a unified diff",
		Long: `Prints a merge request's changes as GitLab shows them: the contributor's
branch against where it was cut. Needs no token and no environment.

  upkeep mr:diff pathauto 191
  upkeep mr:diff pathauto 191 | delta

stdout is the diff and nothing else, so it pipes into any diff viewer.
This is the change as written; mr:check tests it merged into the current
target, which can differ when the target has moved on.

With --review it opens the merge request in self-review instead, where you
write comments on its lines, and saves them for mr:comment to post:

  upkeep mr:diff pathauto 191 --review
  upkeep mr:comment pathauto 191 --from <the file it names>

Running --review again on the same merge request continues that review.`,
		Args: cobra.ExactArgs(2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesNothing,
		Credential: cli.CredentialNone,
	})
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)
	cmd.Flags().Bool("review", false,
		"Open the merge request in self-review to write comments on its lines, for mr:comment to post")
	cmd.Flags().String("output", "",
		"With --review, where to save the review (default: <cockpit>/reviews/<module>/mr-<mr>.xml)")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		if cli.Switched(cmd, "review") {
			return runMrReviewInTool(cmd, clients, reviews, args[0], args[1])
		}
		if cli.Flag(cmd, "output") != "" {
			return 0, errors.New("--output names where a review is saved, so it goes with --review")
		}

		return runMrDiff(cmd, clients, args[0], args[1])
	})

	return cmd
}

func runMrDiff(cmd *cobra.Command, clients cli.GitlabClients, moduleName, rawIID string) (int, error) {
	path, err := resolveProjectPath(cmd, moduleName)
	if err != nil {
		return 0, err
	}
	iid, err := cli.MrIID(rawIID)
	if err != nil {
		return 0, err
	}

	client := cli.ReadingClient(cmd, clients)
	project, failure := client.Project(path)
	if failure != nil {
		return 0, fmt.Errorf("%s could not be read: %s", path, failure.Message)
	}

	diff, failure := client.MergeRequestDiff(*project, iid)
	if failure != nil {
		return 0, fmt.Errorf("the diff of MR !%d of %s could not be read: %s", iid, path, failure.Message)
	}

	return printDiff(cmd, diff, fmt.Sprintf("MR !%d has no changes.", iid))
}

// NewPatchDiff builds the patch:diff command.
//
// The patch file is already a diff, so this is the patch surface's choice of
// file (--file, --latest, or a prompt) and its cached download, printed.
// Nothing is applied and no environment is needed: whether it still applies
// is patch:check's question.
func NewPatchDiff(surface PatchSurface) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "patch:diff <module> <issue>",
		Short: "Print a drupal.org issue's patch",
		Long: `Prints a patch from a drupal.org issue, choosing among several the way
patch:apply does. Needs no token and no environment.

  upkeep patch:diff pathauto 3628857
  upkeep patch:diff pathauto 3628857 --latest | delta

stdout is the patch and nothing else.`,
		Args: cobra.ExactArgs(2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesNothing,
		Credential: cli.CredentialNone,
	})
	cmd.Flags().String("file", "",
		"Print this exact attachment by filename instead of choosing (e.g. 3597808-9-d11.patch)")
	cmd.Flags().String("url", "", "Fetch the patch from this URL instead of the issue's attachments")
	cmd.Flags().Bool("latest", false,
		"Take the newest patch without asking, even when the issue carries several")
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runPatchDiff(cmd, surface, args[0], args[1])
	})

	return cmd
}

func runPatchDiff(cmd *cobra.Command, surface PatchSurface, moduleName, rawNid string) (int, error) {
	where, err := cli.Cockpit(cmd)
	if err != nil {
		return 0, err
	}
	modules, err := cli.Modules(where)
	if err != nil {
		return 0, err
	}
	module, err := cli.ResolveModule(where, modules, moduleName)
	if err != nil {
		return 0, err
	}

	issue, err := requireIssue(cmd, surface.Issues, module.Name, rawNid)
	if err != nil {
		return 0, err
	}
	patch, err := choosePatch(cmd, surface, issue)
	if err != nil {
		return 0, err
	}

	cli.Progressf(cmd, "Patch: %s", patches.Describe(patch))
	localPath, err := patches.NewFetcher(surface.Downloader, where.PatchCachePath()).
		Fetch(issue.Nid, patch.Name, patch.URL)
	if err != nil {
		return 0, err
	}

	contents, err := os.ReadFile(localPath)
	if err != nil {
		return 0, fmt.Errorf("the downloaded patch could not be read: %w", err)
	}

	return printDiff(cmd, string(contents), fmt.Sprintf("%s is empty.", patch.Name))
}

// printDiff writes a diff to stdout, coloured only on a terminal.
//
// Coloured by line prefix alone, the way git does, so piping into a viewer
// that colours for itself gets the bytes as they came. An empty diff says so
// on stderr rather than printing nothing, which would read as a failure.
func printDiff(cmd *cobra.Command, diff, emptyMessage string) (int, error) {
	if strings.TrimSpace(diff) == "" {
		cli.Progressf(cmd, "%s", emptyMessage)

		return workflow.OK, nil
	}

	palette := cli.NewPalette(cli.IsTerminal(cmd.OutOrStdout()))
	lines := strings.SplitAfter(diff, "\n")
	for _, line := range lines {
		cli.Printf(cmd, "%s", paintDiffLine(palette, line))
	}
	if !strings.HasSuffix(diff, "\n") {
		cli.Println(cmd, "")
	}

	return workflow.OK, nil
}

// paintDiffLine colours one line of a unified diff by its prefix. The
// newline stays outside the colour so a terminal never carries it over.
func paintDiffLine(palette cli.Palette, line string) string {
	text := strings.TrimSuffix(line, "\n")
	newline := line[len(text):]

	switch {
	case strings.HasPrefix(text, "+++"), strings.HasPrefix(text, "---"),
		strings.HasPrefix(text, "diff --git"), strings.HasPrefix(text, "index "):
		return palette.Paint(cli.Grey, text) + newline
	case strings.HasPrefix(text, "@@"):
		return palette.Paint(cli.Cyan, text) + newline
	case strings.HasPrefix(text, "+"):
		return palette.Paint(cli.Green, text) + newline
	case strings.HasPrefix(text, "-"):
		return palette.Paint(cli.Red, text) + newline
	}

	return line
}
