package command

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/report"
	"github.com/owenbush/upkeep/internal/workflow"
)

// flagIssue is the deprecated way to name the issue by number (#97).
const flagIssue = "issue"

// flagMr reaches the issue through a merge request that names it.
const flagMr = "mr"

// NewIssue builds the issue command.
//
// Shows an issue — what it asks for and what has been said on it — reached
// either from a merge request that names it or by its own number.
//
// **By number is the half that was missing** (#82). Every other way in needed
// a merge request, and the moment an issue's description matters most is
// before one exists: somebody about to write the fix has only the number from
// `upkeep issues`. Without this an agent told to stay inside upkeep had to
// stop and ask for the issue to be pasted, or go around upkeep to the API.
//
// By merge request it still opens the page, because that is the quickest way
// to change a status and drupal.org's API is read-only. By number it does
// not: that form exists to be read, often by something with no browser
// behind it, and opening a window on every read would be a side effect
// nobody asked for. `--json` never opens one either — the document is the
// answer.
func NewIssue(clients cli.GitlabClients, issues IssueClients, browser cli.Browser) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "issue <module> [<issue>]",
		Short: "Show an issue — its description and comments — by number or by merge request",
		Long: `Shows an issue's details, its description and its comments, from whichever
queue the project uses (drupal.org, or GitLab for a project that has moved).

  upkeep issue pathauto 3223746            an issue by its number; opens nothing
  upkeep issue pathauto 3223746 --json
  upkeep issue pathauto --mr 9             the issue merge request !9 names; opens it

Reached from a merge request it also opens the issue page in your browser,
which is where a status is changed (--no-open to skip that). By number it
only reads, so it works before anyone has opened a merge request.`,
		Args: cobra.RangeArgs(1, 2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesNothing,
		Credential: cli.CredentialNone,
		JSON:       true,
	})
	cmd.Flags().String(flagMr, "",
		"Show the issue this merge request names, instead of one by its number")
	// The release candidates took the number as --issue and the merge request
	// as the argument (#97). The number is the argument now, as on every
	// issue:* command; --issue still works, with a warning, until 2.0.
	cmd.Flags().String(flagIssue, "", "Deprecated: pass the issue number as the argument")
	_ = cmd.Flags().MarkHidden(flagIssue)
	cli.AddNoOpen(cmd)
	cli.AddJSON(cmd)
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runIssue(cmd, clients, issues, browser, args)
	})

	return cmd
}

func runIssue(
	cmd *cobra.Command, clients cli.GitlabClients, issues IssueClients,
	browser cli.Browser, args []string,
) (int, error) {
	byMergeRequest, byNumber := cli.Flag(cmd, flagMr), ""
	if len(args) == 2 {
		byNumber = args[1]
	}
	if deprecated := cli.Flag(cmd, flagIssue); deprecated != "" {
		cli.Warnf(cmd, "--issue is deprecated: pass the number as the argument "+
			"(upkeep issue <module> <number>). It stops working in 2.0.")
		if byNumber != "" {
			return 0, errors.New("give the issue number once: as the argument, not also as --issue")
		}
		byNumber = deprecated
	}

	// One subject or the other, said before anything is read: both is a
	// question about which was meant, and neither has nothing to show.
	switch {
	case byNumber != "" && byMergeRequest != "":
		return 0, errors.New(
			"give an issue number or --mr, not both: the merge request names an issue of its own")
	case byNumber == "" && byMergeRequest == "":
		return 0, errors.New(
			"name what to show: an issue (upkeep issue <module> <number>) or a merge request " +
				"(upkeep issue <module> --mr <iid>)")
	}

	where, err := cli.Cockpit(cmd)
	if err != nil {
		return 0, err
	}
	modules, err := cli.Modules(where)
	if err != nil {
		return 0, err
	}
	module, err := cli.ResolveModule(where, modules, args[0])
	if err != nil {
		return 0, err
	}

	source := issues.Issues()

	var shown issueShown
	if byNumber != "" {
		shown, err = issueByNumber(cmd, issues, module, byNumber)
	} else {
		shown, err = issueByMergeRequest(cmd, clients, source, module, byMergeRequest)
	}
	if err != nil {
		return 0, err
	}

	shown.comments, shown.commentsRead = source.IssueComments(module.Name, shown.nid)
	reportIssueQueue(cmd, source, module.Name)

	if cli.WantsJSON(cmd) {
		return workflow.OK, emitJSON(cmd, "issue", shown.payload(module.Name), issues.Warnings())
	}

	shown.render(cmd)
	cli.ReportScanWarnings(cmd, issues.Warnings())

	if shown.mergeRequest != nil && !cli.Switched(cmd, cli.FlagNoOpen) {
		if browser.Open(shown.url) {
			cli.Println(cmd, "Opened in browser. Change the status on the issue page.")
		} else {
			cli.Printf(cmd, "Could not open browser automatically. Visit: %s\n", shown.url)
		}
	}

	return workflow.OK, nil
}

// issueShown is everything the command learned, for whichever surface
// renders it.
type issueShown struct {
	nid int
	// issue is nil when it could not be read, which only the merge request
	// form survives: there the number came from the merge request and the
	// page's address is still derivable from it.
	issue *drupal.Issue
	url   string

	// mergeRequest is the one the issue was reached from, nil by number.
	mergeRequest *gitlab.MergeRequest

	comments     []drupal.IssueComment
	commentsRead bool
}

// issueByNumber reads the issue named by --issue, refusing one that cannot be
// read: by number there is nothing else to show.
func issueByNumber(
	cmd *cobra.Command, issues IssueClients, module cockpit.Module, raw string,
) (issueShown, error) {
	issue, err := requireIssue(cmd, issues, module.Name, raw)
	if err != nil {
		return issueShown{}, err
	}

	return issueShown{nid: issue.Nid, issue: &issue, url: issue.URL}, nil
}

// issueByMergeRequest reads the merge request, finds the issue it names, and
// reads that.
func issueByMergeRequest(
	cmd *cobra.Command, clients cli.GitlabClients, source IssueSource,
	module cockpit.Module, rawIID string,
) (issueShown, error) {
	iid, err := cli.MrIID(rawIID)
	if err != nil {
		return issueShown{}, err
	}

	client := cli.ReadingClient(cmd, clients)

	project, failure := client.Project(module.Project)
	if failure != nil {
		return issueShown{}, fmt.Errorf("could not resolve project [%s]: %s", failure.ShortCode(), failure.Message)
	}

	mergeRequest, failure := client.MergeRequest(*project, iid)
	if failure != nil {
		return issueShown{}, fmt.Errorf("could not fetch MR !%d [%s]: %s", iid, failure.ShortCode(), failure.Message)
	}

	nid, found := drupal.ExtractIssue(
		mergeRequest.Title, mergeRequest.SourceBranch, mergeRequest.Description)
	if !found {
		return issueShown{}, fmt.Errorf(
			"no issue number found in MR !%d. Checked title (%q) and branch (%q) — "+
				"neither contains an issue reference",
			iid, mergeRequest.Title, mergeRequest.SourceBranch,
		)
	}

	shown := issueShown{nid: nid, url: drupal.IssueURL(nid), mergeRequest: mergeRequest}
	if issue, readable := source.Issue(module.Name, nid); readable {
		shown.issue = &issue
		shown.url = issue.URL
	}

	return shown, nil
}

// render prints the issue for a person.
//
// Every section is always present, saying so when it is empty, because a
// missing "Comments" heading is indistinguishable from a version of upkeep
// that does not show them.
func (s issueShown) render(cmd *cobra.Command) {
	cli.Printf(cmd, "Issue #%d\n", s.nid)
	if s.issue == nil {
		cli.Printf(cmd, "  URL:        %s\n", s.url)
		cli.Println(cmd,
			"  (Could not fetch the issue's details — the URL is still valid.)")
	} else {
		describeIssue(cmd, *s.issue)
	}
	if s.mergeRequest != nil {
		cli.Printf(cmd, "  MR:         !%d %q\n", s.mergeRequest.IID, s.mergeRequest.Title)
	}

	if s.issue != nil {
		cli.Println(cmd, "")
		cli.Println(cmd, "Description")
		if s.issue.Description == "" {
			cli.Println(cmd, "  (none)")
		} else {
			cli.Println(cmd, indent(s.issue.Description, "  "))
		}
	}

	cli.Println(cmd, "")
	switch {
	case !s.commentsRead:
		cli.Println(cmd, "Comments")
		cli.Println(cmd, "  (could not be read — see the warning below)")
	case len(s.comments) == 0:
		cli.Println(cmd, "Comments")
		cli.Println(cmd, "  (none)")
	default:
		cli.Printf(cmd, "Comments (%d)\n", len(s.comments))
		for _, comment := range s.comments {
			cli.Println(cmd, "")
			cli.Printf(cmd, "  — %s\n", commentByline(comment))
			if comment.Body != "" {
				cli.Println(cmd, indent(comment.Body, "    "))
			}
		}
	}
	cli.Println(cmd, "")
}

// payload is the --json document.
func (s issueShown) payload(module string) report.IssuePayload {
	var comments []drupal.IssueComment
	if s.commentsRead {
		// Non-nil, so an issue nobody has replied to is [] rather than the
		// null that means the thread could not be read.
		comments = append([]drupal.IssueComment{}, s.comments...)
	}

	return report.IssueDetail(module, s.nid, s.url, s.issue, s.mergeRequest, comments)
}

// describeIssue prints what the queue knows, omitting the fields it does not.
//
// Omitted rather than shown blank: an empty "Priority:" line is a field
// somebody forgot, while its absence is the API not having said.
func describeIssue(cmd *cobra.Command, issue drupal.Issue) {
	cli.Printf(cmd, "  Title:      %s\n", issue.Title)
	cli.Printf(cmd, "  Status:     %s\n", issue.Status)

	for _, field := range []struct {
		label string
		value string
	}{
		{"Priority", issue.PriorityLabel()},
		{"Category", issue.Category},
		{"Version", issue.Version},
		{"Component", issue.Component},
	} {
		if field.value != "" {
			cli.Printf(cmd, "  %-11s %s\n", field.label+":", field.value)
		}
	}

	cli.Printf(cmd, "  URL:        %s\n", issue.URL)
}

// commentByline is who said it and when, leaving out what the queue did not
// say rather than printing a blank or the epoch.
func commentByline(comment drupal.IssueComment) string {
	author := comment.Author
	if author == "" {
		author = "(unknown)"
	}
	if comment.Created.IsZero() {
		return author
	}

	return author + " · " + comment.Created.Format("2006-01-02 15:04 UTC")
}

// indent prefixes every non-empty line, so a body reads as belonging to the
// heading above it without trailing whitespace on its blank lines.
func indent(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		if line != "" {
			lines[index] = prefix + line
		}
	}

	return strings.Join(lines, "\n")
}
