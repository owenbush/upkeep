package adapter

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/owenbush/upkeep/internal/proc"
)

// aCanonical is a bare repository with one commit on 2.0.x, standing in for
// drupal.org: fetched from and pushed to over file://, which exercises the
// same git a release runs.
func aCanonical(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		// Environment-conditional: the push half is git itself and cannot be
		// faked meaningfully.
		t.Skip("git is not installed")
	}

	root := t.TempDir()
	canonical := filepath.Join(root, "canonical.git")
	work := filepath.Join(root, "work")
	git := func(dir string, args ...string) string {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = dir
		command.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com",
			"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}

		return strings.TrimSpace(string(out))
	}

	git(root, "init", "--quiet", "--bare", canonical)
	git(root, "init", "--quiet", "-b", "2.0.x", work)
	git(work, "commit", "--quiet", "--allow-empty", "-m", "first")
	git(work, "push", "--quiet", canonical, "2.0.x")
	// The server half of fetching one commit by its SHA, which GitLab allows.
	git(canonical, "config", "uploadpack.allowAnySHA1InWant", "true")

	return canonical, git(work, "rev-parse", "HEAD")
}

func refIn(t *testing.T, repository, ref string) string {
	t.Helper()

	out, err := exec.Command("git", "-C", repository, "rev-parse", "--verify", "--quiet", ref).Output()
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

// The tag, and the new branch with it, point at exactly the commit named —
// and nothing is left behind in the scratch directory.
func TestAReleaseIsPushedWithoutAWorkingCopy(t *testing.T) {
	canonical, sha := aCanonical(t)
	scratch := t.TempDir()
	pusher := NewReleasePusher(proc.New(nil, nil, nil))
	pusher.scratch = scratch

	err := pusher.PushRelease(ReleasePush{
		FetchURL: "file://" + canonical, PushURL: canonical, SHA: sha, Tag: "2.1.0", NewBranch: "2.1.x",
	})
	if err != nil {
		t.Fatalf("push: %v", err)
	}

	if got := refIn(t, canonical, "refs/tags/2.1.0"); got != sha {
		t.Errorf("tag is at %q, want %s", got, sha)
	}
	if got := refIn(t, canonical, "refs/heads/2.1.x"); got != sha {
		t.Errorf("branch is at %q, want %s", got, sha)
	}
	if left, _ := os.ReadDir(scratch); len(left) != 0 {
		t.Errorf("the scratch repository was left behind: %v", left)
	}

	// An existing branch is not pushed again: only the tag moves.
	if err := pusher.PushRelease(ReleasePush{
		FetchURL: "file://" + canonical, PushURL: canonical, SHA: sha, Tag: "2.1.1",
	}); err != nil {
		t.Fatalf("second push: %v", err)
	}
	if refIn(t, canonical, "refs/tags/2.1.1") != sha {
		t.Error("the second tag did not land")
	}
}

// Atomic: when the tag is refused, the branch does not land without it.
func TestARefusedReleaseLeavesNothingBehind(t *testing.T) {
	canonical, sha := aCanonical(t)
	pusher := NewReleasePusher(proc.New(nil, nil, nil))
	pusher.scratch = t.TempDir()
	// GitLab's wording for a key it knows on an account it will not let write.
	hook := filepath.Join(canonical, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho 'You are not allowed to push code to this project.' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := pusher.PushRelease(ReleasePush{
		FetchURL: "file://" + canonical, PushURL: canonical, SHA: sha, Tag: "2.1.1", NewBranch: "2.1.x",
	})
	if err == nil {
		t.Fatal("a refused push reported success")
	}
	if !strings.Contains(err.Error(), "Pushing tag 2.1.1") || !strings.Contains(err.Error(), "write access") {
		t.Errorf("message: %v", err)
	}
	if refIn(t, canonical, "refs/heads/2.1.x") != "" || refIn(t, canonical, "refs/tags/2.1.1") != "" {
		t.Error("half a release landed")
	}
}

func TestAReleaseThatCannotFetchSaysSo(t *testing.T) {
	canonical, _ := aCanonical(t)
	pusher := NewReleasePusher(proc.New(nil, nil, nil))
	pusher.scratch = t.TempDir()

	err := pusher.PushRelease(ReleasePush{
		FetchURL: "file://" + canonical, PushURL: canonical,
		SHA: strings.Repeat("0", 40), Tag: "2.1.0",
	})
	if err == nil || !strings.Contains(err.Error(), "could not fetch") {
		t.Errorf("got %v", err)
	}
}

func TestAReleaseWithNowhereToWorkSaysSo(t *testing.T) {
	pusher := NewReleasePusher(proc.New(nil, nil, nil))
	pusher.scratch = filepath.Join(t.TempDir(), "missing")

	if err := pusher.PushRelease(ReleasePush{Tag: "1.0.0"}); err == nil || !strings.Contains(err.Error(), "scratch") {
		t.Errorf("got %v", err)
	}
}

// The two refusals get their two answers, and anything else gets git's words
// alone.
func TestARefusedReleaseIsExplained(t *testing.T) {
	push := ReleasePush{Tag: "2.1.3", PushURL: "git@git.drupal.org:project/x.git"}

	if got := ExplainReleaseRefusal(push, "Permission denied (publickey)."); !strings.Contains(got, "ssh -T git@git.drupal.org") {
		t.Errorf("authentication: %s", got)
	}
	if got := ExplainReleaseRefusal(push, "remote: GitLab: You are not allowed to push code"); !strings.Contains(got, "write access") {
		t.Errorf("authorization: %s", got)
	}
	if got := ExplainReleaseRefusal(push, "something else"); strings.Contains(got, "\n\n") {
		t.Errorf("guessed a diagnosis: %s", got)
	}
}

// failingRunner fails every command, as a machine without a working git
// would.
type failingRunner struct{}

func (failingRunner) Run([]string, string, time.Duration) (string, error) {
	return "", errors.New("command failed (exit 127): git")
}

func (failingRunner) TryRun([]string, string, time.Duration) (string, bool) { return "", false }

func (failingRunner) Capture([]string, string, time.Duration) proc.Captured { return proc.Captured{} }

func TestAReleaseWithNoWorkingGitSaysSo(t *testing.T) {
	pusher := NewReleasePusher(failingRunner{})
	pusher.scratch = t.TempDir()

	if err := pusher.PushRelease(ReleasePush{Tag: "1.0.0"}); err == nil || !strings.Contains(err.Error(), "exit 127") {
		t.Errorf("got %v", err)
	}
}
