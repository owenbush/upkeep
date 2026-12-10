package command

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/filesystem"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/review"
	"github.com/owenbush/upkeep/internal/workflow"
)

var mrCommentAnswers = []string{"no", "yes"}

// NewMrComment builds mr:comment.
//
// The other half of reviewing inside upkeep: mr:diff shows the change, a
// review tool records what you think of it, and this posts that as inline
// comments on the merge request — each on the line it is about, a suggestion
// as one GitLab can apply. Under your name, so it is gated like issue:publish
// (a terminal or --yes) and asks before posting, after showing everything it
// would post.
func NewMrComment(clients cli.GitlabClients, prompts func(*cobra.Command) cli.Prompt) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mr:comment <module> <mr>",
		Short: "Post a review as inline comments on a merge request",
		Long: `Posts the comments in a self-review review file as inline comments on a merge
request, each on the line it is about. A suggestion becomes one GitLab can
apply. Shows every comment and asks before posting anything.

  upkeep mr:diff pathauto 191 --review     write the review
  upkeep mr:comment pathauto 191 --dry-run  see exactly what would be posted
  upkeep mr:comment pathauto 191            post it

The review is the one mr:diff --review saved for that merge request, at
<cockpit>/reviews/<module>/mr-<mr>.xml. --from posts one saved elsewhere.

Refuses when the review was of an older version of the merge request, since
its line numbers would point at the wrong lines. What posted is recorded
beside the review file, so running it again after a failure posts only what
did not.`,
		Args: cobra.ExactArgs(2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesRemote,
		Credential: cli.CredentialRequired,
	})
	cli.AddCockpit(cmd)
	cli.AddModuleCompletion(cmd)
	addWriteConfirmation(cmd, "posting the comments")
	cmd.Flags().String("from", "",
		"Post this review file instead (default: the one mr:diff --review saved for this merge request)")
	cmd.Flags().Bool("dry-run", false, "Show every comment as it would be posted, and post nothing")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return runMrComment(cmd, clients, prompts, args[0], args[1])
	})

	return cmd
}

func runMrComment(
	cmd *cobra.Command, clients cli.GitlabClients, prompts func(*cobra.Command) cli.Prompt,
	moduleName, rawIID string,
) (int, error) {
	iid, err := cli.MrIID(rawIID)
	if err != nil {
		return 0, err
	}
	where, err := cli.Cockpit(cmd)
	if err != nil {
		return 0, err
	}
	path, err := resolveProjectPath(cmd, moduleName)
	if err != nil {
		return 0, err
	}
	from := cli.Flag(cmd, "from")
	if from == "" {
		from = defaultReviewPath(where, path, iid)
		if _, err := os.Stat(from); err != nil {
			return 0, fmt.Errorf("there is no review of MR !%d at %s. Write one with "+
				"`upkeep mr:diff %s %d --review`, or name a file with --from", iid, from, moduleName, iid)
		}
	}
	raw, err := os.ReadFile(from)
	if err != nil {
		return 0, fmt.Errorf("the review could not be read: %w", err)
	}
	document, err := review.Parse(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", from, err)
	}

	reader := cli.ReadingClient(cmd, clients)
	project, failure := reader.Project(path)
	if failure != nil {
		return 0, fmt.Errorf("%s could not be read: %s", path, failure.Message)
	}
	mergeRequest, failure := reader.MergeRequest(*project, iid)
	if failure != nil {
		return 0, fmt.Errorf("MR !%d of %s could not be read: %s", iid, path, failure.Message)
	}
	if mergeRequest.DiffHeadSHA == "" || mergeRequest.DiffBaseSHA == "" || mergeRequest.DiffStartSHA == "" {
		return 0, fmt.Errorf("GitLab did not say which commits MR !%d's diff is between, "+
			"so a comment cannot be placed on a line", iid)
	}
	if err := assertReviewIsCurrent(cmd, document, *mergeRequest); err != nil {
		return 0, err
	}

	diff, failure := reader.MergeRequestDiff(*project, iid)
	if failure != nil {
		return 0, fmt.Errorf("the diff of MR !%d could not be read: %s", iid, failure.Message)
	}

	plan := review.Build(document, diff)
	ledgerPath := from + ".posted"
	ledger := readLedger(ledgerPath)
	pending := make([]review.Planned, 0, len(plan.Comments))
	for _, comment := range plan.Comments {
		if _, posted := ledger[comment.Key]; !posted {
			pending = append(pending, comment)
		}
	}

	describePlan(cmd, plan, pending, len(plan.Comments)-len(pending), iid, cli.Switched(cmd, "dry-run"))
	if len(pending) == 0 {
		return workflow.OK, nil
	}
	if cli.Switched(cmd, "dry-run") {
		cli.Progressf(cmd, "Dry run: nothing was posted.")

		return workflow.OK, nil
	}

	// The gate, then the credential, then the question, as issue:create does:
	// nobody being there is a more basic refusal than a missing token.
	confirmed := cli.Switched(cmd, "yes")
	prompt := prompts(cmd)
	if !confirmed && !prompt.Interactive() {
		return 0, fmt.Errorf("posting %d comments on MR !%d writes to drupal.org's GitLab under your "+
			"name, and there is no terminal here to confirm at. Re-run with --yes if that is what you "+
			"meant, or --dry-run to see them", len(pending), iid)
	}
	writer, err := cli.WritingClient(cmd, clients)
	if err != nil {
		return 0, err
	}
	question := fmt.Sprintf("Post %d %s on MR !%d?", len(pending), plural(len(pending), "comment", "comments"), iid)
	if !confirmed && prompt.Choose(question, mrCommentAnswers) != "yes" {
		cli.Progressf(cmd, "Nothing was posted.")

		return workflow.OK, nil
	}

	refs := review.Refs{Base: mergeRequest.DiffBaseSHA, Start: mergeRequest.DiffStartSHA, Head: mergeRequest.DiffHeadSHA}

	return postComments(cmd, writer, *project, iid, refs, pending, ledger, ledgerPath, mergeRequest.WebURL)
}

// assertReviewIsCurrent refuses a review of another version of the merge
// request: its line numbers count lines of a diff that is no longer the one
// a comment would be placed on. A review that does not say what it was of is
// posted with a warning, since nothing can be checked.
func assertReviewIsCurrent(cmd *cobra.Command, document *review.Document, mergeRequest gitlab.MergeRequest) error {
	reviewed := document.ReviewedHead()
	head := strings.ToLower(mergeRequest.DiffHeadSHA)
	if reviewed == "" {
		cli.Warnf(cmd, "the review does not say which commit it was of, so it cannot be checked "+
			"against MR !%d's current head (%s). Check the lines in the preview.", mergeRequest.IID, shortSHA(head))

		return nil
	}
	if strings.HasPrefix(head, reviewed) {
		return nil
	}

	return fmt.Errorf("the review is of %s, but MR !%d is now at %s: its line numbers may point at "+
		"other lines. Review the merge request again", shortSHA(reviewed), mergeRequest.IID, shortSHA(head))
}

// describePlan shows, on stderr, everything that would be posted and
// everything that will not be.
func describePlan(cmd *cobra.Command, plan review.Plan, pending []review.Planned, alreadyPosted, iid int, full bool) {
	stderr := cmd.ErrOrStderr()
	if len(pending) == 0 {
		fmt.Fprintf(stderr, "Nothing to post on MR !%d.\n", iid)
	} else {
		fmt.Fprintf(stderr, "%d %s to post on MR !%d:\n", len(pending), plural(len(pending), "comment", "comments"), iid)
	}
	for _, comment := range pending {
		fmt.Fprintf(stderr, "  %s\n", comment.Where)
		if comment.Note != "" {
			fmt.Fprintf(stderr, "    (%s)\n", comment.Note)
		}
		if full {
			fmt.Fprintln(stderr, indent(comment.Body, "    "))
		} else {
			fmt.Fprintf(stderr, "    %s\n", firstLine(comment.Body))
		}
	}
	if alreadyPosted > 0 {
		fmt.Fprintf(stderr, "Already posted from this review, so not again: %d.\n", alreadyPosted)
	}

	reasons := make([]string, 0, len(plan.Skipped))
	for reason := range plan.Skipped {
		reasons = append(reasons, reason)
	}
	sort.Strings(reasons)
	for _, reason := range reasons {
		fmt.Fprintf(stderr, "Not posted, %s: %d.\n", reason, plan.Skipped[reason])
	}
}

// postComments posts each comment and records it as it lands, so a run cut
// short by a failure can be repeated without posting anything twice.
func postComments(
	cmd *cobra.Command, writer *gitlab.Client, project gitlab.Project, iid int, refs review.Refs,
	pending []review.Planned, ledger map[string]string, ledgerPath, webURL string,
) (int, error) {
	failed := []string{}
	posted := 0
	for _, comment := range pending {
		id, failure := writer.CreateDiscussion(project, iid, comment.Body, diffPosition(comment.Position, refs))
		if failure != nil {
			failed = append(failed, fmt.Sprintf("%s: %s", comment.Where, failure.Message))
			// Credentials and permissions fail every comment the same way;
			// one report is enough.
			if failure.Kind == gitlab.Unauthorized || failure.Kind == gitlab.EndpointClosed {
				break
			}

			continue
		}

		posted++
		ledger[comment.Key] = id
		if err := writeLedger(ledgerPath, ledger); err != nil {
			cli.Warnf(cmd, "posted %s but could not record it, so running this again would post it twice: %v",
				comment.Where, err)
		}
	}

	cli.Progressf(cmd, "Posted %d of %d.", posted, len(pending))
	if posted > 0 {
		cli.Println(cmd, webURL)
	}
	if len(failed) > 0 {
		return 0, fmt.Errorf("%d %s not posted; run the same command again to retry them:\n  %s",
			len(failed), plural(len(failed), "comment was", "comments were"), strings.Join(failed, "\n  "))
	}

	return workflow.OK, nil
}

func diffPosition(position *review.Position, refs review.Refs) *gitlab.DiffPosition {
	if position == nil {
		return nil
	}

	built := &gitlab.DiffPosition{
		BaseSHA: refs.Base, StartSHA: refs.Start, HeadSHA: refs.Head,
		OldPath: position.OldPath, NewPath: position.NewPath,
		Old: position.Old, New: position.New,
	}
	if position.RangeStart != nil {
		path := position.NewPath
		built.RangeStart = &gitlab.DiffLine{
			Old: position.RangeStart.Old, New: position.RangeStart.New,
			Code: review.LineCode(path, *position.RangeStart),
		}
		built.RangeEnd = &gitlab.DiffLine{
			Old: position.RangeEnd.Old, New: position.RangeEnd.New,
			Code: review.LineCode(path, position.RangeEnd),
		}
	}

	return built
}

// readLedger is what earlier runs posted from this review: comment key to
// discussion id. Missing or unreadable is "nothing yet".
func readLedger(path string) map[string]string {
	ledger := map[string]string{}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ledger
	}
	_ = json.Unmarshal(raw, &ledger)

	return ledger
}

func writeLedger(path string, ledger map[string]string) error {
	// A map of strings always encodes.
	raw, _ := json.MarshalIndent(ledger, "", "  ")

	return filesystem.Write(path, append(raw, '\n'), filesystem.ModePrivate)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if len([]rune(line)) > 100 {
		return string([]rune(line)[:99]) + "…"
	}

	return line
}
