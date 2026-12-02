package drupal

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// commentAPI answers comment.json from pages of entries, naming a next page
// whenever there is one, as api-d7 does.
func commentAPI(t *testing.T, pages []string, status int) (*Client, *[]string) {
	t.Helper()

	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		if status != 0 {
			w.WriteHeader(status)

			return
		}
		page := 0
		fmt.Sscanf(r.URL.Query().Get("page"), "%d", &page)
		next := ""
		if page+1 < len(pages) {
			next = `,"next":"more"`
		}
		body := "[]"
		if page < len(pages) {
			body = pages[page]
		}
		fmt.Fprintf(w, `{"self":"x","list":%s%s}`, body, next)
	}))
	t.Cleanup(server.Close)

	client := NewClient(server.Client(), server.URL+"/api-d7")
	client.sleep = func(time.Duration) {}

	return client, &asked
}

func TestIssueCommentsReadEveryPageOldestFirst(t *testing.T) {
	client, asked := commentAPI(t, []string{
		`[{"name":"System Message","created":"1626340131","comment_body":{"value":"<p>opened <a href=\"/x\">!6</a></p>"}}]`,
		`[{"name":"someone","created":1626340670,"comment_body":[]}]`,
	}, 0)

	comments, ok := client.IssueComments(3223746)
	if !ok {
		t.Fatalf("warnings %v", client.Warnings())
	}
	if len(comments) != 2 {
		t.Fatalf("got %+v", comments)
	}
	if comments[0].Author != "System Message" ||
		comments[0].Body != "opened !6 (https://www.drupal.org/x)" ||
		!comments[0].Created.Equal(time.Unix(1626340131, 0)) {
		t.Errorf("first %+v", comments[0])
	}
	// An empty body arrives as an empty list, which is no body rather than
	// a reason to drop the comment.
	if comments[1].Author != "someone" || comments[1].Body != "" {
		t.Errorf("second %+v", comments[1])
	}
	for _, want := range []string{"node=3223746", "sort=created", "direction=ASC", "limit=100", "page=0"} {
		if !strings.Contains((*asked)[0], want) {
			t.Errorf("first request %q lacks %q", (*asked)[0], want)
		}
	}
	if len(*asked) != 2 || !strings.Contains((*asked)[1], "page=1") {
		t.Errorf("asked %v", *asked)
	}
}

// No replies is an answer, and it is not the same answer as a failure.
func TestAnIssueNobodyRepliedToHasNoComments(t *testing.T) {
	client, _ := commentAPI(t, []string{`[]`}, 0)

	comments, ok := client.IssueComments(1)
	if !ok || comments == nil || len(comments) != 0 {
		t.Fatalf("got %#v %v", comments, ok)
	}
}

func TestUnreadableCommentsAreAWarningNotAnEmptyThread(t *testing.T) {
	client, _ := commentAPI(t, nil, http.StatusInternalServerError)

	comments, ok := client.IssueComments(1)
	if ok || comments != nil {
		t.Fatalf("got %#v %v", comments, ok)
	}
	if warnings := client.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "comments on issue #1") {
		t.Errorf("warnings %v", warnings)
	}
}

// The bound keeps what it read and says it stopped.
func TestCommentsPastTheBoundAreWarnedAbout(t *testing.T) {
	pages := make([]string, maxCommentPages+1)
	for i := range pages {
		pages[i] = `[{"name":"a","comment_body":{"value":"x"}}]`
	}
	client, asked := commentAPI(t, pages, 0)

	comments, ok := client.IssueComments(1)
	if !ok || len(comments) != maxCommentPages {
		t.Fatalf("got %d %v", len(comments), ok)
	}
	if len(*asked) != maxCommentPages {
		t.Errorf("asked %d", len(*asked))
	}
	if warnings := client.Warnings(); len(warnings) != 1 || !strings.Contains(warnings[0], "more than 1000") {
		t.Errorf("warnings %v", warnings)
	}
}

func TestACommentWithoutATimestampHasNone(t *testing.T) {
	comment := IssueCommentFrom(map[string]any{"name": "a", "created": "0"})
	if !comment.Created.IsZero() {
		t.Errorf("created %v", comment.Created)
	}
}

// The body is read into the description, reduced to text.
func TestAnIssueCarriesItsDescription(t *testing.T) {
	issue, ok := IssueFrom(map[string]any{
		"nid": "1", "field_issue_status": "1",
		"body": map[string]any{"value": "<p>It <em>breaks</em>.</p>", "format": "1"},
	})
	if !ok || issue.Description != "It breaks." {
		t.Fatalf("got %q %v", issue.Description, ok)
	}

	// An empty body is an empty list on api-d7, and means no description.
	issue, _ = IssueFrom(map[string]any{"nid": "1", "field_issue_status": "1", "body": []any{}})
	if issue.Description != "" {
		t.Errorf("got %q", issue.Description)
	}
}
