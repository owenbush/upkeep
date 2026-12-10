package gitlab

import (
	"strings"
	"testing"
)

// A merge request's diff is read as text from raw_diffs, returned as sent.
func TestAMergeRequestDiffIsReadAsText(t *testing.T) {
	body := "diff --git a/x.php b/x.php\n+added\n"
	client, transport := clientWith("", reply{status: 200, body: body})

	diff, failure := client.MergeRequestDiff(Project{ID: 55211, Path: "project/pathauto"}, 191)
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if diff != body {
		t.Errorf("diff %q", diff)
	}
	if urls := transport.urls(); len(urls) != 1 ||
		!strings.HasSuffix(urls[0], "/projects/55211/merge_requests/191/raw_diffs") {
		t.Errorf("requests %v", urls)
	}
}

// A refusal is a Failure, never an empty diff that reads as "no changes".
func TestAnUnreadableMergeRequestDiffIsAFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 404, body: `{"message":"404 Not found"}`})

	diff, failure := client.MergeRequestDiff(Project{ID: 1, Path: "project/pathauto"}, 9)
	if failure == nil || failure.Kind != NotFound || diff != "" {
		t.Fatalf("diff %q, failure %v", diff, failure)
	}

	broken, _ := clientWith("")
	if _, failure := broken.MergeRequestDiff(Project{ID: 1}, 9); failure == nil || failure.Kind != TransportError {
		t.Errorf("failure %+v, want TransportError", failure)
	}
}
