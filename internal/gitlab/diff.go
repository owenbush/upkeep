package gitlab

import (
	"fmt"
	"net/http"
)

// MergeRequestDiff is a merge request's changes as one unified diff: what
// GitLab's Changes tab shows, between the merge base and the head of its
// latest version.
//
// Not the merge ref, which is what CI and `mr:check` test. The two differ by
// whatever has landed on the target since the branch was cut, and a review
// reads the contributor's change, which is also the diff GitLab anchors
// inline comments to. Plain text, and served anonymously for a public
// project, like every read.
func (c *Client) MergeRequestDiff(project Project, iid int) (string, *Failure) {
	requestURL := fmt.Sprintf("%s/projects/%d/merge_requests/%d/raw_diffs", c.apiBase, project.ID, iid)
	browserURL := mergeRequestBrowserURL(project, iid) + "/diffs"

	response, raw, err := c.send(http.MethodGet, requestURL, nil)
	if err != nil {
		return "", transportError("HTTP transport failure: "+err.Error(), browserURL)
	}
	if response.StatusCode >= 400 {
		return "", failureFor(response.StatusCode, errorDetail(raw), browserURL, 0)
	}

	return string(raw), nil
}
