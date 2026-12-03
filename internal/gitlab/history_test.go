package gitlab

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// "Since the tag" is git's tag..branch, asked of the commits endpoint as a
// revision range, and the answer is the SHAs in it.
func TestCommitsBetweenAsksForTheRangeAndReturnsItsSHAs(t *testing.T) {
	client, transport := clientWith("", ok(`[{"id":"5eddb0a8"},{"id":"cbda7e31"}]`))

	shas, failure := client.CommitsBetween(pathauto(t), "2.1.1", "2.1.x")
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if strings.Join(shas, ",") != "5eddb0a8,cbda7e31" {
		t.Errorf("got %v", shas)
	}
	if url := transport.urls()[0]; !strings.Contains(url, "/projects/11/repository/commits?ref_name=2.1.1..2.1.x") {
		t.Errorf("requested %q", url)
	}
}

// A short page is the last one, and the next page is asked for only while
// pages are full: a release with more than a page of commits must not lose
// the rest.
func TestCommitsBetweenReadsEveryPage(t *testing.T) {
	full := make([]string, 0, historyPageSize)
	for i := range historyPageSize {
		full = append(full, fmt.Sprintf(`{"id":"sha%d"}`, i))
	}
	client, transport := clientWith("", ok("["+strings.Join(full, ",")+"]"), ok(`[{"id":"last"}]`))

	shas, failure := client.CommitsBetween(pathauto(t), "1.0.0", "1.x")
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if len(shas) != historyPageSize+1 || shas[historyPageSize] != "last" {
		t.Errorf("got %d commits", len(shas))
	}
	if urls := transport.urls(); len(urls) != 2 || !strings.Contains(urls[1], "page=2") {
		t.Errorf("requested %v", urls)
	}
}

// A server that never ends the list is a fault, not a long release: a
// truncated list would be release notes quietly missing changes.
func TestAListThatNeverEndsIsMalformedRatherThanTruncated(t *testing.T) {
	full := make([]string, 0, historyPageSize)
	for i := range historyPageSize {
		full = append(full, fmt.Sprintf(`{"id":"sha%d"}`, i))
	}
	page := ok("[" + strings.Join(full, ",") + "]")
	client, transport := clientWith("")
	transport.fallback = &page

	_, failure := client.CommitsBetween(pathauto(t), "1.0.0", "1.x")
	if failure == nil || failure.Kind != MalformedResponse {
		t.Fatalf("got %v, want a malformed response", failure)
	}
	if len(transport.requests) != MaxPages {
		t.Errorf("made %d requests, want %d", len(transport.requests), MaxPages)
	}
}

func TestAFailedCommitReadIsTheFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 404, body: `{"message":"404 Not Found"}`})

	if _, failure := client.CommitsBetween(pathauto(t), "1.0.0", "1.x"); failure == nil || failure.Kind != NotFound {
		t.Errorf("got %v", failure)
	}
}

// A tag is in a branch's history when nothing in the tag is missing from the
// branch: branch..tag is empty.
func TestATagIsReachableWhenNothingInItIsMissingFromTheBranch(t *testing.T) {
	client, transport := clientWith("", ok(`[]`), ok(`[{"id":"elsewhere"}]`))

	reachable, failure := client.TagReachable(pathauto(t), "2.1.2", "2.1.x")
	if failure != nil || !reachable {
		t.Errorf("got %v (%v), want reachable", reachable, failure)
	}
	if url := transport.urls()[0]; !strings.Contains(url, "ref_name=2.1.x..2.1.2") {
		t.Errorf("requested %q", url)
	}

	reachable, failure = client.TagReachable(pathauto(t), "2.0.1", "2.1.x")
	if failure != nil || reachable {
		t.Errorf("got %v (%v), want unreachable", reachable, failure)
	}
}

func TestAFailedReachabilityCheckIsTheFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 500, body: `{"message":"500"}`})

	if _, failure := client.TagReachable(pathauto(t), "1.0.0", "1.x"); failure == nil {
		t.Error("a failed read answered")
	}
}

// Merged into the branch, bounded by update time when there is a bound and
// not at all when there is not.
func TestMergedIntoNarrowsByBranchAndBound(t *testing.T) {
	client, transport := clientWith("",
		ok(`[{"iid":3,"state":"merged","squash_commit_sha":"5eddb0a8","merge_commit_sha":null}]`),
		ok(`[]`),
	)

	merged, failure := client.MergedInto(pathauto(t), "2.1.x", time.Date(2026, 12, 1, 23, 0, 0, 0, time.UTC))
	if failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if len(merged) != 1 || merged[0].SquashCommitSHA != "5eddb0a8" || merged[0].MergeCommitSHA != "" {
		t.Errorf("got %+v", merged)
	}
	url := transport.urls()[0]
	for _, want := range []string{"state=merged", "scope=all", "target_branch=2.1.x", "updated_after=2026-12-01T23%3A00%3A00Z"} {
		if !strings.Contains(url, want) {
			t.Errorf("requested %q, missing %q", url, want)
		}
	}

	if _, failure := client.MergedInto(pathauto(t), "2.1.x", time.Time{}); failure != nil {
		t.Fatalf("unexpected failure: %v", failure)
	}
	if url := transport.urls()[1]; strings.Contains(url, "updated_after") {
		t.Errorf("an unbounded listing was bounded: %q", url)
	}
}

func TestAFailedMergedListingIsTheFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 500, body: `{"message":"500"}`})

	if _, failure := client.MergedInto(pathauto(t), "1.x", time.Time{}); failure == nil {
		t.Error("a failed read answered")
	}
}

// What landed is round-tripped, so a merge request read back from a snapshot
// can still be placed in history.
func TestTheLandedCommitsRoundTrip(t *testing.T) {
	original := MergeRequest{IID: 2, MergeCommitSHA: "m", SquashCommitSHA: "s"}

	back := mergeRequestFrom(payload{data: original.ToAPIMap()})
	if back.MergeCommitSHA != "m" || back.SquashCommitSHA != "s" {
		t.Errorf("got %+v", back)
	}
}
