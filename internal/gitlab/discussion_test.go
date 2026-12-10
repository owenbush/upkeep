package gitlab

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// Without a credential nothing is sent: the write refuses in the client.
func TestADiscussionNeedsACredential(t *testing.T) {
	client, transport := clientWith("")

	_, failure := client.CreateDiscussion(Project{ID: 1, Path: "project/x"}, 5, "hi", nil)
	if failure == nil || failure.Kind != Unauthorized || len(transport.urls()) != 0 {
		t.Errorf("failure %+v, requests %v", failure, transport.urls())
	}
}

// A line comment carries the position GitLab places it by; a general one
// carries none. The thread's id is returned.
func TestADiscussionIsPostedWithItsPosition(t *testing.T) {
	client, transport := clientWith("a-token",
		reply{status: 201, body: `{"id":"abc123"}`}, reply{status: 201, body: `{"id":"def456"}`})

	id, failure := client.CreateDiscussion(Project{ID: 213827}, 5, "on a line", &DiffPosition{
		BaseSHA: "b", StartSHA: "s", HeadSHA: "h", OldPath: "README.md", NewPath: "README.md",
		New:        668,
		RangeStart: &DiffLine{New: 667, Code: "c_0_667"},
		RangeEnd:   &DiffLine{Old: 600, New: 668, Code: "c_600_668"},
	})
	if failure != nil || id != "abc123" {
		t.Fatalf("id %q, failure %v", id, failure)
	}
	if _, failure := client.CreateDiscussion(Project{ID: 213827}, 5, "general", nil); failure != nil {
		t.Fatal(failure)
	}

	requests := transport.requests
	if len(requests) != 2 || requests[0].Method != "POST" ||
		!strings.HasSuffix(requests[0].URL.Path, "/projects/213827/merge_requests/5/discussions") {
		t.Fatalf("requests %v", transport.urls())
	}

	first := decodeBody(t, requests[0].Body)
	position := first["position"].(map[string]any)
	if position["position_type"] != "text" || position["new_line"] != float64(668) ||
		position["old_line"] != nil || position["start_sha"] != "s" {
		t.Errorf("position %v", position)
	}
	lineRange := position["line_range"].(map[string]any)
	start, end := lineRange["start"].(map[string]any), lineRange["end"].(map[string]any)
	// An added line is typed new; a line on both sides carries no type.
	if start["type"] != "new" || start["line_code"] != "c_0_667" || end["type"] != nil ||
		end["old_line"] != float64(600) || end["new_line"] != float64(668) {
		t.Errorf("range %v", lineRange)
	}

	if _, present := decodeBody(t, requests[1].Body)["position"]; present {
		t.Error("a general comment carried a position")
	}
}

// A removed line is typed old and has only its old number.
func TestARemovedLineIsTypedOld(t *testing.T) {
	end := rangeEnd(DiffLine{Old: 41, Code: "c_41_0"})
	if end["type"] != "old" || end["old_line"] != 41 || end["new_line"] != nil {
		t.Errorf("%v", end)
	}
}

// A refusal is a typed failure and no id.
func TestARefusedDiscussionIsAFailure(t *testing.T) {
	client, _ := clientWith("a-token", reply{status: 403, body: `{"message":"403 Forbidden"}`})

	id, failure := client.CreateDiscussion(Project{ID: 1}, 5, "hi", nil)
	if failure == nil || failure.Kind != EndpointClosed || id != "" {
		t.Errorf("id %q, failure %+v", id, failure)
	}
}

func decodeBody(t *testing.T, body io.ReadCloser) map[string]any {
	t.Helper()

	if body == nil {
		t.Fatal("no body")
	}
	raw, _ := io.ReadAll(body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}

	return decoded
}
