// Package review turns a review written somewhere else — self-review's
// review.xml — into the inline comments GitLab takes on a merge request.
//
// The hard part is the position. GitLab anchors a diff comment by the line's
// number on the old side, the new side, or both, and which it needs depends
// on what the line is: an added line has only a new number, a removed line
// only an old one, and an unchanged line both — inside a hunk or outside it.
// A review tool records one side. This package reads the merge request's own
// diff to supply the other, so the comment lands on the line that was meant.
package review

import (
	"regexp"
	"strconv"
	"strings"
)

// LineKind is what a line is in the diff.
type LineKind int

const (
	// Unchanged is a line on both sides: context in a hunk, or anywhere
	// outside the hunks.
	Unchanged LineKind = iota
	// Added is a line only the new side has.
	Added
	// Removed is a line only the old side has.
	Removed
)

// Side is which version of the file a line number counts in.
type Side int

const (
	// NewSide counts lines in the file as the merge request leaves it.
	NewSide Side = iota
	// OldSide counts lines in the file as the target had it.
	OldSide
)

// Line is one line's place on both sides. Old or New is zero when the line
// does not exist on that side.
type Line struct {
	Old, New int
	Kind     LineKind
}

// FileDiff is one file's part of a unified diff.
type FileDiff struct {
	OldPath, NewPath string
	hunks            []hunk
}

type hunk struct {
	oldStart, oldCount int
	newStart, newCount int
	lines              []Line
}

var (
	gitHeader  = regexp.MustCompile(`^diff --git a/(.*) b/(.*)$`)
	hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
)

// ParseDiff reads a unified git diff into its files, keyed by new path (and
// by old path too, where a rename makes them differ).
func ParseDiff(diff string) map[string]*FileDiff {
	files := map[string]*FileDiff{}
	var file *FileDiff
	var current *hunk
	oldLine, newLine := 0, 0

	for _, text := range strings.Split(diff, "\n") {
		if m := gitHeader.FindStringSubmatch(text); m != nil {
			file = &FileDiff{OldPath: m[1], NewPath: m[2]}
			files[file.NewPath] = file
			files[file.OldPath] = file
			current = nil

			continue
		}
		if file == nil {
			continue
		}

		switch {
		case strings.HasPrefix(text, "--- ") && current == nil:
			file.OldPath = strings.TrimPrefix(strings.TrimPrefix(text, "--- "), "a/")
		case strings.HasPrefix(text, "+++ ") && current == nil:
			file.NewPath = strings.TrimPrefix(strings.TrimPrefix(text, "+++ "), "b/")
		case strings.HasPrefix(text, "@@"):
			m := hunkHeader.FindStringSubmatch(text)
			if m == nil {
				current = nil

				continue
			}
			parsed := hunk{
				oldStart: atoi(m[1]), oldCount: countOr1(m[2]),
				newStart: atoi(m[3]), newCount: countOr1(m[4]),
			}
			file.hunks = append(file.hunks, parsed)
			current = &file.hunks[len(file.hunks)-1]
			oldLine, newLine = parsed.oldStart, parsed.newStart
		case current == nil:
			continue
		case strings.HasPrefix(text, "+"):
			current.lines = append(current.lines, Line{New: newLine, Kind: Added})
			newLine++
		case strings.HasPrefix(text, "-"):
			current.lines = append(current.lines, Line{Old: oldLine, Kind: Removed})
			oldLine++
		case strings.HasPrefix(text, " "):
			current.lines = append(current.lines, Line{Old: oldLine, New: newLine, Kind: Unchanged})
			oldLine++
			newLine++
		}
	}

	// /dev/null is the side a new or deleted file does not have; it is not a
	// file anybody comments on.
	delete(files, "/dev/null")

	return files
}

// Locate is a line's place on both sides, given its number on one.
//
// A line inside a hunk is read off the hunk. A line outside every hunk is
// unchanged, and its number on the other side is shifted by however many
// lines the hunks before it added or removed.
func (f *FileDiff) Locate(side Side, number int) Line {
	shift := 0
	for _, h := range f.hunks {
		for _, line := range h.lines {
			if (side == NewSide && line.New == number) || (side == OldSide && line.Old == number) {
				return line
			}
		}

		end := h.newStart + h.newCount
		if side == OldSide {
			end = h.oldStart + h.oldCount
		}
		if number >= end {
			shift += h.newCount - h.oldCount
		}
	}

	if side == NewSide {
		return Line{Old: number - shift, New: number, Kind: Unchanged}
	}

	return Line{Old: number, New: number + shift, Kind: Unchanged}
}

func atoi(text string) int {
	n, _ := strconv.Atoi(text)

	return n
}

// countOr1 is a hunk header's line count: absent means one.
func countOr1(text string) int {
	if text == "" {
		return 1
	}

	return atoi(text)
}
