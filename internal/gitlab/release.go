package gitlab

import (
	"fmt"
	"net/url"
)

// CommitSHA resolves a ref — a branch, a tag, or a commit SHA, short or full —
// to the full SHA of the commit it names.
//
// A release pushes a SHA, never a name, so the commit shown at the prompt is
// exactly the commit tagged: a branch that moves between the two is caught by
// comparing, not silently released.
func (c *Client) CommitSHA(project Project, ref string) (string, *Failure) {
	browserURL := project.WebURL + "/-/commit/" + ref
	data, failure := c.get(
		fmt.Sprintf("%s/projects/%d/repository/commits/%s", c.apiBase, project.ID, url.PathEscape(ref)),
		browserURL,
	)
	if failure != nil {
		return "", failure
	}

	commit, failure := object(data, "commit", browserURL)
	if failure != nil {
		return "", failure
	}
	sha := commit.str("id", "")
	if sha == "" {
		return "", malformedResponse(fmt.Sprintf("GitLab named no SHA for %q.", ref), 200, browserURL)
	}

	return sha, nil
}

// CommitPipeline is the latest pipeline GitLab ran on a commit, or nil when it
// ran none.
func (c *Client) CommitPipeline(project Project, sha string) (*Pipeline, *Failure) {
	query := url.Values{}
	query.Set("sha", sha)
	query.Set("per_page", "1")

	rows, failure := c.rows(
		fmt.Sprintf("%s/projects/%d/pipelines?%s", c.apiBase, project.ID, query.Encode()),
		project.WebURL+"/-/pipelines", "pipelines",
	)
	if failure != nil || len(rows) == 0 {
		return nil, failure
	}

	pipeline := pipelineFrom(payload{data: rows[0]})
	if pipeline.ProjectID == 0 {
		pipeline.ProjectID = project.ID
	}

	return &pipeline, nil
}
