package report

import (
	"time"

	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/gitlab"
)

// IssuePayload is `issue`: one issue, what it asks for, and what has been said
// on it.
//
// Nid is at the top level, apart from Issue, because the merge request form
// can know the number and fail to read the issue — and a consumer should
// still be told which issue it was, rather than handed a null and left to
// re-derive it from the merge request.
type IssuePayload struct {
	Module string `json:"module"`
	Nid    int    `json:"nid"`
	URL    string `json:"url"`

	// Issue is null when the issue could not be read, with the reason in the
	// envelope's warnings.
	Issue *IssueDescription `json:"issue"`

	// Comments is oldest first. [] means nobody has replied; null means the
	// thread could not be read. The difference is the point: an agent told
	// "no comments" acts on it.
	Comments []CommentLine `json:"comments"`

	// MergeRequest is the one the issue was reached from, null when it was
	// named by number.
	MergeRequest *MergeRequestRef `json:"merge_request"`
}

// IssueDescription is an issue as every payload carries it, plus the fields
// only a single-issue view has room for.
type IssueDescription struct {
	IssueRef
	Category  string `json:"category,omitempty"`
	Component string `json:"component,omitempty"`

	// Description is text: drupal.org's HTML reduced to something readable,
	// or a GitLab issue's Markdown as written. "" when the issue has none.
	Description string `json:"description"`
}

// CommentLine is one reply.
type CommentLine struct {
	Author string `json:"author"`
	// Created is RFC 3339 in UTC, omitted when the queue did not say.
	Created string `json:"created,omitempty"`
	Body    string `json:"body"`
}

// IssueDetail builds the payload for `issue`.
//
// comments is passed through nil-ness intact: the caller decides whether the
// thread was read, and this must not turn "unread" into "empty".
func IssueDetail(
	module string, nid int, url string, issue *drupal.Issue,
	mergeRequest *gitlab.MergeRequest, comments []drupal.IssueComment,
) IssuePayload {
	payload := IssuePayload{Module: module, Nid: nid, URL: url}

	if issue != nil {
		payload.Issue = &IssueDescription{
			IssueRef:    *issueRef(*issue),
			Category:    issue.Category,
			Component:   issue.Component,
			Description: issue.Description,
		}
	}
	if mergeRequest != nil {
		payload.MergeRequest = mergeRequestRef(*mergeRequest)
	}
	if comments != nil {
		payload.Comments = make([]CommentLine, 0, len(comments))
		for _, comment := range comments {
			line := CommentLine{Author: comment.Author, Body: comment.Body}
			if !comment.Created.IsZero() {
				line.Created = comment.Created.UTC().Format(time.RFC3339)
			}
			payload.Comments = append(payload.Comments, line)
		}
	}

	return payload
}
