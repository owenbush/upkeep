package review

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

// Document is a self-review review.xml: the review as a whole and every
// comment in it.
//
// Element names are matched without their namespace, so the schema's v1, v2
// and v3 all read: the fields used here are common to every version, and the
// v3 additions (severity, confidence) are simply absent from older files.
type Document struct {
	XMLName     xml.Name `xml:"review"`
	GitDiffArgs string   `xml:"git-diff-args,attr"`
	HeadSHA     string   `xml:"remote-head-sha,attr"`
	Files       []File   `xml:"file"`
}

// File is one file's comments.
type File struct {
	Path     string    `xml:"path,attr"`
	Comments []Comment `xml:"comment"`
}

// Comment is one comment as self-review wrote it.
type Comment struct {
	OldStart   int         `xml:"old-line-start,attr"`
	OldEnd     int         `xml:"old-line-end,attr"`
	NewStart   int         `xml:"new-line-start,attr"`
	NewEnd     int         `xml:"new-line-end,attr"`
	Severity   string      `xml:"severity,attr"`
	RemoteID   string      `xml:"remote-id,attr"`
	Body       string      `xml:"body"`
	Category   string      `xml:"category"`
	Suggestion *Suggestion `xml:"suggestion"`
	Replies    []Reply     `xml:"reply"`
	Attachment []struct{}  `xml:"attachment"`
}

// Suggestion is a proposed replacement for the commented lines.
type Suggestion struct {
	Original string `xml:"original-code"`
	Proposed string `xml:"proposed-code"`
}

// Reply is a reply in a thread.
type Reply struct {
	RemoteID string `xml:"remote-id,attr"`
	Body     string `xml:"body"`
}

// Parse reads a review.xml.
func Parse(data []byte) (*Document, error) {
	var document Document
	if err := xml.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("not a self-review review file: %w", err)
	}

	return &document, nil
}

var shaRange = regexp.MustCompile(`(?:^|\s)[0-9a-fA-F]{7,40}\.{2,3}([0-9a-fA-F]{7,40})(?:\s|$)`)

// ReviewedHead is the commit the review was of, when the file says: the
// remote head it recorded, or the right-hand side of a `<sha>..<sha>` it was
// run with. "" when it does not say, which is the case for a review of a
// working tree or a branch name.
func (d *Document) ReviewedHead() string {
	if d.HeadSHA != "" {
		return strings.ToLower(d.HeadSHA)
	}
	if m := shaRange.FindStringSubmatch(d.GitDiffArgs); m != nil {
		return strings.ToLower(m[1])
	}

	return ""
}
