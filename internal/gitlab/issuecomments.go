package gitlab

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/owenbush/upkeep/internal/drupal"
)

// The comments on a GitLab issue, for a project whose queue has moved there.
//
// **Read through GraphQL, not REST, because REST refuses an anonymous read.**
// Measured on helper issue 3619172: `/projects/:id/issues/:iid/notes` answers
// 401 without a credential, while the issue itself and the GraphQL `notes`
// connection on it both answer anonymously. Reading needs no credential
// everywhere else in upkeep, and a command that showed a migrated issue's
// comments only to somebody with a token would be the one exception — for an
// issue anyone can read in a browser. One query also returns what REST would
// have taken one request per page for.
//
// System notes are dropped: "set status to **To do**" and label changes are
// GitLab recording its own bookkeeping, already summarised by the status the
// issue carries. What is left is what people wrote.

// commentQuery asks for one page of an issue's notes, oldest first, which is
// the connection's own order.
const commentQuery = `query($path: ID!, $iid: String!, $after: String) {
  project(fullPath: $path) {
    issue(iid: $iid) {
      notes(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes { system body createdAt author { username } }
      }
    }
  }
}`

// maxCommentPages bounds the read as maxIssuePages bounds the listing.
const maxCommentPages = 10

// IssueComments is every comment a person left on an issue, oldest first.
func (c *Client) IssueComments(project Project, iid int) ([]drupal.IssueComment, *Failure) {
	browserURL := fmt.Sprintf("%s/-/work_items/%d", project.WebURL, iid)
	comments := []drupal.IssueComment{}
	var after any

	for range maxCommentPages {
		notes, failure := c.commentPage(project, iid, after, browserURL)
		if failure != nil {
			return nil, failure
		}

		for _, node := range rowsUnder(notes.data, "nodes") {
			note := payload{data: node}
			if note.boolOr("system", false) {
				continue
			}
			comments = append(comments, commentFrom(note))
		}

		pageInfo, _ := notes.child("pageInfo")
		if !pageInfo.boolOr("hasNextPage", false) {
			return comments, nil
		}
		after = pageInfo.str("endCursor", "")
	}

	// The bound was reached with more to read. A failure rather than the
	// pages in hand, because a thread cut off reads as the whole conversation
	// and nothing at the call site could tell the two apart.
	return nil, malformedResponse(
		fmt.Sprintf("issue #%d has more than %d pages of comments; stopped reading.", iid, maxCommentPages),
		http.StatusOK, browserURL)
}

// commentPage asks for one page and narrows the answer to the notes
// connection, or says why it is not there.
//
// GraphQL reports most problems as a 200 with an `errors` list and a null
// where the data would have been, so both are read: a status code alone would
// call a refusal a success with no comments.
func (c *Client) commentPage(project Project, iid int, after any, browserURL string) (payload, *Failure) {
	data, failure := c.request(http.MethodPost, c.graphqlURL(), map[string]any{
		"query": commentQuery,
		"variables": map[string]any{
			"path":  project.PathWithNamespace,
			"iid":   strconv.Itoa(iid),
			"after": after,
		},
	}, browserURL)
	if failure != nil {
		return payload{}, failure
	}

	body, isObject := data.(map[string]any)
	if !isObject {
		return payload{}, malformedResponse("Expected a GraphQL document, got a JSON list.", http.StatusOK, browserURL)
	}
	if problems := graphqlErrors(body); problems != "" {
		return payload{}, requestRejected(http.StatusOK, problems, browserURL)
	}

	notes, found := walk(payload{data: body}, "data", "project", "issue", "notes")
	if !found {
		// A null project or issue is GitLab saying it is not there — or, as
		// with REST, that it is not there *for you*. Not notFound: that one
		// says HTTP 404, and this answer came back 200.
		return payload{}, resourceMissing(
			fmt.Sprintf("issue #%d", iid), project.PathWithNamespace, browserURL)
	}

	return notes, nil
}

// graphqlURL is the GraphQL endpoint beside the REST one.
func (c *Client) graphqlURL() string {
	return strings.TrimSuffix(strings.TrimSuffix(c.apiBase, "/"), "/v4") + "/graphql"
}

// graphqlErrors joins the messages of a GraphQL error list, or "" when there
// is none.
func graphqlErrors(body map[string]any) string {
	list, _ := body["errors"].([]any)
	messages := []string{}
	for _, each := range list {
		if problem, ok := each.(map[string]any); ok {
			if message, ok := problem["message"].(string); ok {
				messages = append(messages, message)
			}
		}
	}

	return strings.Join(messages, "; ")
}

// walk follows a chain of object keys, reporting false at the first that is
// absent or not an object.
func walk(from payload, keys ...string) (payload, bool) {
	for _, key := range keys {
		next, ok := from.child(key)
		if !ok {
			return payload{}, false
		}
		from = next
	}

	return from, true
}

// rowsUnder reads a list of objects under key, skipping anything else.
func rowsUnder(data map[string]any, key string) []map[string]any {
	list, _ := data[key].([]any)
	rows := make([]map[string]any, 0, len(list))
	for _, each := range list {
		if row, ok := each.(map[string]any); ok {
			rows = append(rows, row)
		}
	}

	return rows
}

func commentFrom(note payload) drupal.IssueComment {
	comment := drupal.IssueComment{Body: drupal.MarkdownText(note.str("body", ""))}
	if author, ok := note.child("author"); ok {
		comment.Author = author.str("username", "")
	}
	if created, err := time.Parse(time.RFC3339, note.str("createdAt", "")); err == nil {
		comment.Created = created.UTC()
	}

	return comment
}
