package adapter

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/owenbush/upkeep/internal/proc"
)

// securityStandIn is a public project and a security checkout of it, both on
// this machine: the canonical bare repository with 2.0.x, and a clone whose
// fix branch changes one file. Real git, over file://, because the release is
// git itself and a fake runner could not say whether a merge applies.
type securityStandIn struct {
	t         *testing.T
	canonical string
	checkout  string
	pusher    *ReleasePusher
}

func aSecurityStandIn(t *testing.T) *securityStandIn {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		// Environment-conditional: the release is git itself.
		t.Skip("git is not installed")
	}
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "a")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "a@example.com")
	}

	root := t.TempDir()
	stand := &securityStandIn{
		t:         t,
		canonical: filepath.Join(root, "canonical.git"),
		checkout:  filepath.Join(root, "checkout"),
		pusher:    NewReleasePusher(proc.New(nil, nil, nil)),
	}
	stand.pusher.scratch = t.TempDir()

	work := filepath.Join(root, "work")
	stand.git(root, "init", "--quiet", "--bare", stand.canonical)
	stand.git(root, "init", "--quiet", "-b", "2.0.x", work)
	stand.write(work, "src/a.php", "one\ntwo\nthree\n")
	stand.write(work, "README.md", "readme\n")
	stand.git(work, "add", ".")
	stand.git(work, "commit", "--quiet", "-m", "first")
	stand.git(work, "push", "--quiet", stand.canonical, "2.0.x")

	stand.git(root, "clone", "--quiet", "--branch", "2.0.x", stand.canonical, stand.checkout)
	stand.git(stand.checkout, "checkout", "--quiet", "-b", "fix")
	stand.write(stand.checkout, "src/a.php", "one\nfixed\nthree\n")
	stand.git(stand.checkout, "commit", "--quiet", "-am", "the fix, described in detail")

	return stand
}

func (s *securityStandIn) git(dir string, args ...string) string {
	s.t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	out, err := command.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

func (s *securityStandIn) write(dir, name, content string) {
	s.t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// landOnCanonical commits a change to 2.0.x on the public project, as a
// maintainer merging something else meanwhile would.
func (s *securityStandIn) landOnCanonical(name, content string) {
	s.t.Helper()
	other := filepath.Join(s.t.TempDir(), "other")
	s.git(filepath.Dir(other), "clone", "--quiet", "--branch", "2.0.x", s.canonical, other)
	s.write(other, name, content)
	s.git(other, "add", ".")
	s.git(other, "commit", "--quiet", "-m", "meanwhile")
	s.git(other, "push", "--quiet", "origin", "2.0.x")
}

// pushFixToFork pushes the checkout's fix branch to a private fork of its
// own and tracks it there, as a fix put up for the Security Team's review is.
func (s *securityStandIn) pushFixToFork() {
	s.t.Helper()
	fork := filepath.Join(s.t.TempDir(), "fork.git")
	s.git(filepath.Dir(fork), "init", "--quiet", "--bare", fork)
	s.git(s.checkout, "remote", "add", "fork", fork)
	s.git(s.checkout, "push", "--quiet", "--set-upstream", "fork", "fix")
}

func (s *securityStandIn) request() SecurityReleaseRequest {
	return SecurityReleaseRequest{
		Checkout: filepath.Join(s.checkout, "src"),
		FetchURL: "file://" + s.canonical,
		Branch:   "2.0.x",
		Tip:      refIn(s.t, s.canonical, "refs/heads/2.0.x"),
		Message:  "Security fix",
	}
}

func (s *securityStandIn) scratchIsEmpty() {
	s.t.Helper()
	entries, err := os.ReadDir(s.pusher.scratch)
	if err != nil {
		s.t.Fatal(err)
	}
	if len(entries) != 0 {
		s.t.Errorf("the scratch directory was left with %d entries", len(entries))
	}
}

// The fix lands on the current tip as one commit with the generic message,
// and the branch and tag are pushed at it together. It is asked for from a
// subdirectory of the checkout, as somebody standing in src/ would.
func TestASecurityFixIsReleasedOntoTheTip(t *testing.T) {
	stand := aSecurityStandIn(t)
	stand.pushFixToFork()
	stand.landOnCanonical("other.txt", "unrelated\n")
	request := stand.request()
	announced := 0
	request.Building = func() { announced++ }

	prepared, err := stand.pusher.PrepareSecurityRelease(request)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	defer prepared.Remove()

	if announced != 1 {
		t.Errorf("the build was announced %d times", announced)
	}
	if prepared.Fix != refIn(t, stand.checkout, "HEAD") {
		t.Errorf("fix %s is not the checkout's HEAD", prepared.Fix)
	}
	if !slices.Equal(prepared.Files, []string{"src/a.php"}) {
		t.Errorf("files %v", prepared.Files)
	}
	if !strings.Contains(prepared.Stat, "src/a.php") || !strings.Contains(prepared.Stat, "1 file changed") {
		t.Errorf("stat %q", prepared.Stat)
	}
	if prepared.Unpushed || prepared.Upstream != "" {
		t.Errorf("a fix that is its branch's tip in the fork was warned about: %+v", prepared)
	}
	if parent := stand.git(prepared.Dir, "rev-parse", prepared.SHA+"^"); parent != request.Tip {
		t.Errorf("commit's parent %s, want the tip %s", parent, request.Tip)
	}
	if message := stand.git(prepared.Dir, "log", "-1", "--format=%B", prepared.SHA); message != "Security fix" {
		t.Errorf("message %q", message)
	}
	if merges := stand.git(prepared.Dir, "rev-list", "--count", "--merges", request.Tip+".."+prepared.SHA); merges != "0" {
		t.Errorf("the release carries a merge commit, exposing the fork's history")
	}

	err = stand.pusher.PushSecurityRelease(prepared, ReleasePush{PushURL: stand.canonical, Tag: "2.0.5"}, "2.0.x")
	if err != nil {
		t.Fatalf("push: %v", err)
	}
	if got := refIn(t, stand.canonical, "refs/heads/2.0.x"); got != prepared.SHA {
		t.Errorf("2.0.x is at %s, want %s", got, prepared.SHA)
	}
	if got := refIn(t, stand.canonical, "refs/tags/2.0.5"); got != prepared.SHA {
		t.Errorf("tag is at %s, want %s", got, prepared.SHA)
	}
	if refIn(t, stand.canonical, "refs/heads/fix") != "" {
		t.Error("the fork's branch reached the public project")
	}

	prepared.Remove()
	stand.scratchIsEmpty()
}

// Anything landing on the branch after the commit was built refuses the
// whole push: not the branch, and not the tag either.
func TestASecurityReleaseIsNotForcedOverNewWork(t *testing.T) {
	stand := aSecurityStandIn(t)
	prepared, err := stand.pusher.PrepareSecurityRelease(stand.request())
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	defer prepared.Remove()
	stand.landOnCanonical("other.txt", "unrelated\n")
	moved := refIn(t, stand.canonical, "refs/heads/2.0.x")

	err = stand.pusher.PushSecurityRelease(prepared, ReleasePush{PushURL: stand.canonical, Tag: "2.0.5"}, "2.0.x")
	if err == nil || !strings.Contains(err.Error(), "Pushing tag 2.0.5") {
		t.Fatalf("err = %v", err)
	}
	if refIn(t, stand.canonical, "refs/heads/2.0.x") != moved {
		t.Error("the branch was moved")
	}
	if refIn(t, stand.canonical, "refs/tags/2.0.5") != "" {
		t.Error("the tag was pushed without the branch")
	}
}

// A fix on no branch of the fork is reported, with or without an upstream,
// and so is a branch in the fork that has moved on from it: either way the
// release may not be what the team reviewed.
func TestAFixTheForkDoesNotHaveIsReported(t *testing.T) {
	cases := []struct {
		name     string
		arrange  func(*securityStandIn)
		unpushed bool
		upstream bool
	}{
		{"made locally, never pushed", func(*securityStandIn) {}, true, false},
		{"tracking a branch that lacks it", func(s *securityStandIn) {
			s.git(s.checkout, "branch", "--quiet", "--set-upstream-to=origin/2.0.x")
		}, true, false},
		{"ahead of what was pushed", func(s *securityStandIn) {
			s.pushFixToFork()
			s.write(s.checkout, "src/a.php", "one\nfixed again\nthree\n")
			s.git(s.checkout, "commit", "--quiet", "-am", "more")
		}, true, false},
		{"behind its branch in the fork", func(s *securityStandIn) {
			s.pushFixToFork()
			s.write(s.checkout, "src/a.php", "one\nfixed again\nthree\n")
			s.git(s.checkout, "commit", "--quiet", "-am", "more")
			s.git(s.checkout, "push", "--quiet")
			s.git(s.checkout, "reset", "--quiet", "--hard", "HEAD~")
		}, false, true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stand := aSecurityStandIn(t)
			c.arrange(stand)

			prepared, err := stand.pusher.PrepareSecurityRelease(stand.request())
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			defer prepared.Remove()

			if prepared.Unpushed != c.unpushed {
				t.Errorf("unpushed = %v, want %v", prepared.Unpushed, c.unpushed)
			}
			if (prepared.Upstream != "") != c.upstream {
				t.Errorf("upstream = %q, want set: %v", prepared.Upstream, c.upstream)
			}
			if c.upstream && prepared.Upstream != refIn(t, stand.checkout, "refs/remotes/fork/fix") {
				t.Errorf("upstream %s is not the fork's branch", prepared.Upstream)
			}
		})
	}
}

func TestASecurityReleaseRefuses(t *testing.T) {
	cases := map[string]struct {
		arrange func(*securityStandIn, *SecurityReleaseRequest)
		want    string
	}{
		"uncommitted changes": {
			func(s *securityStandIn, _ *SecurityReleaseRequest) {
				s.write(s.checkout, "src/a.php", "edited\n")
			},
			"uncommitted changes",
		},
		"not a repository": {
			func(_ *securityStandIn, r *SecurityReleaseRequest) { r.Checkout = r.Checkout + "-missing" },
			"could not find the checkout's repository",
		},
		"the branch moved": {
			func(s *securityStandIn, _ *SecurityReleaseRequest) { s.landOnCanonical("other.txt", "x\n") },
			"moved while the release was being prepared",
		},
		"no such branch": {
			func(_ *securityStandIn, r *SecurityReleaseRequest) { r.Branch = "9.9.x" },
			"could not clone 9.9.x",
		},
		"a conflict": {
			func(s *securityStandIn, r *SecurityReleaseRequest) {
				s.landOnCanonical("src/a.php", "one\nother\nthree\n")
				r.Tip = refIn(s.t, s.canonical, "refs/heads/2.0.x")
			},
			"does not apply cleanly to the tip of 2.0.x",
		},
		"nothing to release": {
			func(s *securityStandIn, r *SecurityReleaseRequest) {
				s.landOnCanonical("src/a.php", "one\nfixed\nthree\n")
				r.Tip = refIn(s.t, s.canonical, "refs/heads/2.0.x")
			},
			"changes nothing that 2.0.x does not already have",
		},
		"an empty message": {
			func(_ *securityStandIn, r *SecurityReleaseRequest) { r.Message = "" },
			"could not commit the fix",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			stand := aSecurityStandIn(t)
			request := stand.request()
			announced := false
			request.Building = func() { announced = true }
			tc.arrange(stand, &request)

			prepared, err := stand.pusher.PrepareSecurityRelease(request)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				prepared.Remove()
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			// A refusal over the checkout is not announced as a build.
			checkout := name == "uncommitted changes" || name == "not a repository"
			if announced == checkout {
				t.Errorf("announced=%t for a refusal over the checkout=%t", announced, checkout)
			}
			stand.scratchIsEmpty()
		})
	}
}

// A scratch directory that cannot be made is said, before any clone.
func TestASecurityReleaseNeedsAScratchDirectory(t *testing.T) {
	stand := aSecurityStandIn(t)
	stand.pusher.scratch = filepath.Join(t.TempDir(), "missing")

	_, err := stand.pusher.PrepareSecurityRelease(stand.request())
	if err == nil || !strings.Contains(err.Error(), "scratch clone") {
		t.Fatalf("err = %v", err)
	}
}

// Remove is safe on nothing, so a caller can defer it unconditionally.
func TestRemovingNoPreparedReleaseIsHarmless(t *testing.T) {
	var prepared *PreparedSecurityRelease
	prepared.Remove()
	(&PreparedSecurityRelease{}).Remove()
}

// failingOn is a real runner that fails one command: the skip+1th whose
// words contain key. For the git steps a real repository cannot be made to
// fail between two that succeed.
type failingOn struct {
	proc.Runner
	key  string
	skip int
	seen *int
}

func (r failingOn) Run(command []string, dir string, timeout time.Duration) (string, error) {
	if strings.Contains(strings.Join(command, " "), r.key) {
		*r.seen++
		if *r.seen == r.skip+1 {
			return "", errors.New("scripted failure of " + r.key)
		}
	}

	return r.Runner.Run(command, dir, timeout)
}

// Every git step's failure stops the release with nothing left behind, and
// none is mistaken for success.
func TestASecurityReleaseStopsOnAnyGitFailure(t *testing.T) {
	steps := []struct {
		key  string
		skip int
		want string
	}{
		{"status --porcelain", 0, "scripted failure"},
		{"rev-parse HEAD", 0, "scripted failure"},
		{"for-each-ref --contains", 0, "scripted failure"},
		{"rev-parse HEAD", 1, "scripted failure"},
		{"fetch --quiet", 0, "could not take the fix from the checkout"},
		{"diff --cached", 0, "scripted failure"},
		{"rev-parse HEAD", 2, "scripted failure"},
		{"diff --stat", 0, "scripted failure"},
	}

	for _, step := range steps {
		t.Run(fmt.Sprintf("%s#%d", step.key, step.skip), func(t *testing.T) {
			stand := aSecurityStandIn(t)
			seen := 0
			stand.pusher.runner = failingOn{Runner: proc.New(nil, nil, nil), key: step.key, skip: step.skip, seen: &seen}

			prepared, err := stand.pusher.PrepareSecurityRelease(stand.request())
			if err == nil || !strings.Contains(err.Error(), step.want) {
				prepared.Remove()
				t.Fatalf("err = %v, want %q", err, step.want)
			}
			stand.scratchIsEmpty()
		})
	}
}

// A path with a space is one file, not two.
func TestAFixTouchingAPathWithASpaceListsItWhole(t *testing.T) {
	stand := aSecurityStandIn(t)
	stand.write(stand.checkout, "docs/read me.md", "new\n")
	stand.git(stand.checkout, "add", ".")
	stand.git(stand.checkout, "commit", "--quiet", "-m", "more")

	prepared, err := stand.pusher.PrepareSecurityRelease(stand.request())
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	defer prepared.Remove()

	if !slices.Equal(prepared.Files, []string{"docs/read me.md", "src/a.php"}) {
		t.Errorf("files %q", prepared.Files)
	}
}
