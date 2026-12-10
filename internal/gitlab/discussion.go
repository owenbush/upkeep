package gitlab

import (
	"fmt"
	"net/http"
)

// DiffLine is one end of a comment's line range: its number on each side,
// zero for a side it is not on.
type DiffLine struct {
	Old, New int
	// Code is GitLab's line_code for the line.
	Code string
}

// DiffPosition anchors a comment to a line of a merge request's diff.
type DiffPosition struct {
	BaseSHA, StartSHA, HeadSHA string
	OldPath, NewPath           string
	// Old and New are the anchor line: an added line has only New, a removed
	// line only Old, an unchanged line both.
	Old, New int
	// RangeStart, when set, makes it a comment on every line from there to
	// RangeEnd.
	RangeStart, RangeEnd *DiffLine
}

// CreateDiscussion starts a thread on a merge request: on a line of its diff
// when position is given, on the merge request as a whole when it is nil.
//
// Refused before any request without a credential, like every write.
// Verified on git.drupalcode.org: an added line, an unchanged line inside and
// outside a hunk, a multi-line range and a suggestion block all land as diff
// notes (sdc_showcase !5).
func (c *Client) CreateDiscussion(project Project, iid int, body string, position *DiffPosition) (string, *Failure) {
	browserURL := mergeRequestBrowserURL(project, iid)
	if c.IsAnonymous() {
		return "", unauthorized(browserURL)
	}

	payload := map[string]any{"body": body}
	if position != nil {
		payload["position"] = positionPayload(*position)
	}

	data, failure := c.request(http.MethodPost,
		fmt.Sprintf("%s/projects/%d/merge_requests/%d/discussions", c.apiBase, project.ID, iid),
		payload, browserURL)
	if failure != nil {
		return "", failure
	}

	created, _ := data.(map[string]any)
	id, _ := created["id"].(string)

	return id, nil
}

func positionPayload(position DiffPosition) map[string]any {
	built := map[string]any{
		"position_type": "text",
		"base_sha":      position.BaseSHA,
		"start_sha":     position.StartSHA,
		"head_sha":      position.HeadSHA,
		"old_path":      position.OldPath,
		"new_path":      position.NewPath,
	}
	if position.Old > 0 {
		built["old_line"] = position.Old
	}
	if position.New > 0 {
		built["new_line"] = position.New
	}
	if position.RangeStart != nil && position.RangeEnd != nil {
		built["line_range"] = map[string]any{
			"start": rangeEnd(*position.RangeStart),
			"end":   rangeEnd(*position.RangeEnd),
		}
	}

	return built
}

// rangeEnd is one end of a line_range. Its type says which side the line is
// on, and is left out for a line on both.
func rangeEnd(line DiffLine) map[string]any {
	end := map[string]any{"line_code": line.Code}
	switch {
	case line.Old > 0 && line.New > 0:
		end["old_line"], end["new_line"] = line.Old, line.New
	case line.New > 0:
		end["type"], end["new_line"] = "new", line.New
	default:
		end["type"], end["old_line"] = "old", line.Old
	}

	return end
}
