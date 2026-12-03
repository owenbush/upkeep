package command

import (
	"github.com/spf13/cobra"

	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/workflow"
)

// releasingGitlab serves a project, its branches and tags, the history
// between them, and what merged.
//
// A commit read is either a reachability question (<head>..<tag>), answered
// empty unless the tag is in unreachable, or a range (<tag>..<head>, where the
// head is a branch or a commit), answered with commits.
type releasingGitlab struct {
	server *httptest.Server

	mu       sync.Mutex
	requests []string

	project      string
	branches     []string
	tags         string
	unreachable  map[string]bool
	commits      string
	merged       string
	tagStatus    int
	mergeStatus  int
	branchStatus int
	commitStatus int

	// refs resolves a ref to a commit, for /repository/commits/<ref>; absent
	// is a 404.
	refs map[string]string
	// pipelines answers /pipelines, and jobs a pipeline's jobs.
	pipelines  string
	jobs       string
	jobsStatus int
	refStatus  int
	pipeStatus int
}

func aReleasingGitlab(t *testing.T) *releasingGitlab {
	t.Helper()

	scene := &releasingGitlab{
		project: `{"id":1,"path":"pathauto","path_with_namespace":"project/pathauto",` +
			`"web_url":"https://git.drupalcode.org/project/pathauto",` +
			`"ssh_url_to_repo":"git@git.drupal.org:project/pathauto.git"}`,
		refs:      map[string]string{},
		pipelines: `[]`, jobs: `[]`,
		jobsStatus: http.StatusOK, refStatus: http.StatusOK, pipeStatus: http.StatusOK,
		branches: []string{"8.x-1.x", "2.0.x", "3184-a-fix"},
		tags: `[{"name":"2.0.1","commit":{"created_at":"2026-05-01T10:00:00Z"}},
		        {"name":"2.0.0","commit":{"created_at":"2026-01-01T10:00:00Z"}}]`,
		unreachable: map[string]bool{},
		commits:     `[{"id":"sha41"},{"id":"sha42"},{"id":"sha43"}]`,
		merged:      `[]`,
		tagStatus:   http.StatusOK, mergeStatus: http.StatusOK,
		branchStatus: http.StatusOK, commitStatus: http.StatusOK,
	}
	fail := func(w http.ResponseWriter, status int) bool {
		if status == http.StatusOK {
			return false
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"500"}`))

		return true
	}

	scene.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scene.mu.Lock()
		scene.requests = append(scene.requests, r.Method+" "+r.URL.String())
		scene.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		path := r.URL.EscapedPath()

		switch {
		case strings.Contains(path, "/repository/commits/"):
			if fail(w, scene.refStatus) {
				return
			}
			ref, _ := url.PathUnescape(path[strings.Index(path, "/repository/commits/")+len("/repository/commits/"):])
			sha, known := scene.refs[ref]
			if !known {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"404 Commit Not Found"}`))

				return
			}
			_, _ = w.Write([]byte(`{"id":"` + sha + `"}`))

		case strings.HasSuffix(path, "/jobs"):
			if fail(w, scene.jobsStatus) {
				return
			}
			_, _ = w.Write([]byte(scene.jobs))

		case strings.HasSuffix(path, "/pipelines"):
			if fail(w, scene.pipeStatus) {
				return
			}
			_, _ = w.Write([]byte(scene.pipelines))

		case strings.HasSuffix(path, "/repository/branches"):
			if fail(w, scene.branchStatus) {
				return
			}
			rows := []string{}
			for _, name := range scene.branches {
				rows = append(rows, `{"name":"`+name+`"}`)
			}
			_, _ = w.Write([]byte("[" + strings.Join(rows, ",") + "]"))

		case strings.HasSuffix(path, "/repository/commits"):
			if fail(w, scene.commitStatus) {
				return
			}
			_, to, _ := strings.Cut(r.URL.Query().Get("ref_name"), "..")
			// A range ends at a branch or a commit; a reachability question
			// ends at a tag.
			isHead := slices.Contains(scene.branches, to)
			for _, sha := range scene.refs {
				isHead = isHead || sha == to
			}
			if !isHead {
				if scene.unreachable[to] {
					_, _ = w.Write([]byte(`[{"id":"elsewhere"}]`))
				} else {
					_, _ = w.Write([]byte(`[]`))
				}

				return
			}
			_, _ = w.Write([]byte(scene.commits))

		case strings.HasSuffix(path, "/repository/tags"):
			if scene.tagStatus != http.StatusOK {
				w.WriteHeader(scene.tagStatus)
				_, _ = w.Write([]byte(`{"message":"500"}`))

				return
			}
			_, _ = w.Write([]byte(scene.tags))

		case strings.HasSuffix(path, "/merge_requests"):
			if scene.mergeStatus != http.StatusOK {
				w.WriteHeader(scene.mergeStatus)
				_, _ = w.Write([]byte(`{"message":"500"}`))

				return
			}
			_, _ = w.Write([]byte(scene.merged))

		case strings.Contains(path, "/projects/"):
			if scene.project == "" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"404 Project Not Found"}`))

				return
			}
			_, _ = w.Write([]byte(scene.project))

		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Not Found"}`))
		}
	}))
	t.Cleanup(scene.server.Close)

	return scene
}

func (s *releasingGitlab) client() *gitlab.Client {
	return gitlab.NewClient(nil, "", s.server.URL+"/api/v4", s.server.URL)
}

// asked reports whether a request matching a fragment was made.
func (s *releasingGitlab) asked(fragment string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, seen := range s.requests {
		if strings.Contains(seen, fragment) {
			return true
		}
	}

	return false
}

// someMergedWork is a release's worth of merge requests: one from the update
// bot, two from people.
const someMergedWork = `[
	{"iid":41,"squash_commit_sha":"sha41","title":"Automated Project Update Bot fixes","state":"merged",
	 "source_branch":"project-update-bot-only","merged_at":"2026-05-10T10:00:00Z",
	 "author":{"username":"Project-Update-Bot","id":66574},
	 "web_url":"https://git.drupalcode.org/project/pathauto/-/merge_requests/41"},
	{"iid":42,"squash_commit_sha":"sha42","title":"Issue #3400001: Fix the alias cache","state":"merged",
	 "source_branch":"3400001-fix","merged_at":"2026-05-11T10:00:00Z",
	 "author":{"username":"amaintainer","id":11},
	 "web_url":"https://git.drupalcode.org/project/pathauto/-/merge_requests/42"},
	{"iid":43,"squash_commit_sha":"sha43","title":"Issue #3400002: Add a settings form","state":"merged",
	 "source_branch":"3400002-form","merged_at":"2026-05-12T10:00:00Z",
	 "author":{"username":"acontributor","id":12},
	 "web_url":"https://git.drupalcode.org/project/pathauto/-/merge_requests/43"}
]`

// runNotesCommand invokes the tree against a scripted GitLab.
func runNotesCommand(
	t *testing.T, scene *releasingGitlab, args ...string,
) (int, string, string) {
	t.Helper()

	return runIssueLoop(t, aWorkingEngine(), noIssues{},
		scriptedClients{client: scene.client()}, cli.NoBrowser{}, args...)
}

// The draft is Markdown on stdout, ready to paste, with the bot's
// compatibility work grouped away from what people wrote.
func TestNotesDraftsWhatMergedSinceTheLastTag(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	for _, expected := range []string{"pathauto", "2.0.x since 2.0.1", "!42", "!43", "Fix the alias cache"} {
		if !strings.Contains(stdout, expected) {
			t.Errorf("the draft is missing %q:\n%s", expected, stdout)
		}
	}
	// History decides: the commits from the newest tag to the newest release
	// branch, and the merge requests merged into that branch, bounded a day
	// before the tag's commit.
	for _, fragment := range []string{"ref_name=2.0.1..2.0.x", "target_branch=2.0.x", "updated_after=2026-04-30T10"} {
		if !scene.asked(fragment) {
			t.Errorf("it did not ask %q: %v", fragment, scene.requests)
		}
	}
	// Nothing but the Markdown on stdout: this is piped into a file.
	if strings.Contains(stdout, "Resolving") || strings.Contains(stdout, "Error") {
		t.Errorf("stdout carried diagnostics:\n%s", stdout)
	}
}

// A module with no tags is a first release: the draft covers the whole merged
// history and says so, rather than being empty.
func TestNotesDraftsTheWholeHistoryForAnUntaggedModule(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.tags = `[]`
	scene.merged = someMergedWork

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "!42") {
		t.Errorf("the history was lost with the tag:\n%s", stdout)
	}
	// And the heading says so, rather than naming a boundary tag that does
	// not exist.
	if !strings.Contains(stdout, "no previous tag") {
		t.Errorf("the draft does not say there is no tag:\n%s", stdout)
	}
	// Everything ever merged into the branch: no bound, and no range.
	if !scene.asked("target_branch=2.0.x") || scene.asked("updated_after") {
		t.Errorf("it did not ask for the whole branch: %v", scene.requests)
	}
	if scene.asked("ref_name=") {
		t.Errorf("it read history with no tag to read it from: %v", scene.requests)
	}
}

// A tag GitLab reports with no creation date cannot be a boundary, so it is
// skipped rather than ordered last — taking it would draft a range nobody
// asked for.
func TestNotesSkipsAnUndatedTag(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.tags = `[{"name":"2.1.0"},{"name":"2.0.1","commit":{"created_at":"2026-05-01T10:00:00Z"}}]`
	scene.merged = someMergedWork

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !scene.asked("ref_name=2.0.1..2.0.x") {
		t.Errorf("an undated tag was used as the boundary: %v", scene.requests)
	}
	if strings.Contains(stdout, "2.1.0") {
		t.Errorf("an undated tag was named as the boundary:\n%s", stdout)
	}
}

// The registry's project path wins, because that is where the module lives —
// a machine name is not a path.
func TestNotesResolvesTheModuleThroughTheRegistry(t *testing.T) {
	root := aDashboardCockpit(t)
	where, _ := cockpit.New(root)
	if err := os.WriteFile(where.RegistryPath(), []byte(
		"modules:\n  pathauto:\n    project: project/elsewhere\n    core_versions: [\"11\"]\n",
	), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	scene := aReleasingGitlab(t)

	code, _, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !scene.asked("project%2Felsewhere") {
		t.Errorf("the registry's path was ignored: %v", scene.requests)
	}
}

// With no usable cockpit the argument simply *is* the project path: this is
// the one place a missing registry is not an error, because running it from
// anywhere is a supported way to use it.
func TestNotesTakesAProjectPathWithNoCockpit(t *testing.T) {
	scene := aReleasingGitlab(t)

	for name, root := range map[string]string{
		"no cockpit at all": filepath.Join(t.TempDir(), "nowhere"),
		// A registry that loads and simply does not carry the name: an
		// unregistered module is an ordinary way to run this.
		"a registry without the module": aDashboardCockpit(t),
		"an unreadable registry": func() string {
			root := t.TempDir()
			if err := os.WriteFile(
				filepath.Join(root, cockpit.RegistryFilename), []byte("\tnot: [yaml"), 0o644,
			); err != nil {
				t.Fatalf("write: %v", err)
			}

			return root
		}(),
	} {
		scene.mu.Lock()
		scene.requests = nil
		scene.mu.Unlock()

		code, _, stderr := runNotesCommand(t, scene,
			"release:notes", "project/conditions_helper", "--cockpit="+root)

		if code != workflow.OK {
			t.Fatalf("%s: exit %d (%s)", name, code, stderr)
		}
		if !scene.asked("project%2Fconditions_helper") {
			t.Errorf("%s: it did not take the argument as a path: %v", name, scene.requests)
		}
	}
}

// The heading names the module as it was asked for, not the project path: the
// draft is about the thing being released, and "project/pathauto" is where it
// lives.
func TestNotesHeadsTheDraftWithTheModuleAsAsked(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)

	_, stdout, _ := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if !strings.Contains(stdout, "pathauto") {
		t.Errorf("the draft does not name the module:\n%s", stdout)
	}
	if strings.Contains(stdout, "project/pathauto") {
		t.Errorf("the draft is headed with a path:\n%s", stdout)
	}
}

// Each read says what it was doing when it failed.
func TestNotesNamesTheStepThatFailed(t *testing.T) {
	root := aDashboardCockpit(t)

	for name, run := range map[string]struct {
		breaks  func(*releasingGitlab)
		expects string
	}{
		"the project is not there": {
			breaks:  func(s *releasingGitlab) { s.project = "" },
			expects: "project lookup failed",
		},
		"the tags do not list": {
			breaks:  func(s *releasingGitlab) { s.tagStatus = http.StatusInternalServerError },
			expects: "tag list failed",
		},
		"the merged merge requests do not list": {
			breaks:  func(s *releasingGitlab) { s.mergeStatus = http.StatusInternalServerError },
			expects: "merged-MR list failed",
		},
		"the merged merge requests do not list for an untagged branch": {
			breaks: func(s *releasingGitlab) {
				s.tags = `[]`
				s.mergeStatus = http.StatusInternalServerError
			},
			expects: "merged-MR list failed",
		},
		"the branches do not list": {
			breaks:  func(s *releasingGitlab) { s.branchStatus = http.StatusInternalServerError },
			expects: "branch list failed",
		},
		"the history does not read": {
			breaks:  func(s *releasingGitlab) { s.commitStatus = http.StatusInternalServerError },
			expects: "tag history check failed",
		},
	} {
		scene := aReleasingGitlab(t)
		run.breaks(scene)

		code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

		if code != workflow.Infrastructure {
			t.Errorf("%s: exit %d", name, code)
		}
		if !strings.Contains(stderr, run.expects) {
			t.Errorf("%s: the refusal does not say %q: %q", name, run.expects, stderr)
		}
		// And nothing half-drafted reached stdout, which somebody is piping.
		if stdout != "" {
			t.Errorf("%s: a failed run still produced a draft: %q", name, stdout)
		}
	}
}

// Reading needs no credential — a public project's tags and merged merge
// requests are served anonymously — so this runs without one.
func TestNotesNeedsNoCredential(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	asked := []string{}

	tree := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: scene.client(), asked: &asked},
		Issues:  noIssues{}, Prompts: noPrompts, Volumes: noVolumes{}, Sizer: noSizer,
		Browser: cli.NoBrowser{},
	})
	if code, _, stderr := invokeWith(t, tree, "release:notes", "pathauto", "--cockpit="+root); code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}

	if len(asked) != 1 || asked[0] != "read-only" {
		t.Errorf("it took the %v path", asked)
	}
}

// It drafts and never publishes: tagging is release's job, not this one's,
// so every request it makes is a read.
func TestNotesOnlyEverReads(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork

	runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	scene.mu.Lock()
	defer scene.mu.Unlock()

	if len(scene.requests) == 0 {
		t.Fatal("it made no requests at all")
	}
	for _, seen := range scene.requests {
		if !strings.HasPrefix(seen, "GET ") {
			t.Errorf("it made a request that is not a read: %q", seen)
		}
	}
}

// A cockpit that cannot be resolved at all is the same fallback: the argument
// is the path. Refusing here would make `upkeep release:notes project/x` depend on
// where it was run from, which is the opposite of the point.
func TestNotesTakesAProjectPathWithAnUnresolvableCockpit(t *testing.T) {
	scene := aReleasingGitlab(t)

	code, _, stderr := runNotesCommand(t, scene,
		"release:notes", "project/conditions_helper", "--cockpit=")

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !scene.asked("project%2Fconditions_helper") {
		t.Errorf("it did not take the argument as a path: %v", scene.requests)
	}
}

// The reported case (#86): the merge request that made the tagged commit is in
// the tag, and is not new however recently it merged.
func TestNotesLeavesOutWhatTheTagAlreadyHas(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork
	// !41 landed before the tag; only !42 and !43 come after it.
	scene.commits = `[{"id":"sha43"},{"id":"sha42"}]`

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if strings.Contains(stdout, "!41") {
		t.Errorf("the tag's own merge request was listed as new:\n%s", stdout)
	}
	if !strings.Contains(stdout, "!42") || !strings.Contains(stdout, "!43") {
		t.Errorf("what came after the tag is missing:\n%s", stdout)
	}
}

// Nothing since the tag says so, and does not list merged work to filter.
func TestNotesWithNothingSinceTheTagAsksNoMore(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork
	scene.commits = `[]`

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "No merge requests have been merged into 2.0.x since tag 2.0.1.") {
		t.Errorf("got:\n%s", stdout)
	}
	if scene.asked("/merge_requests") {
		t.Errorf("it listed merged work for an empty range: %v", scene.requests)
	}
}

// A newer tag cut on another release line is not this branch's boundary.
func TestNotesSkipsATagFromAnotherReleaseLine(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.tags = `[{"name":"8.x-1.9","commit":{"created_at":"2026-06-01T10:00:00Z"}},
	               {"name":"2.0.1","commit":{"created_at":"2026-05-01T10:00:00Z"}}]`
	scene.unreachable["8.x-1.9"] = true

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "2.0.x since 2.0.1") {
		t.Errorf("the other line's tag was the boundary:\n%s", stdout)
	}
}

// A branch with no tag in its history is drafted whole, as an untagged
// project is.
func TestNotesDraftsABranchWithNoTagInItsHistoryWhole(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork
	scene.unreachable["2.0.1"] = true
	scene.unreachable["2.0.0"] = true

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "2.0.x, full merged history") || !strings.Contains(stdout, "!41") {
		t.Errorf("got:\n%s", stdout)
	}
}

// --branch picks the line, and a branch that does not exist is a refusal
// rather than a draft about nothing.
func TestNotesDraftsTheBranchItIsGiven(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)

	code, stdout, stderr := runNotesCommand(t, scene,
		"release:notes", "pathauto", "--branch=8.x-1.x", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "8.x-1.x since") || !scene.asked("ref_name=2.0.1..8.x-1.x") {
		t.Errorf("the named branch was not drafted:\n%s\n%v", stdout, scene.requests)
	}

	code, stdout, stderr = runNotesCommand(t, scene,
		"release:notes", "pathauto", "--branch=9.x", "--cockpit="+root)
	if code != workflow.Infrastructure || !strings.Contains(stderr, `no branch "9.x"`) || stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// A commit range that does not read is said, after the boundary was found.
func TestNotesNamesAFailedRangeRead(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.commits = `{"not":"a list"}`

	code, _, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--cockpit="+root)
	if code != workflow.Infrastructure || !strings.Contains(stderr, "commit list failed") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// --format=html is the release node's body on stdout, and what it covers on
// stderr: stdout is what gets pasted.
func TestNotesWritesHTMLForDrupalOrg(t *testing.T) {
	root := aDashboardCockpit(t)
	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--format=html", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.HasPrefix(stdout, "<h3>Compatibility updates</h3>\n<ul>") ||
		!strings.Contains(stdout, `<a href="https://git.drupalcode.org/project/pathauto/-/merge_requests/42">!42</a>`) {
		t.Errorf("stdout is not the HTML body:\n%s", stdout)
	}
	if strings.Contains(stdout, "##") || strings.Contains(stdout, "since") {
		t.Errorf("the heading reached stdout:\n%s", stdout)
	}
	if !strings.Contains(stderr, "pathauto — 2.0.x since 2.0.1") {
		t.Errorf("stderr does not say what the draft covers:\n%s", stderr)
	}
}

// Nothing merged is an empty stdout in HTML — nothing to paste — with the
// reason on stderr; and Markdown, the default, is unchanged.
func TestNotesHTMLOfNothingIsAnEmptyStdout(t *testing.T) {
	scene := aReleasingGitlab(t)

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--format=html",
		"--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || stdout != "" {
		t.Fatalf("exit %d, stdout %q", code, stdout)
	}
	if !strings.Contains(stderr, "No merge requests have been merged into 2.0.x since tag 2.0.1") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

// An unknown format is refused before anything is asked of GitLab.
func TestNotesRefusesAnUnknownFormat(t *testing.T) {
	scene := aReleasingGitlab(t)

	code, stdout, stderr := runNotesCommand(t, scene, "release:notes", "pathauto", "--format=rst",
		"--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || stdout != "" || !strings.Contains(stderr, "markdown or html") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if len(scene.requests) != 0 {
		t.Errorf("it asked GitLab first: %v", scene.requests)
	}
}

// --format completes to the formats there are.
func TestNotesCompletesFormats(t *testing.T) {
	cmd := NewNotes(scriptedClients{})
	complete, ok := cmd.GetFlagCompletionFunc("format")
	if !ok {
		t.Fatal("no completion for --format")
	}
	names, directive := complete(cmd, nil, "")
	if strings.Join(names, ",") != "markdown,html" || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("got %v, %v", names, directive)
	}
}
