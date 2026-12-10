package command

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/workflow"
)

const commentHead = "f1deef1f5f42da343121e4dba674b8e0ad009eec"

const commentDiff = "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n" +
	"@@ -664,3 +664,6 @@ pinned:\n context one\n context two\n context three\n+\n+## Added heading\n+Added text.\n"

// commentGitlab is sdc_showcase !5 as GitLab served it, taking new threads.
type commentGitlab struct {
	server *httptest.Server

	mu     sync.Mutex
	posted []map[string]any
	// failFrom makes every post from this one on (1-based) answer status.
	failFrom int
	status   int
	headSHA  string
	noRefs   bool
	noDiff   bool
}

func aCommentGitlab(t *testing.T) *commentGitlab {
	t.Helper()

	scene := &commentGitlab{headSHA: commentHead}
	scene.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.EscapedPath()
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(path, "/merge_requests/5/discussions"):
			raw, _ := io.ReadAll(r.Body)
			payload := map[string]any{}
			_ = json.Unmarshal(raw, &payload)
			scene.mu.Lock()
			defer scene.mu.Unlock()
			scene.posted = append(scene.posted, payload)
			if scene.failFrom > 0 && len(scene.posted) >= scene.failFrom {
				w.WriteHeader(scene.status)
				_, _ = w.Write([]byte(`{"message":"refused"}`))

				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"d` + string(rune('0'+len(scene.posted))) + `"}`))
		case strings.HasSuffix(path, "/merge_requests/5/raw_diffs") && !scene.noDiff:
			_, _ = w.Write([]byte(commentDiff))
		case strings.HasSuffix(path, "/merge_requests/5"):
			refs := `,"diff_refs":{"base_sha":"396ef72865bf","start_sha":"396ef72865bf","head_sha":"` + scene.headSHA + `"}`
			if scene.noRefs {
				refs = ""
			}
			_, _ = w.Write([]byte(`{"iid":5,"web_url":"https://git.drupalcode.org/project/sdc_showcase/-/merge_requests/5"` + refs + `}`))
		case strings.HasSuffix(path, "/projects/project%2Fsdc_showcase"):
			_, _ = w.Write([]byte(`{"id":213827,"path":"sdc_showcase","path_with_namespace":"project/sdc_showcase"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
		}
	}))
	t.Cleanup(scene.server.Close)

	return scene
}

// aReview writes a review.xml of the given comments, reviewed at head.
func aReview(t *testing.T, head, comments string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "review.xml")
	args := ""
	if head != "" {
		args = ` git-diff-args="396ef72865bf..` + head + `"`
	}
	document := `<review xmlns="urn:self-review:v3" timestamp="2026-12-10T00:00:00Z"` + args + `>` +
		`<file path="README.md" change-type="modified" viewed="true">` + comments + `</file></review>`
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

const twoComments = `<comment new-line-start="668" new-line-end="668"><body>Shorter, please.</body><category>nit</category>` +
	`<suggestion><original-code>Added text.</original-code><proposed-code>Text.</proposed-code></suggestion></comment>` +
	`<comment new-line-start="664" new-line-end="664"><body>Context remark.</body><category>question</category></comment>`

func runMrCommentCommand(
	t *testing.T, scene *commentGitlab, clients cli.GitlabClients, prompt scriptedPrompt, args ...string,
) (int, string, string) {
	t.Helper()

	at := 0
	prompt.at = &at
	if clients == nil {
		clients = scriptedClients{client: gitlab.NewClient(nil, "a-token", scene.server.URL+"/api/v4", scene.server.URL)}
	}
	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: clients,
		Issues:  scriptedIssues{},
		Prompts: func(*cobra.Command) cli.Prompt { return prompt },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	})

	return invokeWith(t, root, append([]string{"mr:comment", "sdc_showcase", "5", "--cockpit=" + aDashboardCockpit(t)}, args...)...)
}

// Shown, asked, posted on the lines they are about, and recorded.
func TestMrCommentPostsAReviewOnItsLines(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, commentHead[:12], twoComments)
	asked := []string{}

	code, stdout, stderr := runMrCommentCommand(t, scene, nil,
		scriptedPrompt{interactive: true, answers: []string{"yes"}, asked: &asked}, "--from", review)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if stdout != "https://git.drupalcode.org/project/sdc_showcase/-/merge_requests/5\n" {
		t.Errorf("stdout %q", stdout)
	}
	if len(asked) != 1 || asked[0] != "Post 2 comments on MR !5?" {
		t.Errorf("asked %v", asked)
	}
	for _, shown := range []string{"README.md:668", "**nit:** Shorter, please.", "README.md:664", "Posted 2 of 2."} {
		if !strings.Contains(stderr, shown) {
			t.Errorf("stderr is missing %q:\n%s", shown, stderr)
		}
	}
	if len(scene.posted) != 2 {
		t.Fatalf("posted %v", scene.posted)
	}

	added := scene.posted[0]["position"].(map[string]any)
	if added["new_line"] != float64(668) || added["old_line"] != nil || added["head_sha"] != commentHead ||
		added["start_sha"] != "396ef72865bf" || added["position_type"] != "text" {
		t.Errorf("added-line position %v", added)
	}
	if body := scene.posted[0]["body"].(string); !strings.HasSuffix(body, "```suggestion:-0+0\nText.\n```") {
		t.Errorf("suggestion body %q", body)
	}
	context := scene.posted[1]["position"].(map[string]any)
	if context["new_line"] != float64(664) || context["old_line"] != float64(664) {
		t.Errorf("context position %v", context)
	}

	ledger := readLedger(review + ".posted")
	if len(ledger) != 2 {
		t.Errorf("ledger %v", ledger)
	}

	// Running it again posts nothing new and asks nothing.
	again := []string{}
	code, _, stderr = runMrCommentCommand(t, scene, nil,
		scriptedPrompt{interactive: true, answers: []string{"yes"}, asked: &again}, "--from", review)
	if code != workflow.OK || len(scene.posted) != 2 || len(again) != 0 ||
		!strings.Contains(stderr, "Already posted from this review, so not again: 2.") ||
		!strings.Contains(stderr, "Nothing to post on MR !5.") {
		t.Errorf("rerun: exit %d, posted %d, asked %v:\n%s", code, len(scene.posted), again, stderr)
	}
}

// A range becomes a line_range, with GitLab's line codes at both ends.
func TestMrCommentPostsARange(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, commentHead, `<comment new-line-start="667" new-line-end="668"><body>Both.</body><category>nit</category></comment>`)

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")

	if code != workflow.OK || len(scene.posted) != 1 {
		t.Fatalf("exit %d, posted %v (%s)", code, scene.posted, stderr)
	}
	lineRange := scene.posted[0]["position"].(map[string]any)["line_range"].(map[string]any)
	start, end := lineRange["start"].(map[string]any), lineRange["end"].(map[string]any)
	if start["type"] != "new" || start["new_line"] != float64(667) || end["new_line"] != float64(668) ||
		!strings.HasSuffix(start["line_code"].(string), "_0_667") {
		t.Errorf("range %v", lineRange)
	}
}

// --dry-run shows each body in full and posts nothing, and needs no terminal
// and no token.
func TestMrCommentDryRunPostsNothing(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, commentHead, twoComments)

	code, stdout, stderr := runMrCommentCommand(t, scene, readOnlyClients{client: gitlabClientFor(scene.server)},
		scriptedPrompt{}, "--from", review, "--dry-run")

	if code != workflow.OK || stdout != "" || len(scene.posted) != 0 {
		t.Fatalf("exit %d, stdout %q, posted %v (%s)", code, stdout, scene.posted, stderr)
	}
	if !strings.Contains(stderr, "```suggestion:-0+0") || !strings.Contains(stderr, "Dry run: nothing was posted.") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

// The refusals, each before anything is posted.
func TestMrCommentRefusals(t *testing.T) {
	cases := map[string]struct {
		head    string
		setup   func(*commentGitlab)
		args    func(review string) []string
		clients func(*commentGitlab) cli.GitlabClients
		says    string
	}{
		"no cockpit to look in": {
			head: commentHead, args: func(string) []string { return []string{"--cockpit="} },
			says: "empty --cockpit",
		},
		"no review saved for it": {
			head: commentHead, args: func(string) []string { return nil },
			says: "upkeep mr:diff sdc_showcase 5 --review",
		},
		"a review that cannot be read": {
			head: commentHead, args: func(r string) []string { return []string{"--from", r + ".missing"} },
			says: "could not be read",
		},
		"a review of an older head": {
			head: "0123456789ab", args: func(r string) []string { return []string{"--from", r} },
			says: "the review is of 0123456",
		},
		"no diff refs": {
			head: commentHead, setup: func(s *commentGitlab) { s.noRefs = true },
			args: func(r string) []string { return []string{"--from", r} }, says: "which commits",
		},
		"a diff that cannot be read": {
			head: commentHead, setup: func(s *commentGitlab) { s.noDiff = true },
			args: func(r string) []string { return []string{"--from", r} }, says: "the diff of MR !5",
		},
		"no terminal and no --yes": {
			head: commentHead, args: func(r string) []string { return []string{"--from", r} },
			says: "no terminal here to confirm at",
		},
		"no token": {
			head: commentHead, args: func(r string) []string { return []string{"--from", r, "--yes"} },
			clients: func(s *commentGitlab) cli.GitlabClients { return readOnlyClients{client: gitlabClientFor(s.server)} },
			says:    "no GitLab token",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			scene := aCommentGitlab(t)
			if tc.setup != nil {
				tc.setup(scene)
			}
			var clients cli.GitlabClients
			if tc.clients != nil {
				clients = tc.clients(scene)
			}
			review := aReview(t, tc.head, twoComments)

			code, _, stderr := runMrCommentCommand(t, scene, clients, scriptedPrompt{}, tc.args(review)...)

			if code != workflow.Infrastructure || len(scene.posted) != 0 || !strings.Contains(stderr, tc.says) {
				t.Errorf("exit %d, posted %d, stderr:\n%s", code, len(scene.posted), stderr)
			}
		})
	}
}

// A garbled review file is refused naming the file.
func TestMrCommentRefusesSomethingThatIsNotAReview(t *testing.T) {
	scene := aCommentGitlab(t)
	path := filepath.Join(t.TempDir(), "review.xml")
	if err := os.WriteFile(path, []byte("{json: true}"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", path, "--yes")
	if code != workflow.Infrastructure || !strings.Contains(stderr, "not a self-review review file") {
		t.Errorf("exit %d:\n%s", code, stderr)
	}
}

// A review that does not say what it was of is posted, with a warning.
func TestMrCommentWarnsWhenTheReviewDoesNotSayWhatItWasOf(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, "", twoComments)

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")
	if code != workflow.OK || len(scene.posted) != 2 || !strings.Contains(stderr, "does not say which commit") {
		t.Errorf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
}

// Answering no posts nothing.
func TestMrCommentAnsweredNoPostsNothing(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, commentHead, twoComments)

	code, _, stderr := runMrCommentCommand(t, scene, nil,
		scriptedPrompt{interactive: true, answers: []string{"no"}}, "--from", review)
	if code != workflow.OK || len(scene.posted) != 0 || !strings.Contains(stderr, "Nothing was posted.") {
		t.Errorf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
}

// A failure part way records what landed, says what did not, and a rerun
// posts only that.
func TestMrCommentFailurePartWayCanBeRetried(t *testing.T) {
	scene := aCommentGitlab(t)
	scene.failFrom, scene.status = 2, http.StatusInternalServerError
	review := aReview(t, commentHead, twoComments)

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")
	if code != workflow.Infrastructure || !strings.Contains(stderr, "1 comment was not posted") ||
		!strings.Contains(stderr, "README.md:664") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	if ledger := readLedger(review + ".posted"); len(ledger) != 1 {
		t.Fatalf("ledger %v", ledger)
	}

	scene.failFrom = 0
	code, _, stderr = runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")
	if code != workflow.OK || len(scene.posted) != 3 || !strings.Contains(stderr, "1 comment to post") {
		t.Errorf("retry: exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
}

// A refused credential fails every comment the same way, so it stops at the
// first rather than reporting each.
func TestMrCommentStopsAtARefusedCredential(t *testing.T) {
	scene := aCommentGitlab(t)
	scene.failFrom, scene.status = 1, http.StatusUnauthorized
	review := aReview(t, commentHead, twoComments)

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")
	if code != workflow.Infrastructure || len(scene.posted) != 1 || strings.Contains(stderr, "Posted 1") {
		t.Errorf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
}

// The subject is refused before anything is read: a module name that cannot
// be one, a merge request number that is not one, a project or merge request
// GitLab does not have.
func TestMrCommentRefusesItsSubject(t *testing.T) {
	cases := map[string][]string{
		"not a module name":        {"Not-A-Module", "5"},
		"not a merge request":      {"sdc_showcase", "!0"},
		"a project GitLab lacks":   {"nowhere", "5"},
		"a merge request it lacks": {"sdc_showcase", "6"},
	}
	for name, subject := range cases {
		t.Run(name, func(t *testing.T) {
			scene := aCommentGitlab(t)
			review := aReview(t, commentHead, twoComments)
			root := NewRoot(Surface{
				Engines: &fakeFactory{engine: &fakeEngine{}},
				Clients: scriptedClients{client: gitlab.NewClient(nil, "a-token", scene.server.URL+"/api/v4", scene.server.URL)},
				Issues:  scriptedIssues{},
				Prompts: func(*cobra.Command) cli.Prompt { return scriptedPrompt{} },
				Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
			})

			code, _, _ := invokeWith(t, root, append(append([]string{"mr:comment"}, subject...),
				"--from", review, "--yes", "--cockpit="+aDashboardCockpit(t))...)
			if code != workflow.Infrastructure || len(scene.posted) != 0 {
				t.Errorf("exit %d, posted %d", code, len(scene.posted))
			}
		})
	}
}

// What cannot go as written is said before posting: a comment on a file the
// merge request does not touch goes as a general comment, and an attachment
// is left behind. A long comment is shortened in the summary only.
func TestMrCommentSaysWhatWillNotLandAsWritten(t *testing.T) {
	scene := aCommentGitlab(t)
	long := strings.Repeat("word ", 40)
	review := aReview(t, commentHead,
		`<comment new-line-start="668"><body>`+long+`</body><category>nit</category>`+
			`<attachment path="a.png" media-type="image/png"/></comment>`)
	extra := `<file path="elsewhere.php" change-type="modified" viewed="true">` +
		`<comment new-line-start="2"><body>Not in this MR.</body><category>bug</category></comment></file>`
	raw, _ := os.ReadFile(review)
	if err := os.WriteFile(review, []byte(strings.Replace(string(raw), "</review>", extra+"</review>", 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")

	if code != workflow.OK || len(scene.posted) != 2 {
		t.Fatalf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
	for _, said := range []string{
		"(not part of this merge request's diff, so posted as a general comment)",
		"Not posted, attachments (the comment is posted without them): 1.",
		"…",
	} {
		if !strings.Contains(stderr, said) {
			t.Errorf("stderr is missing %q:\n%s", said, stderr)
		}
	}
	if _, positioned := scene.posted[1]["position"]; positioned {
		t.Error("the comment on a file outside the diff carried a position")
	}
	if !strings.Contains(scene.posted[0]["body"].(string), long[:100]) {
		t.Error("the posted comment was shortened too")
	}
}

// A ledger that cannot be written is warned about, since a rerun would then
// post the same comments twice.
func TestMrCommentWarnsWhenItCannotRecordWhatPosted(t *testing.T) {
	scene := aCommentGitlab(t)
	review := aReview(t, commentHead, twoComments)
	if err := os.Mkdir(review+".posted", 0o700); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--from", review, "--yes")
	if code != workflow.OK || len(scene.posted) != 2 || !strings.Contains(stderr, "could not record it") {
		t.Errorf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
}

// Without --from it posts the review mr:diff --review saved for this merge
// request, found from the module and the number alone.
func TestMrCommentFindsTheSavedReview(t *testing.T) {
	scene := aCommentGitlab(t)
	root := aDashboardCockpit(t)
	saved := filepath.Join(root, "reviews", "sdc_showcase", "mr-5.xml")
	if err := os.MkdirAll(filepath.Dir(saved), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(aReview(t, commentHead, twoComments))
	if err := os.WriteFile(saved, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runMrCommentCommand(t, scene, nil, scriptedPrompt{}, "--yes", "--cockpit="+root)

	if code != workflow.OK || len(scene.posted) != 2 {
		t.Fatalf("exit %d, posted %d:\n%s", code, len(scene.posted), stderr)
	}
	if ledger := readLedger(saved + ".posted"); len(ledger) != 2 {
		t.Errorf("the record is not beside the saved review: %v", ledger)
	}
}
