package gitlab

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func helperWithNamespace() Project {
	project := helperProject()
	project.PathWithNamespace = "project/helper"

	return project
}

// notesPage is one page of the notes connection, as GitLab answers it.
func notesPage(hasNext bool, cursor string, nodes ...string) reply {
	return ok(fmt.Sprintf(
		`{"data":{"project":{"issue":{"notes":{"pageInfo":{"hasNextPage":%t,"endCursor":%q},"nodes":[%s]}}}}}`,
		hasNext, cursor, strings.Join(nodes, ",")))
}

func note(system bool, author, body, created string) string {
	return fmt.Sprintf(`{"system":%t,"body":%q,"createdAt":%q,"author":{"username":%q}}`,
		system, body, created, author)
}

// What people wrote comes back oldest first; what GitLab wrote about itself
// does not come back at all.
func TestIssueCommentsAreWhatPeopleWrote(t *testing.T) {
	client, transport := clientWith("", notesPage(false, "",
		note(true, "davereid", "set status to **To do**", "2026-10-02T15:03:43Z"),
		note(false, "davereid", "Needs a test.", "2026-10-03T09:00:00Z"),
		note(false, "someone", "Added one.", "2026-10-04T10:30:00Z"),
	))

	comments, failure := client.IssueComments(helperWithNamespace(), 3619172)
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if len(comments) != 2 {
		t.Fatalf("got %+v", comments)
	}
	if comments[0].Author != "davereid" || comments[0].Body != "Needs a test." {
		t.Errorf("first %+v", comments[0])
	}
	if !comments[1].Created.Equal(time.Date(2026, 10, 4, 10, 30, 0, 0, time.UTC)) {
		t.Errorf("created %v", comments[1].Created)
	}

	// GraphQL, because REST refuses an anonymous read of notes. The path and
	// the iid travel as variables, never spliced into the query.
	request := transport.requests[0]
	if request.Method != http.MethodPost || request.URL.String() != "https://api.test/api/graphql" {
		t.Errorf("asked %s %s", request.Method, request.URL)
	}
	var sent struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	raw, _ := io.ReadAll(request.Body)
	if err := json.Unmarshal(raw, &sent); err != nil {
		t.Fatalf("body: %v", err)
	}
	if sent.Variables["path"] != "project/helper" || sent.Variables["iid"] != "3619172" ||
		sent.Variables["after"] != nil {
		t.Errorf("variables %v", sent.Variables)
	}
	if strings.Contains(sent.Query, "3619172") {
		t.Errorf("the iid was spliced into the query")
	}
	if request.Header.Get("PRIVATE-TOKEN") != "" {
		t.Errorf("an anonymous read sent a token header")
	}
}

// A second page is asked for with the cursor the first one gave.
func TestIssueCommentsFollowTheCursor(t *testing.T) {
	client, transport := clientWith("",
		notesPage(true, "CURSOR1", note(false, "a", "one", "2026-10-03T09:00:00Z")),
		notesPage(false, "", note(false, "b", "two", "2026-10-04T09:00:00Z")),
	)

	comments, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if len(comments) != 2 || comments[1].Body != "two" {
		t.Fatalf("got %+v", comments)
	}
	raw, _ := io.ReadAll(transport.requests[1].Body)
	if !strings.Contains(string(raw), `"after":"CURSOR1"`) {
		t.Errorf("second request %s", raw)
	}
}

// A note missing its author and timestamp is still a note.
func TestIssueCommentsTolerateMissingFields(t *testing.T) {
	client, _ := clientWith("", notesPage(false, "", `{"system":false,"body":"  hello  "}`))

	comments, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure != nil || len(comments) != 1 {
		t.Fatalf("got %+v %v", comments, failure)
	}
	if comments[0].Author != "" || !comments[0].Created.IsZero() || comments[0].Body != "hello" {
		t.Errorf("got %+v", comments[0])
	}
}

// GraphQL refuses with a 200 and an error list. Reading only the status
// would call that a thread nobody had replied to.
func TestIssueCommentsReportAGraphqlRefusal(t *testing.T) {
	client, _ := clientWith("", ok(`{"errors":[{"message":"bad thing"},{"message":"worse"}],"data":null}`))

	comments, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure == nil || comments != nil {
		t.Fatalf("got %+v %v", comments, failure)
	}
	if failure.Kind != RequestRejected || !strings.Contains(failure.Message, "bad thing; worse") {
		t.Errorf("failure %+v", failure)
	}
}

// A null issue is GitLab saying there is none, and it said so with a 200 —
// so the failure must not claim a 404.
func TestIssueCommentsOnAMissingIssueAreAMiss(t *testing.T) {
	client, _ := clientWith("", ok(`{"data":{"project":{"issue":null}}}`))

	_, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure == nil || failure.Kind != ResourceMissing || failure.Status != 0 {
		t.Fatalf("failure %+v", failure)
	}
	if !strings.Contains(failure.BrowserURL, "/-/work_items/7") {
		t.Errorf("browser url %q", failure.BrowserURL)
	}
}

func TestIssueCommentsReportAnHttpFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 500, body: `{"message":"boom"}`})

	if _, failure := client.IssueComments(helperWithNamespace(), 7); failure == nil {
		t.Fatal("a 500 read as a thread")
	}
}

func TestIssueCommentsRefuseAListWhereADocumentWasPromised(t *testing.T) {
	client, _ := clientWith("", ok(`[]`))

	_, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure == nil || failure.Kind != MalformedResponse {
		t.Fatalf("failure %+v", failure)
	}
}

// The bound is a failure, not the pages in hand: a cut-off thread reads as
// the whole conversation.
func TestIssueCommentsStopAtTheBoundAndSaySo(t *testing.T) {
	page := notesPage(true, "again", note(false, "a", "more", "2026-10-03T09:00:00Z"))
	transport := &recorder{fallback: &page}
	client := NewClient(transport, "", "https://api.test/api/v4", "https://web.test")

	comments, failure := client.IssueComments(helperWithNamespace(), 7)
	if failure == nil || comments != nil {
		t.Fatalf("got %d comments, %v", len(comments), failure)
	}
	if len(transport.requests) != maxCommentPages {
		t.Errorf("asked %d times", len(transport.requests))
	}
	if !strings.Contains(failure.Message, "more than 10 pages") {
		t.Errorf("message %q", failure.Message)
	}
}

// The GraphQL endpoint sits beside REST however the base is spelled.
func TestTheGraphqlEndpointSitsBesideRest(t *testing.T) {
	for base, want := range map[string]string{
		"https://git.drupalcode.org/api/v4":  "https://git.drupalcode.org/api/graphql",
		"https://git.drupalcode.org/api/v4/": "https://git.drupalcode.org/api/graphql",
	} {
		if got := NewClient(nil, "", base, "").graphqlURL(); got != want {
			t.Errorf("%s: got %s", base, got)
		}
	}
}

// The description is the Markdown as written, and comes with the issue for
// nothing.
func TestAGitlabIssueCarriesItsDescription(t *testing.T) {
	client, _ := clientWith("", ok(`{"iid":5,"title":"T","state":"opened","description":"\n## Problem\n\nIt breaks.\n"}`))

	issue, found := client.Issue(helperProject(), 5)
	if !found {
		t.Fatal("not found")
	}
	if issue.Description != "## Problem\n\nIt breaks." {
		t.Errorf("description %q", issue.Description)
	}
}
