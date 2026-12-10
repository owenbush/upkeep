package review

import (
	"os"
	"strings"
	"testing"
)

func readTestdata(t *testing.T, name string) string {
	t.Helper()

	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}

	return string(raw)
}

// Every kind of line is placed on both sides: read off a hunk where it is in
// one, shifted by the hunks before it where it is not.
func TestLocatePlacesEveryKindOfLine(t *testing.T) {
	file := ParseDiff(readTestdata(t, "two-hunks.diff"))["src/Cleaner.php"]

	cases := map[string]struct {
		side   Side
		number int
		want   Line
	}{
		"context in a hunk, by its new number":     {NewSide, 10, Line{Old: 10, New: 10, Kind: Unchanged}},
		"context in a hunk, by its old number":     {OldSide, 12, Line{Old: 12, New: 13, Kind: Unchanged}},
		"an added line":                            {NewSide, 12, Line{New: 12, Kind: Added}},
		"a removed line":                           {OldSide, 11, Line{Old: 11, Kind: Removed}},
		"before every hunk":                        {NewSide, 3, Line{Old: 3, New: 3, Kind: Unchanged}},
		"the first line after a hunk":              {NewSide, 15, Line{Old: 14, New: 15, Kind: Unchanged}},
		"between the hunks, shifted by the first":  {NewSide, 20, Line{Old: 19, New: 20, Kind: Unchanged}},
		"between the hunks, from the old side":     {OldSide, 19, Line{Old: 19, New: 20, Kind: Unchanged}},
		"after both, shifted by both":              {NewSide, 100, Line{Old: 100, New: 100, Kind: Unchanged}},
		"after both, from the old side":            {OldSide, 100, Line{Old: 100, New: 100, Kind: Unchanged}},
		"a removed line in the second hunk":        {OldSide, 41, Line{Old: 41, Kind: Removed}},
		"context after a removal, by its new side": {NewSide, 42, Line{Old: 42, New: 42, Kind: Unchanged}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := file.Locate(tc.side, tc.number); got != tc.want {
				t.Errorf("Locate(%v, %d) = %+v, want %+v", tc.side, tc.number, got, tc.want)
			}
		})
	}
}

// A rename is found by either name and keeps both; /dev/null is nobody's file.
func TestParseDiffKeepsBothNamesOfARename(t *testing.T) {
	files := ParseDiff(readTestdata(t, "two-hunks.diff"))

	renamed := files["new/Name.php"]
	if renamed == nil || files["old/Name.php"] != renamed {
		t.Fatalf("the rename is not under both names: %v", files)
	}
	if renamed.OldPath != "old/Name.php" || renamed.NewPath != "new/Name.php" {
		t.Errorf("paths %q -> %q", renamed.OldPath, renamed.NewPath)
	}
	if _, present := files["/dev/null"]; present {
		t.Error("/dev/null was kept as a file")
	}
	added := files["added.txt"]
	if added == nil || added.Locate(NewSide, 2) != (Line{New: 2, Kind: Added}) {
		t.Errorf("a new file's lines are not added lines: %+v", added)
	}
}

// A malformed hunk header ends that hunk rather than misnumbering the lines
// under it.
func TestAMalformedHunkHeaderIsNotGuessedAt(t *testing.T) {
	file := ParseDiff("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ nonsense @@\n+line\n")["x"]
	if got := file.Locate(NewSide, 1); got != (Line{Old: 1, New: 1, Kind: Unchanged}) {
		t.Errorf("%+v", got)
	}
}

func TestParseReadsSelfReviewAndWhatItWasOf(t *testing.T) {
	document, err := Parse([]byte(readTestdata(t, "review-v3.xml")))
	if err != nil {
		t.Fatal(err)
	}
	if len(document.Files) != 2 || len(document.Files[0].Comments) != 7 {
		t.Fatalf("%+v", document)
	}
	if got := document.ReviewedHead(); got != "f1deef1f5f42" {
		t.Errorf("reviewed head %q", got)
	}

	if _, err := Parse([]byte("not xml")); err == nil {
		t.Error("garbage parsed")
	}
}

func TestReviewedHeadReadsWhatTheFileSays(t *testing.T) {
	cases := map[string]struct {
		document Document
		want     string
	}{
		"the remote head wins":        {Document{HeadSHA: "ABCDEF1234", GitDiffArgs: "1111111..2222222"}, "abcdef1234"},
		"a range of two commits":      {Document{GitDiffArgs: "--stat-free 1111111...2222222"}, "2222222"},
		"a branch name says nothing":  {Document{GitDiffArgs: "main..feature"}, ""},
		"a working tree says nothing": {Document{GitDiffArgs: "--staged"}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.document.ReviewedHead(); got != tc.want {
				t.Errorf("%q", got)
			}
		})
	}
}

// The whole review, planned against the diff it was of.
func TestBuildPlansEveryComment(t *testing.T) {
	document, err := Parse([]byte(readTestdata(t, "review-v3.xml")))
	if err != nil {
		t.Fatal(err)
	}
	plan := Build(document, readTestdata(t, "two-hunks.diff"))

	if len(plan.Comments) != 7 {
		t.Fatalf("%d comments: %+v", len(plan.Comments), plan.Comments)
	}
	byWhere := map[string]Planned{}
	for _, comment := range plan.Comments {
		byWhere[comment.Where] = comment
	}

	// One added line: only its new number, and the category leads.
	added := byWhere["src/Cleaner.php:11"]
	if added.Position == nil || added.Position.New != 11 || added.Position.Old != 0 || added.Position.RangeStart != nil {
		t.Errorf("added line: %+v", added.Position)
	}
	if added.Body != "**question:** Why rewrite this?" {
		t.Errorf("body %q", added.Body)
	}

	// A range ending on an added line carries both ends and a suggestion
	// reaching back over the first line.
	ranged := byWhere["src/Cleaner.php:11-12"]
	if ranged.Position == nil || ranged.Position.RangeStart == nil ||
		*ranged.Position.RangeStart != (Line{New: 11, Kind: Added}) || ranged.Position.RangeEnd != (Line{New: 12, Kind: Added}) {
		t.Errorf("range: %+v", ranged.Position)
	}
	if !strings.HasSuffix(ranged.Body, "```suggestion:-1+0\neleven and a bit\n```") {
		t.Errorf("suggestion %q", ranged.Body)
	}

	// A removed line has only its old number, and its suggestion is shown,
	// not offered, since GitLab applies suggestions to the new file.
	removed := byWhere["src/Cleaner.php:41"]
	if removed.Position == nil || removed.Position.Old != 41 || removed.Position.New != 0 {
		t.Errorf("removed line: %+v", removed.Position)
	}
	if strings.Contains(removed.Body, "```suggestion") || !strings.Contains(removed.Body, "Suggested:") {
		t.Errorf("removed-line suggestion %q", removed.Body)
	}

	// A start with no end is one line.
	if only := byWhere["src/Cleaner.php:13"]; only.Position == nil || only.Position.RangeStart != nil || only.Position.New != 13 {
		t.Errorf("start only: %+v", only)
	}

	// Outside every hunk: both numbers.
	outside := byWhere["src/Cleaner.php:100"]
	if outside.Position == nil || outside.Position.Old != 100 || outside.Position.New != 100 {
		t.Errorf("outside: %+v", outside.Position)
	}

	// A file-level comment and a file not in the diff become general
	// comments that say where they are about.
	whole := byWhere["src/Cleaner.php"]
	if whole.Position != nil || !strings.HasPrefix(whole.Body, "**`src/Cleaner.php`**") {
		t.Errorf("file-level: %+v", whole)
	}
	elsewhere := byWhere["not/in/the/diff.php:3-4"]
	if elsewhere.Position != nil || elsewhere.Note == "" || !strings.Contains(elsewhere.Body, "`not/in/the/diff.php`, lines 3-4") {
		t.Errorf("not in the diff: %+v", elsewhere)
	}

	// What is left out is counted, by reason.
	want := map[string]int{
		"replies to existing threads (not posted yet)":                     1,
		"attachments (the comment is posted without them)":                 1,
		"replies written in the review (only the first comment is posted)": 1,
	}
	for reason, count := range want {
		if plan.Skipped[reason] != count {
			t.Errorf("skipped %q: %d, want %d (%v)", reason, plan.Skipped[reason], count, plan.Skipped)
		}
	}

	// Keys tell comments apart, and are stable across runs.
	if added.Key == ranged.Key || added.Key != Build(document, readTestdata(t, "two-hunks.diff")).Comments[0].Key {
		t.Error("keys are not distinct and stable")
	}
}

// GitLab's line_code: the SHA-1 of the path and the two numbers. The value
// is the one GitLab accepted on sdc_showcase !5.
func TestLineCode(t *testing.T) {
	got := LineCode("README.md", Line{Old: 666, New: 667})
	if got != "8ec9a00bfd09b3190ac6b22251dbb1aa95a0579d_666_667" {
		t.Errorf("%q", got)
	}
}

func TestLineWordsSaysOneOrSeveral(t *testing.T) {
	if lineWords(3, 3) != "line 3" || lineWords(3, 4) != "lines 3-4" {
		t.Error(lineWords(3, 3), lineWords(3, 4))
	}
}
