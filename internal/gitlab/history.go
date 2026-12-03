package gitlab

import (
	"fmt"
	"net/url"
	"time"
)

// historyPageSize is the page size for the history reads below; a page
// shorter than this is the last one.
const historyPageSize = 100

// CommitsBetween is the SHAs of the commits reachable from to and not from
// from — git's from..to — newest first.
//
// This is what "since the last tag" means: history, not dates. A merge
// request's dates are when GitLab touched it, and the one that produced a
// tagged commit is always touched at or after that commit's date, so a date
// boundary always lists the release's own last change as new.
func (c *Client) CommitsBetween(project Project, from, to string) ([]string, *Failure) {
	query := url.Values{}
	query.Set("ref_name", from+".."+to)
	browserURL := fmt.Sprintf("%s/-/compare/%s...%s", project.WebURL, from, to)

	rows, failure := c.allRows(
		fmt.Sprintf("%s/projects/%d/repository/commits?%s", c.apiBase, project.ID, query.Encode()),
		browserURL, "commits",
	)
	if failure != nil {
		return nil, failure
	}

	shas := make([]string, 0, len(rows))
	for _, row := range rows {
		if sha := (payload{data: row}).str("id", ""); sha != "" {
			shas = append(shas, sha)
		}
	}

	return shas, nil
}

// TagReachable reports whether tag is in branch's history: whether branch..tag
// is empty. A tag cut on another release line is not, and is no boundary for
// this one.
func (c *Client) TagReachable(project Project, tag, branch string) (bool, *Failure) {
	query := url.Values{}
	query.Set("ref_name", branch+".."+tag)
	query.Set("per_page", "1")

	rows, failure := c.rows(
		fmt.Sprintf("%s/projects/%d/repository/commits?%s", c.apiBase, project.ID, query.Encode()),
		project.WebURL+"/-/tags", "commits",
	)
	if failure != nil {
		return false, failure
	}

	return len(rows) == 0, nil
}

// MergedInto is the merge requests merged into branch ("" for any branch),
// updated after since (the zero time for all of them), oldest first.
//
// GitLab cannot filter on merge date, so updated_after is only a way of
// keeping the list short: it is a superset of what merged after since, and
// the caller narrows it by history (see CommitsBetween).
func (c *Client) MergedInto(project Project, branch string, since time.Time) ([]MergeRequest, *Failure) {
	query := url.Values{}
	query.Set("state", "merged")
	query.Set("scope", "all")
	if branch != "" {
		query.Set("target_branch", branch)
	}
	query.Set("order_by", "created_at")
	query.Set("sort", "asc")
	if !since.IsZero() {
		query.Set("updated_after", since.UTC().Format(time.RFC3339))
	}

	rows, failure := c.allRows(
		fmt.Sprintf("%s/projects/%d/merge_requests?%s", c.apiBase, project.ID, query.Encode()),
		project.WebURL+"/-/merge_requests?state=merged", "merge requests",
	)
	if failure != nil {
		return nil, failure
	}

	list := make([]MergeRequest, 0, len(rows))
	for _, row := range rows {
		list = append(list, mergeRequestFrom(payload{data: row}))
	}

	return list, nil
}

// allRows reads every page of a collection, ending at the first short page.
//
// A server that never hands back a short page is a protocol fault, and ends as
// a malformed response after MaxPages rather than as an unbounded loop — and
// rather than as a silently truncated list, which for release notes would be
// a draft quietly missing changes.
func (c *Client) allRows(requestURL, browserURL, what string) ([]map[string]any, *Failure) {
	all := []map[string]any{}

	for page := 1; page <= MaxPages; page++ {
		rows, failure := c.rows(
			fmt.Sprintf("%s&per_page=%d&page=%d", requestURL, historyPageSize, page), browserURL, what,
		)
		if failure != nil {
			return nil, failure
		}
		all = append(all, rows...)
		if len(rows) < historyPageSize {
			return all, nil
		}
	}

	return nil, malformedResponse(
		fmt.Sprintf("The %s list did not end within %d pages; giving up.", what, MaxPages),
		0,
		browserURL,
	)
}
