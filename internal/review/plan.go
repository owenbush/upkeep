package review

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Refs are the three commits that pin a diff comment to one version of a
// merge request's diff: diff_refs on the merge request.
type Refs struct {
	Base, Start, Head string
}

// Position is where a comment goes, in GitLab's terms. Nil on a Planned
// comment means a general comment on the merge request rather than one on a
// line.
type Position struct {
	OldPath, NewPath string
	// Old and New are the anchor line, the last of a range.
	Old, New int
	// RangeStart is the first line of a multi-line comment; nil for one line.
	RangeStart *Line
	RangeEnd   Line
}

// Planned is one comment ready to post.
type Planned struct {
	// Where is "path:line" or "path:start-end", for showing before posting.
	Where    string
	Body     string
	Position *Position
	// Note explains a comment that will not land as written, e.g. a file
	// that is not part of the merge request.
	Note string
	// Key identifies the comment across runs, so a retry skips what already
	// posted.
	Key string
}

// Plan is everything a review would post, and what it leaves out.
type Plan struct {
	Comments []Planned
	// Skipped counts what is deliberately not posted, by reason.
	Skipped map[string]int
}

// Build turns a review into the comments to post on a merge request whose
// diff is the one given.
func Build(document *Document, diff string) Plan {
	files := ParseDiff(diff)
	plan := Plan{Skipped: map[string]int{}}

	for _, file := range document.Files {
		for _, comment := range file.Comments {
			// A comment carrying a remote id came from the forge: self-review
			// shows a merge request's existing threads. It is already there.
			if comment.RemoteID != "" {
				for _, reply := range comment.Replies {
					if reply.RemoteID == "" {
						plan.Skipped["replies to existing threads (not posted yet)"]++
					}
				}

				continue
			}
			if len(comment.Attachment) > 0 {
				plan.Skipped["attachments (the comment is posted without them)"] += len(comment.Attachment)
			}
			if len(comment.Replies) > 0 {
				plan.Skipped["replies written in the review (only the first comment is posted)"] += len(comment.Replies)
			}

			plan.Comments = append(plan.Comments, planComment(file.Path, comment, files[file.Path]))
		}
	}

	return plan
}

func planComment(path string, comment Comment, file *FileDiff) Planned {
	side, start, end := NewSide, comment.NewStart, comment.NewEnd
	if start == 0 {
		side, start, end = OldSide, comment.OldStart, comment.OldEnd
	}
	if end < start {
		end = start
	}

	planned := Planned{Where: where(path, start, end), Key: key(path, side, start, end, comment.Body)}

	switch {
	case start == 0:
		// A file-level comment: GitLab's file position is newer than the
		// instances this has to work on, so it is said in the text instead.
		planned.Where = path
		planned.Body = "**`" + path + "`**\n\n" + body(comment, NewSide, 0)
	case file == nil:
		planned.Body = fmt.Sprintf("**`%s`, %s**\n\n%s", path, lineWords(start, end), body(comment, side, 0))
		planned.Note = "not part of this merge request's diff, so posted as a general comment"
	default:
		first, last := file.Locate(side, start), file.Locate(side, end)
		planned.Position = &Position{OldPath: file.OldPath, NewPath: file.NewPath, Old: last.Old, New: last.New, RangeEnd: last}
		if end > start {
			planned.Position.RangeStart = &first
		}
		planned.Body = body(comment, side, end-start)
	}

	return planned
}

// body is what is posted: the category as a lead-in, the text, and a
// suggestion GitLab can apply where it can be one.
func body(comment Comment, side Side, extraLines int) string {
	text := strings.TrimSpace(comment.Body)
	if category := strings.TrimSpace(comment.Category); category != "" {
		text = "**" + category + ":** " + text
	}

	if comment.Suggestion == nil {
		return text
	}

	proposed := strings.TrimRight(comment.Suggestion.Proposed, "\n")
	// A suggestion replaces lines of the new file, so only a comment on the
	// new side can carry one GitLab will apply. Elsewhere it is shown.
	if side == NewSide {
		return fmt.Sprintf("%s\n\n```suggestion:-%d+0\n%s\n```", text, extraLines, proposed)
	}

	return fmt.Sprintf("%s\n\nSuggested:\n\n```\n%s\n```", text, proposed)
}

// LineCode is GitLab's identifier for a line in a diff, which a multi-line
// comment's range is given in: the SHA-1 of the path and the line's two
// numbers. SHA-1 because that is GitLab's definition, not for security.
func LineCode(path string, line Line) string {
	sum := sha1.Sum([]byte(path))

	return fmt.Sprintf("%s_%d_%d", hex.EncodeToString(sum[:]), line.Old, line.New)
}

func key(path string, side Side, start, end int, text string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%d\x00%d\x00%d\x00%s", path, side, start, end, text)))

	return hex.EncodeToString(sum[:8])
}

func where(path string, start, end int) string {
	if end > start {
		return fmt.Sprintf("%s:%d-%d", path, start, end)
	}

	return fmt.Sprintf("%s:%d", path, start)
}

func lineWords(start, end int) string {
	if end > start {
		return fmt.Sprintf("lines %d-%d", start, end)
	}

	return fmt.Sprintf("line %d", start)
}
