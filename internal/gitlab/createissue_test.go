package gitlab

import (
	"io"
	"strings"
	"testing"
)

// The issue is POSTed with its title and description, and read back as the
// model every other reader returns, URL included.
func TestCreateIssueOpensOne(t *testing.T) {
	client, transport := clientWith("a-token", ok(`{"iid":3619180,"title":"Add a thing",
		"web_url":"https://web.test/project/pathauto/-/work_items/3619180","state":"opened"}`))

	issue, failure := client.CreateIssue(pathauto(t), "Add a thing", "Because.")
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if issue.Nid != 3619180 || issue.URL != "https://web.test/project/pathauto/-/work_items/3619180" {
		t.Errorf("got %+v", issue)
	}

	request := transport.requests[0]
	if request.Method != "POST" || !strings.HasSuffix(request.URL.String(), "/projects/11/issues") {
		t.Errorf("requested %s %s", request.Method, request.URL)
	}
	body, _ := io.ReadAll(request.Body)
	if !strings.Contains(string(body), `"title":"Add a thing"`) || !strings.Contains(string(body), `"description":"Because."`) {
		t.Errorf("sent %s", body)
	}
}

// Anonymous never writes: refused before any request.
func TestCreateIssueNeedsACredential(t *testing.T) {
	client, transport := clientWith("")

	if _, failure := client.CreateIssue(pathauto(t), "x", ""); failure == nil || failure.Kind != Unauthorized {
		t.Errorf("got %v", failure)
	}
	if len(transport.requests) != 0 {
		t.Error("an anonymous client made a write request")
	}
}

func TestACreateIssueGitLabRefusesIsTheFailure(t *testing.T) {
	for name, answer := range map[string]reply{
		"refused": {status: 403, body: `{"message":"403 Forbidden"}`},
		"a list":  ok(`[]`),
	} {
		client, _ := clientWith("a-token", answer)
		if _, failure := client.CreateIssue(pathauto(t), "x", ""); failure == nil {
			t.Errorf("%s: answered", name)
		}
	}
}
