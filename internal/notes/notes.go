// Package notes drafts release notes from a module's merged history.
package notes

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/owenbush/upkeep/internal/config"
	"github.com/owenbush/upkeep/internal/gitlab"
)

// Generator turns a module's merged merge-request history into a paste-ready
// draft for a drupal.org release node, as Markdown or HTML.
//
// Grouping and formatting only; fetching is the command's job. Bot
// compatibility merge requests — the homogeneous noise — are compressed under
// one heading and everything else is listed individually, because a release
// note that lists forty identical "Automated Project Update Bot fixes" lines
// buries the handful of changes a reader is looking for.
type Generator struct {
	bot config.BotPattern
}

// NewGenerator builds one over the shared bot pattern.
func NewGenerator(bot config.BotPattern) *Generator { return &Generator{bot: bot} }

// TagsNewestFirst is the dated tags, newest commit date first: the order in
// which to ask whether each is in the release branch's history.
//
// A tag with no resolvable date is dropped rather than ordered last: it cannot
// be placed, and ordering it anywhere would be a guess about which release
// came last.
func TagsNewestFirst(tags []gitlab.Tag) []gitlab.Tag {
	dated := make([]gitlab.Tag, 0, len(tags))
	for _, tag := range tags {
		if !tag.CreatedAt.IsZero() {
			dated = append(dated, tag)
		}
	}
	sort.SliceStable(dated, func(i, j int) bool { return dated[i].CreatedAt.After(dated[j].CreatedAt) })

	return dated
}

// releaseBranch matches drupal.org's release branch names: 2.1.x and 2.x, and
// the legacy 8.x-1.x.
var releaseBranch = regexp.MustCompile(`^(?:(\d+)\.x-)?(\d+)\.(?:(\d+)\.)?x$`)

// ReleaseBranch is the branch to draft from when none was named: the newest
// release line, or the project's default branch when it has none.
//
// Not the default branch outright, because on drupal.org that is often the
// line a project started on and never moved off — liquid_voting's is main,
// still at 1.0.0, while its releases are cut from 2.1.x. A project developing
// the next line ahead of the one it releases from wants --branch.
func ReleaseBranch(names []string, defaultBranch string) string {
	best, bestKey := "", [4]int{}
	for _, name := range names {
		key, ok := releaseKey(name)
		if !ok {
			continue
		}
		if best == "" || slices.Compare(key[:], bestKey[:]) > 0 {
			best, bestKey = name, key
		}
	}
	if best == "" {
		return defaultBranch
	}

	return best
}

// releaseKey orders release branches: any semantic branch above any legacy
// one, then by core, major and minor.
func releaseKey(name string) ([4]int, bool) {
	parts := releaseBranch.FindStringSubmatch(name)
	if parts == nil {
		return [4]int{}, false
	}
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			return -1
		}

		return n
	}
	semantic := 1
	if parts[1] != "" {
		semantic = 0
	}

	return [4]int{semantic, number(parts[1]), number(parts[2]), number(parts[3])}, true
}

// InHistory is the merge requests whose commit on the target branch is one of
// shas: the ones in a range of history, by what landed rather than by when.
//
// A merge request lands as a merge commit, a squash commit, or — fast-forward
// — its own head commit, so any of the three in the range counts.
func InHistory(merged []gitlab.MergeRequest, shas []string) []gitlab.MergeRequest {
	inRange := make(map[string]bool, len(shas))
	for _, sha := range shas {
		inRange[sha] = true
	}

	kept := []gitlab.MergeRequest{}
	for _, mergeRequest := range merged {
		for _, sha := range []string{mergeRequest.MergeCommitSHA, mergeRequest.SquashCommitSHA, mergeRequest.HeadSHA} {
			if sha != "" && inRange[sha] {
				kept = append(kept, mergeRequest)

				break
			}
		}
	}

	return kept
}

// Format is how a draft is written out.
type Format string

const (
	// Markdown is the default: for a file, a changelog or a GitLab release.
	Markdown Format = "markdown"
	// HTML is for drupal.org's release node, whose body is HTML.
	HTML Format = "html"
)

// Formats is every Format, for --format's help and completion.
var Formats = []Format{Markdown, HTML}

// ParseFormat is the Format named, or an error naming the ones there are.
func ParseFormat(name string) (Format, error) {
	for _, format := range Formats {
		if string(format) == name {
			return format, nil
		}
	}

	return "", fmt.Errorf("unknown format %q: use markdown or html", name)
}

// Section is one heading's worth of merge requests.
type Section struct {
	Title   string
	Entries []gitlab.MergeRequest
}

// Draft is a set of release notes before it is written out: what it covers,
// and the sections. Kept structured so that Markdown and HTML are two
// renderings of one decision about what is new, not two drafts.
type Draft struct {
	// Heading is what the draft covers: the module, the branch and the range.
	Heading string
	// Notice qualifies the list — there being no previous tag — or is "".
	Notice string
	// Empty says which kind of nothing was merged, when nothing was; else "".
	Empty string
	// Sections are the non-empty groups, noise first.
	Sections []Section
}

// Generate decides what the draft says.
//
// branch is the release branch the draft is about. sinceTag is the boundary
// the merged set was gathered against; pass a zero Tag with tagged=false when
// the branch has none in its history, in which case merged is everything
// merged into it.
func (g *Generator) Generate(
	module, branch string, sinceTag gitlab.Tag, tagged bool, merged []gitlab.MergeRequest,
) Draft {
	draft := Draft{Heading: heading(module, branch, sinceTag, tagged)}

	if !tagged {
		draft.Notice = "No previous tag exists on this branch; the list below covers every merge request merged into it."
	}

	if len(merged) == 0 {
		draft.Empty = fmt.Sprintf("No merge requests have been merged into %s.", branch)
		if tagged {
			draft.Empty = fmt.Sprintf("No merge requests have been merged into %s since tag %s.", branch, sinceTag.Name)
		}

		return draft
	}

	var bot, other []gitlab.MergeRequest
	for _, mergeRequest := range merged {
		if g.bot.MatchesAuthor(mergeRequest.AuthorUsername, mergeRequest.AuthorID) {
			bot = append(bot, mergeRequest)
		} else {
			other = append(other, mergeRequest)
		}
	}
	for _, section := range []Section{{"Compatibility updates", bot}, {"Changes", other}} {
		if len(section.Entries) > 0 {
			draft.Sections = append(draft.Sections, section)
		}
	}

	return draft
}

// Markdown is the whole draft — heading, notice and sections — as Markdown.
func (d Draft) Markdown() string {
	lines := []string{"## " + d.Heading}
	if d.Notice != "" {
		lines = append(lines, "", d.Notice)
	}
	if d.Empty != "" {
		return strings.Join(append(lines, "", d.Empty), "\n")
	}
	for _, section := range d.Sections {
		lines = append(lines, "", "### "+section.Title, "")
		for _, mergeRequest := range section.Entries {
			lines = append(lines, fmt.Sprintf(
				"- %s ([!%d](%s) by %s)",
				mergeRequest.Title, mergeRequest.IID, mergeRequest.WebURL, mergeRequest.AuthorUsername,
			))
		}
	}

	return strings.Join(lines, "\n")
}

// HTML is the sections alone, as the HTML a drupal.org release node's body
// takes, or "" when nothing was merged.
//
// No heading: drupal.org shows the project, version and date above the body,
// and the range is for whoever is pasting, not for the page (Context says
// it). Only h3, ul, li and a — all on drupal.org's allowed-tags list, which
// strips anything else — and everything from GitLab is escaped, so a title
// with a <, & or quote in it reads as text instead of breaking the markup or
// becoming some.
func (d Draft) HTML() string {
	lines := []string{}
	for _, section := range d.Sections {
		lines = append(lines, "<h3>"+html.EscapeString(section.Title)+"</h3>", "<ul>")
		for _, mergeRequest := range section.Entries {
			lines = append(lines, "  <li>"+htmlEntry(mergeRequest)+"</li>")
		}
		lines = append(lines, "</ul>")
	}

	return strings.Join(lines, "\n")
}

// Context is what the HTML leaves out — the heading, the notice and which
// kind of nothing — for saying alongside it rather than in it.
func (d Draft) Context() string {
	lines := []string{d.Heading}
	for _, line := range []string{d.Notice, d.Empty} {
		if line != "" {
			lines = append(lines, line)
		}
	}

	return strings.Join(lines, "\n")
}

// htmlEntry is one merge request as list-item content. The link is only a
// link when it is a web address: drupal.org's filter drops other schemes, and
// a dead !42 is better than an href nobody checked.
func htmlEntry(mergeRequest gitlab.MergeRequest) string {
	reference := fmt.Sprintf("!%d", mergeRequest.IID)
	if strings.HasPrefix(mergeRequest.WebURL, "https://") || strings.HasPrefix(mergeRequest.WebURL, "http://") {
		reference = fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(mergeRequest.WebURL), reference)
	}

	return fmt.Sprintf("%s (%s by %s)",
		html.EscapeString(mergeRequest.Title), reference, html.EscapeString(mergeRequest.AuthorUsername))
}

// heading names the module, the branch and the range the draft covers. The
// branch is always named, because two release lines give two different
// answers and a draft that does not say which is easy to paste on the other.
func heading(module, branch string, sinceTag gitlab.Tag, tagged bool) string {
	if !tagged {
		return fmt.Sprintf("%s — %s, full merged history (no previous tag)", module, branch)
	}

	// The date is always present here — TagsNewestFirst only ever returns
	// dated tags — but a caller may hand over a tag from somewhere else, and a
	// heading claiming a date nobody has is worse than one saying so.
	date := "date unknown"
	if !sinceTag.CreatedAt.IsZero() {
		date = sinceTag.CreatedAt.Format("2006-01-02")
	}

	return fmt.Sprintf("%s — %s since %s (%s)", module, branch, sinceTag.Name, date)
}
