package command

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/workflow"
)

// issueCreateAnswers are the prompt's answers; the first, taken on an empty
// reply, creates nothing.
var issueCreateAnswers = []string{"no", "yes"}

// NewIssueCreate builds issue:create (#89).
//
// An agent working a module finds problems worth an issue of their own, and
// upkeep could read and change issues but not open one. Where the project's
// issues live decides what "open one" can mean:
//
//   - **GitLab** — created through the API, under the maintainer's name, so
//     it is an outward write: gated like publish, confirmed at a prompt.
//   - **drupal.org** — api-d7 is read-only, so nothing can be created. The
//     command prints the create-issue link and the text to paste, and exits 0:
//     it did what can be done, and an exit 1 would read as the issue having
//     failed. No gate, because nothing is written.
//
// Which one is drupal.org's own statement (IssueSource.IssuesOnGitLab), never
// inferred, and an unreadable answer is said rather than guessed at.
func NewIssueCreate(clients cli.GitlabClients, issues IssueClients, prompts func(*cobra.Command) cli.Prompt) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue:create <module>",
		Short: "Open an issue: created on GitLab, or a ready-to-paste link for drupal.org",
		Long: `Opens an issue for a module, wherever the project keeps its issues.

  upkeep issue:create helper --title "Add a date-only widget" --body-file issue.md
  upkeep issue:create pathauto --title "Alias cache is not cleared" --body "Steps: ..."

For a project whose issues are on GitLab the issue is created, after showing
what will be created and asking; with no terminal to ask at it refuses unless
--yes is passed. --dry-run shows it and creates nothing. Needs a GitLab token.

For a project still on drupal.org's issue queue nothing can be created —
drupal.org's API is read-only — so it prints the create-issue link on stdout
and the title and body to paste, and needs no token.

stdout is the issue's URL, or the link to create it.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesRemote,
		Credential: cli.CredentialRequired,
	})
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)
	addWriteConfirmation(cmd, "creating an issue")
	cmd.Flags().String("title", "", "The issue's title (required)")
	cmd.Flags().String("body", "", "The issue's description")
	cmd.Flags().String("body-file", "", "Read the issue's description from this file instead")
	cmd.Flags().Bool("dry-run", false, "Show what would be created, and create nothing")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runIssueCreate(cmd, clients, issues, prompts, args[0])
	})

	return cmd
}

func runIssueCreate(
	cmd *cobra.Command, clients cli.GitlabClients, issues IssueClients,
	prompts func(*cobra.Command) cli.Prompt, moduleName string,
) (int, error) {
	title := strings.TrimSpace(cli.Flag(cmd, "title"))
	if title == "" {
		return 0, fmt.Errorf("an issue needs a title: pass --title")
	}
	body, err := issueBody(cmd)
	if err != nil {
		return 0, err
	}

	project, failure := cli.ReadingClient(cmd, clients).Project(notesProjectPath(cmd, moduleName))
	if failure != nil {
		return 0, fmt.Errorf("project lookup failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	onGitLab, known := issues.Issues().IssuesOnGitLab(project.Path)
	if !onGitLab {
		if !known {
			cli.Warnf(cmd, "could not read where %s keeps its issues, so this assumes drupal.org's "+
				"issue queue. If they have moved to GitLab, open the issue at %s/-/issues/new",
				project.Path, project.WebURL)
		}

		return draftDrupalOrgIssue(cmd, project.Path, title, body)
	}

	stderr := cmd.ErrOrStderr()
	fmt.Fprintf(stderr, "Issue for %s (on GitLab)\n  Title: %s\n", project.PathWithNamespace, title)
	if body == "" {
		fmt.Fprintln(stderr, "  Body:  (none)")
	} else {
		fmt.Fprintf(stderr, "  Body:\n%s\n", indent(body, "    "))
	}

	if cli.Switched(cmd, "dry-run") {
		fmt.Fprintln(stderr, "\nDry run: nothing was created.")

		return workflow.OK, nil
	}

	// The gate, then the credential, then the question: nobody being there is
	// a more basic refusal than a missing token. Asked of the prompt, as merge
	// and release do, because the prompt is what has to be answered.
	confirmed := cli.Switched(cmd, "yes")
	prompt := prompts(cmd)
	if !confirmed && !prompt.Interactive() {
		return 0, fmt.Errorf(
			"creating an issue on %s writes to drupal.org's GitLab under your name, and there is no "+
				"terminal here to confirm at. Re-run with --yes if that is what you meant, or --dry-run "+
				"to see what it would create", project.PathWithNamespace)
	}
	client, err := cli.WritingClient(cmd, clients)
	if err != nil {
		return 0, err
	}
	if !confirmed && prompt.Choose("Create this issue on "+project.PathWithNamespace+"?", issueCreateAnswers) != "yes" {
		fmt.Fprintln(stderr, "Nothing was created.")

		return workflow.OK, nil
	}

	created, failure := client.CreateIssue(*project, title, body)
	if failure != nil {
		return 0, fmt.Errorf("creating the issue failed [%s]: %s", failure.ShortCode(), failure.Message)
	}

	fmt.Fprintf(stderr, "Created #%d.\n", created.Nid)
	cli.Println(cmd, created.URL)

	return workflow.OK, nil
}

// draftDrupalOrgIssue is everything that can be done for a drupal.org queue:
// the form to open and the text to put in it.
func draftDrupalOrgIssue(cmd *cobra.Command, machineName, title, body string) (int, error) {
	stderr := cmd.ErrOrStderr()
	fmt.Fprintf(stderr,
		"%s keeps its issues on drupal.org, whose API cannot create one. Open the link below and paste:\n\n"+
			"Title:\n%s\n\n", machineName, title)
	if body != "" {
		fmt.Fprintf(stderr, "Issue summary:\n%s\n\n", body)
	}

	cli.Println(cmd, "https://www.drupal.org/node/add/project-issue/"+url.PathEscape(machineName))

	return workflow.OK, nil
}

// issueBody is the description from --body or --body-file, "" for none. Two
// sources is a refusal rather than a precedence rule, and an unreadable or
// empty file is a refusal rather than an issue with no description, as for
// publish's --description-file.
func issueBody(cmd *cobra.Command) (string, error) {
	text, file := cli.Flag(cmd, "body"), cli.Flag(cmd, "body-file")
	if text != "" && file != "" {
		return "", fmt.Errorf("--body and --body-file both give the description; pass one")
	}
	if file == "" {
		return strings.TrimSpace(text), nil
	}

	raw, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("could not read the description from %q: %w", file, err)
	}
	body := strings.TrimSpace(string(raw))
	if body == "" {
		return "", fmt.Errorf("%q is empty, so there is no description in it. Drop --body-file for an "+
			"issue with no description", file)
	}

	return body, nil
}
