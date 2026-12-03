// Package notes drafts release notes from a module's merged history.
package notes

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/owenbush/upkeep/internal/config"
	"github.com/owenbush/upkeep/internal/gitlab"
)

// Generator turns a module's merged merge-request history into a paste-ready
// Markdown draft for a drupal.org release node.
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

// Generate renders the draft.
//
// branch is the release branch the draft is about. sinceTag is the boundary
// the merged set was gathered against; pass a zero Tag with tagged=false when
// the branch has none in its history, in which case merged is everything
// merged into it.
func (g *Generator) Generate(
	module, branch string, sinceTag gitlab.Tag, tagged bool, merged []gitlab.MergeRequest,
) string {
	lines := []string{heading(module, branch, sinceTag, tagged)}

	if !tagged {
		lines = append(lines, "",
			"No previous tag exists on this branch; the list below covers every merge request merged into it.")
	}

	if len(merged) == 0 {
		nothing := fmt.Sprintf("No merge requests have been merged into %s.", branch)
		if tagged {
			nothing = fmt.Sprintf("No merge requests have been merged into %s since tag %s.", branch, sinceTag.Name)
		}

		return strings.Join(append(lines, "", nothing), "\n")
	}

	var bot, other []gitlab.MergeRequest
	for _, mergeRequest := range merged {
		if g.bot.MatchesAuthor(mergeRequest.AuthorUsername, mergeRequest.AuthorID) {
			bot = append(bot, mergeRequest)
		} else {
			other = append(other, mergeRequest)
		}
	}

	for _, group := range []struct {
		title   string
		entries []gitlab.MergeRequest
	}{
		{"Compatibility updates", bot},
		{"Changes", other},
	} {
		if len(group.entries) == 0 {
			continue
		}
		lines = append(lines, "", "### "+group.title, "")
		for _, mergeRequest := range group.entries {
			lines = append(lines, entry(mergeRequest))
		}
	}

	return strings.Join(lines, "\n")
}

// heading names the module, the branch and the range the draft covers. The
// branch is always named, because two release lines give two different
// answers and a draft that does not say which is easy to paste on the other.
func heading(module, branch string, sinceTag gitlab.Tag, tagged bool) string {
	if !tagged {
		return fmt.Sprintf("## %s — %s, full merged history (no previous tag)", module, branch)
	}

	// The date is always present here — TagsNewestFirst only ever returns
	// dated tags — but a caller may hand over a tag from somewhere else, and a
	// heading claiming a date nobody has is worse than one saying so.
	date := "date unknown"
	if !sinceTag.CreatedAt.IsZero() {
		date = sinceTag.CreatedAt.Format("2006-01-02")
	}

	return fmt.Sprintf("## %s — %s since %s (%s)", module, branch, sinceTag.Name, date)
}

// entry is one merged merge request, linked to where it can be read.
func entry(mergeRequest gitlab.MergeRequest) string {
	return fmt.Sprintf(
		"- %s ([!%d](%s) by %s)",
		mergeRequest.Title, mergeRequest.IID, mergeRequest.WebURL, mergeRequest.AuthorUsername,
	)
}
