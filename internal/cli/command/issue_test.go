package command

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/report"
	"github.com/owenbush/upkeep/internal/workflow"
)

// aDescribedIssue is the loop's issue with something to read on it.
func aDescribedIssue() scriptedIssues {
	issue := anIssue()
	issue.Description = "## Problem\n\nThe alias cache is never cleared.\n\n```\ncache_clear();\n```"

	return scriptedIssues{
		issues: []drupal.Issue{issue},
		comments: map[int][]drupal.IssueComment{3223746: {
			{Author: "maintainer", Created: time.Date(2026, 9, 1, 8, 5, 0, 0, time.UTC), Body: "Needs a test."},
			{Author: "", Body: "Added one.\n\nSecond paragraph."},
		}},
	}
}

// By number is the form that works before a merge request exists, and it
// shows everything somebody about to write the fix needs (#82).
func TestIssueByNumberShowsTheDescriptionAndComments(t *testing.T) {
	root := anEnvironmentCockpit(t)
	browser := &recordingBrowser{}

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), aDescribedIssue(), noClients{}, browser,
		"issue", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	for _, expected := range []string{
		"Issue #3223746", "Fix the alias cache", "Needs work",
		"Description\n  ## Problem\n\n  The alias cache is never cleared.\n\n  ```\n  cache_clear();\n  ```",
		"Comments (2)",
		"  — maintainer · 2026-09-01 08:05 UTC\n    Needs a test.",
		// No author is said as such, no time is left out rather than shown as
		// the epoch, and a blank line inside a body carries no indentation.
		"  — (unknown)\n    Added one.\n\n    Second paragraph.",
	} {
		if !strings.Contains(stdout, expected) {
			t.Errorf("missing %q:\n%s", expected, stdout)
		}
	}
	if strings.Contains(stdout, "MR:") {
		t.Errorf("a merge request line with no merge request:\n%s", stdout)
	}
	// Reading by number never opens a window.
	if len(browser.opened) != 0 {
		t.Errorf("opened %v", browser.opened)
	}
}

// Every section is there even when it is empty, so a missing one cannot be
// mistaken for a version of upkeep that does not show it.
func TestIssueSaysWhenThereIsNothingToShow(t *testing.T) {
	root := anEnvironmentCockpit(t)
	issues := someIssues()
	issues.comments = map[int][]drupal.IssueComment{3223746: {}}

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), issues, noClients{}, cli.NoBrowser{},
		"issue", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "Description\n  (none)") || !strings.Contains(stdout, "Comments\n  (none)") {
		t.Errorf("stdout:\n%s", stdout)
	}
}

// An unreadable thread is said to be unreadable, with the reason, and never
// shown as one nobody replied to.
func TestIssueSaysWhenTheCommentsCouldNotBeRead(t *testing.T) {
	root := anEnvironmentCockpit(t)
	issues := someIssues()
	issues.warnings = []string{"Could not read the comments on issue #3223746: HTTP 500."}

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), issues, noClients{}, cli.NoBrowser{},
		"issue", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "Comments\n  (could not be read") || strings.Contains(stdout, "Comments\n  (none)") {
		t.Errorf("stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, "HTTP 500") {
		t.Errorf("the reason was not said: %q", stderr)
	}
}

func TestIssueByNumberRefusesAnIssueItCannotRead(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), noIssues{}, noClients{}, cli.NoBrowser{},
		"issue", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.Infrastructure || stdout != "" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "could not be read") {
		t.Errorf("stderr %q", stderr)
	}
}

func TestIssueByNumberRefusesANumberThatIsNotOne(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, _, stderr := runIssueLoop(t, aWorkingEngine(), someIssues(), noClients{}, cli.NoBrowser{},
		"issue", "pathauto", "abc", "--cockpit="+root)

	if code != workflow.Infrastructure || !strings.Contains(stderr, "positive integer") {
		t.Fatalf("exit %d: %q", code, stderr)
	}
}

// One subject or the other, refused before anything is read.
func TestIssueTakesANumberOrAMergeRequestNotBothOrNeither(t *testing.T) {
	root := anEnvironmentCockpit(t)

	for name, tc := range map[string]struct {
		args []string
		says string
	}{
		"both":         {[]string{"pathauto", "3223746", "--mr", "9"}, "not both"},
		"neither":      {[]string{"pathauto"}, "upkeep issue <module> <number>"},
		"twice":        {[]string{"pathauto", "3223746", "--issue", "3223746"}, "once"},
		"old and --mr": {[]string{"pathauto", "--issue", "3223746", "--mr", "9"}, "not both"},
	} {
		t.Run(name, func(t *testing.T) {
			args := append([]string{"issue"}, tc.args...)
			code, _, stderr := runIssueLoop(t, aWorkingEngine(), someIssues(), noClients{}, cli.NoBrowser{},
				append(args, "--cockpit="+root)...)

			if code != workflow.Infrastructure || !strings.Contains(stderr, tc.says) {
				t.Errorf("exit %d: %q", code, stderr)
			}
		})
	}
}

// The merge request form shows the description and comments too, and still
// opens the page — that is what it has always been for.
func TestIssueByMergeRequestShowsTheDescriptionAndOpensThePage(t *testing.T) {
	root := anEnvironmentCockpit(t)
	scene := aForkScene(t)
	browser := &recordingBrowser{}

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), aDescribedIssue(),
		scriptedClients{client: scene.client()}, browser,
		"issue", "pathauto", "--mr", "9", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	for _, expected := range []string{"!9", "The alias cache is never cleared.", "Comments (2)", "Opened in browser"} {
		if !strings.Contains(stdout, expected) {
			t.Errorf("missing %q:\n%s", expected, stdout)
		}
	}
	if len(browser.opened) != 1 {
		t.Errorf("opened %v", browser.opened)
	}
}

// --json is one document whatever the form, and it opens nothing: the
// document is the answer.
func TestIssueJSONCarriesTheDescriptionAndComments(t *testing.T) {
	root := anEnvironmentCockpit(t)
	scene := aForkScene(t)
	browser := &recordingBrowser{}

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), aDescribedIssue(),
		scriptedClients{client: scene.client()}, browser,
		"issue", "pathauto", "--mr", "9", "--json", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	var envelope struct {
		Command string              `json:"command"`
		Data    report.IssuePayload `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("payload: %v\n%s", err, stdout)
	}
	data := envelope.Data
	if envelope.Command != "issue" || data.Module != "pathauto" || data.Nid != 3223746 {
		t.Errorf("envelope %+v", envelope)
	}
	if data.Issue == nil || !strings.Contains(data.Issue.Description, "never cleared") ||
		data.Issue.Category != "Bug report" || data.Issue.Component != "Code" {
		t.Errorf("issue %+v", data.Issue)
	}
	if len(data.Comments) != 2 || data.Comments[0].Created != "2026-09-01T08:05:00Z" ||
		data.Comments[1].Created != "" {
		t.Errorf("comments %+v", data.Comments)
	}
	if data.MergeRequest == nil || data.MergeRequest.IID != 9 {
		t.Errorf("merge request %+v", data.MergeRequest)
	}
	if len(browser.opened) != 0 {
		t.Errorf("opened %v", browser.opened)
	}
}

// Unread and empty are different answers, and the document keeps them apart:
// null for a thread that could not be read, [] for one nobody replied to.
func TestIssueJSONTellsAnUnreadThreadFromAnEmptyOne(t *testing.T) {
	root := anEnvironmentCockpit(t)

	for name, tc := range map[string]struct {
		comments map[int][]drupal.IssueComment
		want     string
	}{
		"unread": {nil, `"comments": null`},
		"empty":  {map[int][]drupal.IssueComment{3223746: {}}, `"comments": []`},
	} {
		t.Run(name, func(t *testing.T) {
			issues := someIssues()
			issues.comments = tc.comments

			code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), issues, noClients{}, cli.NoBrowser{},
				"issue", "pathauto", "3223746", "--json", "--cockpit="+root)

			if code != workflow.OK {
				t.Fatalf("exit %d (%s)", code, stderr)
			}
			if !strings.Contains(stdout, tc.want) || !strings.Contains(stdout, `"merge_request": null`) {
				t.Errorf("stdout:\n%s", stdout)
			}
		})
	}
}

// start says what the issue asks for, on stderr, and stdout stays the path
// alone so `cd $(upkeep issue:start …)` still works (#82).
func TestStartSaysWhatTheIssueAsksFor(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), aDescribedIssue(), noClients{}, cli.NoBrowser{},
		"issue:start", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if stdout != "/projects/upkeep-pathauto-d11\n" {
		t.Errorf("stdout carried more than the path: %q", stdout)
	}
	for _, expected := range []string{
		"  The alias cache is never cleared.",
		"Comments: upkeep issue pathauto 3223746",
	} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
}

func TestStartSaysWhenTheIssueHasNoDescription(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, _, stderr := runIssueLoop(t, aWorkingEngine(), someIssues(), noClients{}, cli.NoBrowser{},
		"issue:start", "pathauto", "3223746", "--cockpit="+root)

	if code != workflow.OK || !strings.Contains(stderr, "The issue has no description.") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
}

// The release candidates' --issue still works until 2.0, and says what to
// type instead — on stderr, so the document is still alone on stdout (#97).
func TestTheOldIssueFlagStillWorksAndSaysSo(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, stdout, stderr := runIssueLoop(t, aWorkingEngine(), someIssues(), noClients{}, cli.NoBrowser{},
		"issue", "pathauto", "--issue", "3223746", "--json", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stderr, "--issue is deprecated") {
		t.Errorf("no deprecation warning: %q", stderr)
	}
	if !strings.HasPrefix(stdout, "{") || !strings.Contains(stdout, "3223746") {
		t.Errorf("stdout: %q", stdout)
	}
}
