package notes

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/owenbush/upkeep/internal/config"
	"github.com/owenbush/upkeep/internal/gitlab"
)

func at(day string) time.Time {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil {
		panic(err)
	}

	return parsed
}

func aGenerator() *Generator { return NewGenerator(config.BotPatternForCore("11")) }

// generate is a draft as Markdown, the form most tests read.
func generate(
	module, branch string, sinceTag gitlab.Tag, tagged bool, merged []gitlab.MergeRequest,
) string {
	return aGenerator().Generate(module, branch, sinceTag, tagged, merged).Markdown()
}

// byBot is a merge request the Project Update Bot opened.
func byBot(iid int, title string) gitlab.MergeRequest {
	pattern := config.BotPatternForCore("11")

	return gitlab.MergeRequest{
		IID: iid, Title: title, AuthorUsername: pattern.AuthorUsername, AuthorID: pattern.AuthorID,
		WebURL:       "https://git.drupalcode.org/project/pathauto/-/merge_requests/" + itoa(iid),
		SourceBranch: pattern.SourceBranch,
	}
}

func byPerson(iid int, title, who string) gitlab.MergeRequest {
	return gitlab.MergeRequest{
		IID: iid, Title: title, AuthorUsername: who,
		WebURL: "https://git.drupalcode.org/project/pathauto/-/merge_requests/" + itoa(iid),
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}

	return string(digits)
}

// Tags are asked about newest first, so the first one in the branch's history
// is the boundary.
func TestTagsAreOrderedNewestFirst(t *testing.T) {
	ordered := TagsNewestFirst([]gitlab.Tag{
		{Name: "1.0.0", CreatedAt: at("2025-01-04")},
		{Name: "2.0.0", CreatedAt: at("2026-03-11")},
		{Name: "1.5.0", CreatedAt: at("2025-09-30")},
	})

	names := []string{}
	for _, tag := range ordered {
		names = append(names, tag.Name)
	}
	if strings.Join(names, ",") != "2.0.0,1.5.0,1.0.0" {
		t.Errorf("got %v", names)
	}
}

// A tag with no resolvable date cannot be placed, so it is left out rather
// than ordered last.
func TestAnUndatedTagIsLeftOut(t *testing.T) {
	ordered := TagsNewestFirst([]gitlab.Tag{{Name: "8.x-1.0"}, {Name: "1.0.0", CreatedAt: at("2025-01-04")}})
	if len(ordered) != 1 || ordered[0].Name != "1.0.0" {
		t.Errorf("got %+v", ordered)
	}
	if len(TagsNewestFirst([]gitlab.Tag{{Name: "8.x-1.0"}})) != 0 || len(TagsNewestFirst(nil)) != 0 {
		t.Error("an undated tag was kept")
	}
}

// The newest release line, whatever order GitLab lists branches in, and the
// default branch only when nothing is shaped like a release line.
func TestTheReleaseBranchIsTheNewestReleaseLine(t *testing.T) {
	for name, scene := range map[string]struct {
		branches []string
		want     string
	}{
		// liquid_voting: main is still at 1.0.0.
		"semantic minors":           {[]string{"main", "1.0.x", "2.1.x", "2-stale-vote-form", "2.0.x"}, "2.1.x"},
		"a minor beats a major":     {[]string{"2.x", "2.1.x"}, "2.1.x"},
		"a later major":             {[]string{"2.1.x", "3.0.x", "2.10.x"}, "3.0.x"},
		"minors compare as numbers": {[]string{"2.9.x", "2.10.x"}, "2.10.x"},
		"semantic beats legacy":     {[]string{"8.x-1.x", "1.0.x"}, "1.0.x"},
		"legacy by core":            {[]string{"7.x-2.x", "8.x-1.x"}, "8.x-1.x"},
		"legacy by major":           {[]string{"8.x-1.x", "8.x-2.x"}, "8.x-2.x"},
		"nothing release-shaped":    {[]string{"main", "feature"}, "main"},
	} {
		if got := ReleaseBranch(scene.branches, "main"); got != scene.want {
			t.Errorf("%s: got %q, want %q", name, got, scene.want)
		}
	}
}

// What landed decides, whichever way it landed: a merge commit, a squash
// commit, or a fast-forward of the head.
func TestOnlyMergeRequestsThatLandedInTheRangeAreKept(t *testing.T) {
	merged := []gitlab.MergeRequest{
		// liquid_voting: !2 is in 2.1.1, !3 came after it.
		{IID: 2, SquashCommitSHA: "21890d92", HeadSHA: "cbda7e31"},
		{IID: 3, SquashCommitSHA: "5eddb0a8", HeadSHA: "a5a8ddae"},
		{IID: 4, MergeCommitSHA: "merge4", HeadSHA: "head4"},
		{IID: 5, HeadSHA: "head5"},
		{IID: 6},
	}

	kept := InHistory(merged, []string{"5eddb0a8", "merge4", "head5"})

	iids := []int{}
	for _, mergeRequest := range kept {
		iids = append(iids, mergeRequest.IID)
	}
	if len(iids) != 3 || iids[0] != 3 || iids[1] != 4 || iids[2] != 5 {
		t.Errorf("kept %v, want [3 4 5]", iids)
	}
	if len(InHistory(merged, nil)) != 0 {
		t.Error("an empty range kept something")
	}
}

// Bot merge requests are the homogeneous noise, so they go under one heading;
// everything else is listed individually.
func TestBotWorkIsCompressedAndEverythingElseIsListed(t *testing.T) {
	draft := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{
			byBot(101, "Automated Project Update Bot fixes"),
			byPerson(102, "Fix the token cache invalidation", "someone"),
			byBot(103, "Automated Project Update Bot fixes"),
		})

	if !strings.HasPrefix(draft, "## pathauto — 1.x since 1.5.0 (2026-03-11)") {
		t.Errorf("heading:\n%s", draft)
	}

	compatibility := strings.Index(draft, "### Compatibility updates")
	changes := strings.Index(draft, "### Changes")
	if compatibility < 0 || changes < 0 {
		t.Fatalf("missing headings:\n%s", draft)
	}
	// Noise first, so what a reader is looking for is at the bottom where the
	// eye lands after scrolling past it.
	if compatibility > changes {
		t.Errorf("the noise came after the changes:\n%s", draft)
	}

	// Each bot MR is still listed under its heading — compressed means
	// grouped, not summarised away.
	for _, iid := range []string{"!101", "!103"} {
		if !strings.Contains(draft[compatibility:changes], iid) {
			t.Errorf("%s is not under the compatibility heading:\n%s", iid, draft)
		}
	}
	if !strings.Contains(draft[changes:], "!102") {
		t.Errorf("the human's work is not under Changes:\n%s", draft)
	}
}

// An entry links to where it can be read and names who wrote it: a release
// note is pasted into a public node, and an unattributed line is somebody's
// work with their name taken off it.
func TestAnEntryLinksAndAttributes(t *testing.T) {
	draft := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{byPerson(102, "Fix the token cache invalidation", "someone")})

	want := "- Fix the token cache invalidation " +
		"([!102](https://git.drupalcode.org/project/pathauto/-/merge_requests/102) by someone)"
	if !strings.Contains(draft, want) {
		t.Errorf("got:\n%s\nwant a line:\n%s", draft, want)
	}
}

// A heading with only one kind of work does not print an empty section.
func TestAGroupWithNothingInItIsNotPrinted(t *testing.T) {
	onlyBot := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{byBot(101, "Automated Project Update Bot fixes")})
	if strings.Contains(onlyBot, "### Changes") {
		t.Errorf("an empty Changes heading was printed:\n%s", onlyBot)
	}

	onlyPeople := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{byPerson(102, "Fix it", "someone")})
	if strings.Contains(onlyPeople, "### Compatibility updates") {
		t.Errorf("an empty Compatibility heading was printed:\n%s", onlyPeople)
	}
}

// A project with no tag drafts its whole history, and says so — otherwise the
// draft reads as "everything since some release" and there was no release.
func TestAProjectWithNoTagDraftsItsWholeHistoryAndSaysSo(t *testing.T) {
	draft := generate("pathauto", "1.x", gitlab.Tag{}, false,
		[]gitlab.MergeRequest{byPerson(1, "The first thing", "someone")})

	if !strings.Contains(draft, "1.x, full merged history (no previous tag)") {
		t.Errorf("heading:\n%s", draft)
	}
	if !strings.Contains(draft, "every merge request merged into it") {
		t.Errorf("it did not say what the list covers:\n%s", draft)
	}
	if !strings.Contains(draft, "!1") {
		t.Errorf("the history is missing:\n%s", draft)
	}
}

// Nothing merged is a statement, not an empty draft: "nothing since 1.5.0" and
// "nothing ever" are different facts and a blank page is neither.
func TestNothingMergedSaysWhichKindOfNothing(t *testing.T) {
	sinceTag := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true, nil)
	if !strings.Contains(sinceTag, "merged into 1.x since tag 1.5.0") {
		t.Errorf("got:\n%s", sinceTag)
	}
	if strings.Contains(sinceTag, "###") {
		t.Errorf("an empty draft printed headings:\n%s", sinceTag)
	}

	untagged := generate("pathauto", "1.x", gitlab.Tag{}, false, nil)
	if !strings.Contains(untagged, "merged into 1.x.") {
		t.Errorf("got:\n%s", untagged)
	}
	if strings.Contains(untagged, "since tag") {
		t.Errorf("an untagged project was described as having a tag:\n%s", untagged)
	}
}

// A tag from somewhere other than TagsNewestFirst may carry no date, and a heading
// claiming one nobody has is worse than one saying so.
func TestAHeadingNeverInventsADate(t *testing.T) {
	draft := generate("pathauto", "1.x", gitlab.Tag{Name: "8.x-1.0"}, true, nil)

	if !strings.Contains(draft, "since 8.x-1.0 (date unknown)") {
		t.Errorf("got:\n%s", draft)
	}
}

// Classification is author-only here. The gate's is stricter — it also
// requires the bot's own source branch — because a wrong answer there merges
// something, and a wrong answer here files a line under the wrong heading.
func TestClassificationHereIsAuthorOnly(t *testing.T) {
	pattern := config.BotPatternForCore("11")
	// The bot's account, on a branch it does not normally use.
	onAnotherBranch := gitlab.MergeRequest{
		IID: 200, Title: "Automated Project Update Bot fixes",
		AuthorUsername: pattern.AuthorUsername, AuthorID: pattern.AuthorID,
		SourceBranch: "some-other-branch",
	}

	draft := generate("pathauto", "1.x",
		gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{onAnotherBranch})

	if !strings.Contains(draft, "### Compatibility updates") {
		t.Errorf("the bot's own work was not grouped as such:\n%s", draft)
	}
	if pattern.Matches(pattern.AuthorUsername, pattern.AuthorID, "some-other-branch") {
		t.Error("the gate's stricter match has stopped being stricter")
	}
}

// The HTML is drupal.org's release-node body, exactly: the report's own
// example, from liquid_voting 2.1.2.
func TestHTMLIsTheReleaseNodeBody(t *testing.T) {
	draft := aGenerator().Generate("liquid_voting", "2.1.x",
		gitlab.Tag{Name: "2.1.1", CreatedAt: at("2026-03-11")}, true,
		[]gitlab.MergeRequest{{
			IID: 3, Title: "Issue #2: Fix stale vote form after voting", AuthorUsername: "owenbush",
			WebURL: "https://git.drupalcode.org/project/liquid_voting/-/merge_requests/3",
		}})

	want := "<h3>Changes</h3>\n<ul>\n" +
		`  <li>Issue #2: Fix stale vote form after voting (<a href="https://git.drupalcode.org/project/liquid_voting/-/merge_requests/3">!3</a> by owenbush)</li>` +
		"\n</ul>"
	if got := draft.HTML(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// drupal.org shows the project, version and date itself; the range is for the
// person pasting, so it is in Context and not in the body.
func TestHTMLLeavesTheHeadingToContext(t *testing.T) {
	draft := aGenerator().Generate("pathauto", "1.x", gitlab.Tag{}, false,
		[]gitlab.MergeRequest{byBot(1, "Automated Project Update Bot fixes"), byPerson(2, "Fix it", "someone")})

	body := draft.HTML()
	for _, absent := range []string{"pathauto —", "no previous tag", "##"} {
		if strings.Contains(body, absent) {
			t.Errorf("the body carries %q:\n%s", absent, body)
		}
	}
	if !strings.Contains(body, "<h3>Compatibility updates</h3>") || !strings.Contains(body, "<h3>Changes</h3>") {
		t.Errorf("a section is missing:\n%s", body)
	}
	assertOnlyAllowedTags(t, body)
	context := draft.Context()
	if !strings.Contains(context, "1.x, full merged history") || !strings.Contains(context, "No previous tag exists") {
		t.Errorf("context:\n%s", context)
	}
}

// Nothing merged is no body at all — a release with an empty list pasted in
// is worse than one with nothing — and the kind of nothing goes to Context.
func TestHTMLOfNothingIsEmpty(t *testing.T) {
	draft := aGenerator().Generate("pathauto", "1.x", gitlab.Tag{Name: "1.5.0", CreatedAt: at("2026-03-11")}, true, nil)

	if draft.HTML() != "" {
		t.Errorf("got a body: %q", draft.HTML())
	}
	if !strings.Contains(draft.Context(), "since tag 1.5.0") {
		t.Errorf("context: %q", draft.Context())
	}
}

// Everything from GitLab is text. A title with markup in it reads as written
// rather than closing the list or opening a tag drupal.org strips, and an
// author name cannot either.
func TestHTMLEscapesWhatGitLabSays(t *testing.T) {
	hostile := gitlab.MergeRequest{
		IID: 7, Title: `Allow <script> & "quotes" in 'labels'</li></ul>`, AuthorUsername: "a<b>",
		WebURL: `https://git.drupalcode.org/x?a=1&b="2"`,
	}
	body := aGenerator().Generate("pathauto", "1.x", gitlab.Tag{}, false, []gitlab.MergeRequest{hostile}).HTML()

	for _, want := range []string{
		"Allow &lt;script&gt; &amp; &#34;quotes&#34; in &#39;labels&#39;&lt;/li&gt;&lt;/ul&gt;",
		"by a&lt;b&gt;)",
		`href="https://git.drupalcode.org/x?a=1&amp;b=&#34;2&#34;"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q:\n%s", want, body)
		}
	}
	assertOnlyAllowedTags(t, body)
}

// A link that is not a web address is left as the plain reference:
// drupal.org's filter drops other schemes anyway.
func TestHTMLLinksOnlyWebAddresses(t *testing.T) {
	for url, linked := range map[string]bool{
		"https://git.drupalcode.org/p/-/merge_requests/9": true,
		"http://example.test/9":                           true,
		"javascript:alert(1)":                             false,
		"":                                                false,
	} {
		mergeRequest := gitlab.MergeRequest{IID: 9, Title: "T", AuthorUsername: "u", WebURL: url}
		body := aGenerator().Generate("p", "1.x", gitlab.Tag{}, false, []gitlab.MergeRequest{mergeRequest}).HTML()
		if strings.Contains(body, "<a ") != linked {
			t.Errorf("%q: linked=%v:\n%s", url, !linked, body)
		}
		if !strings.Contains(body, "!9") {
			t.Errorf("%q: the reference is gone:\n%s", url, body)
		}
	}
}

// drupal.org strips tags its release text format does not allow; these are the
// ones the HTML uses, all on that list.
var allowedTags = regexp.MustCompile(`^</?(h3|ul|li|a)( href="[^"<>]*")?>$`)

func assertOnlyAllowedTags(t *testing.T, body string) {
	t.Helper()
	for _, tag := range regexp.MustCompile(`<[^>]*>`).FindAllString(body, -1) {
		if !allowedTags.MatchString(tag) {
			t.Errorf("tag %q is not on the allowed list:\n%s", tag, body)
		}
	}
}

func TestParseFormat(t *testing.T) {
	for _, format := range Formats {
		if parsed, err := ParseFormat(string(format)); err != nil || parsed != format {
			t.Errorf("%s: %v, %v", format, parsed, err)
		}
	}
	if _, err := ParseFormat("rst"); err == nil || !strings.Contains(err.Error(), "markdown or html") {
		t.Errorf("an unknown format: %v", err)
	}
}
