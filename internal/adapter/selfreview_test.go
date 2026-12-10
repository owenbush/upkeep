package adapter

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/proc"
)

// aProjectWithAMergeRequest is a bare repository standing in for a drupal.org
// project: a target branch, and merge request 7's head published under
// refs/merge-requests/7/head as GitLab publishes it. It returns the
// repository, the base commit and the head commit.
func aProjectWithAMergeRequest(t *testing.T) (string, string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		// Environment-conditional: the fetch half is git itself.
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
	git(root, "init", "--quiet", "-b", "1.0.x", work)
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(work, "add", "README.md")
	git(work, "commit", "--quiet", "-m", "base")
	base := git(work, "rev-parse", "HEAD")
	git(work, "push", "--quiet", canonical, "1.0.x")

	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(work, "commit", "--quiet", "-am", "the change")
	head := git(work, "rev-parse", "HEAD")
	git(work, "push", "--quiet", canonical, "HEAD:refs/merge-requests/7/head")
	// What GitLab allows and a partial clone needs.
	git(canonical, "config", "uploadpack.allowAnySHA1InWant", "true")
	git(canonical, "config", "uploadpack.allowFilter", "true")

	return canonical, base, head
}

// launched records how self-review was started, and writes the review file
// as finishing a review would.
type launched struct {
	command []string
	dir     string
	write   bool
	code    int
	err     error
}

func (l *launched) run(command []string, dir string, _ io.Reader, _, _ io.Writer) (*int, error) {
	l.command, l.dir = command, dir
	if l.err != nil {
		return nil, l.err
	}
	if l.write {
		output := command[slicesIndex(command, "--output")+1]
		_ = os.WriteFile(output, []byte("<review/>"), 0o600)
	}

	return &l.code, nil
}

func slicesIndex(values []string, want string) int {
	for i, value := range values {
		if value == want {
			return i
		}
	}

	return -1
}

func aSelfReview(l *launched, found map[string]bool) *SelfReview {
	review := NewSelfReview(proc.New(nil, nil, nil), nil, io.Discard, io.Discard)
	review.run = l.run
	review.lookPath = func(name string) (string, error) {
		if found[name] {
			return "/bin/" + name, nil
		}

		return "", errors.New("not found")
	}

	return review
}

// The merge request is fetched by the ref GitLab publishes, and self-review
// is run in the review copy on exactly the base..head range, writing where
// it was told.
func TestSelfReviewFetchesAndOpensTheExactRange(t *testing.T) {
	t.Setenv(SelfReviewEnvVar, "")
	canonical, base, head := aProjectWithAMergeRequest(t)
	root := t.TempDir()
	l := &launched{write: true}
	request := ReviewRequest{
		FetchURL: "file://" + canonical, Repository: filepath.Join(root, "cache", "pathauto"),
		IID: 7, BaseSHA: base, HeadSHA: head, Output: filepath.Join(root, "reviews", "pathauto", "mr-7.xml"),
	}

	if err := aSelfReview(l, map[string]bool{"self-review": true, "self-review-serve": true}).Open(request); err != nil {
		t.Fatal(err)
	}

	want := []string{"/bin/self-review", base + ".." + head, "--output", request.Output}
	if strings.Join(l.command, " ") != strings.Join(want, " ") || l.dir != request.Repository {
		t.Errorf("ran %v in %s", l.command, l.dir)
	}
	if got := refIn(t, request.Repository, "refs/upkeep/mr-7"); got != head {
		t.Errorf("the merge request's ref is %q, want %q", got, head)
	}

	// A second review of the same merge request resumes the file, and reuses
	// the copy rather than cloning again.
	l.write = false
	if err := aSelfReview(l, map[string]bool{"self-review-serve": true}).Open(request); err != nil {
		t.Fatal(err)
	}
	if l.command[0] != "/bin/self-review-serve" || slicesIndex(l.command, "--resume-from") < 0 {
		t.Errorf("second run %v", l.command)
	}
}

// The binary: the override first, then the desktop app, then the browser
// version, and a missing one names how to install it.
func TestSelfReviewFindsItsBinary(t *testing.T) {
	t.Setenv(SelfReviewEnvVar, "")
	if _, err := aSelfReview(&launched{}, nil).binary(); err == nil || !strings.Contains(err.Error(), "npm install -g @self-review/serve") {
		t.Errorf("missing: %v", err)
	}

	t.Setenv(SelfReviewEnvVar, "/opt/sr")
	if got, _ := aSelfReview(&launched{}, map[string]bool{"self-review": true}).binary(); got != "/opt/sr" {
		t.Errorf("override ignored: %q", got)
	}
}

// Each way it can fail is an error naming what failed, and self-review is
// never started on a range it could not fetch.
func TestSelfReviewFailures(t *testing.T) {
	t.Setenv(SelfReviewEnvVar, "")
	canonical, base, head := aProjectWithAMergeRequest(t)
	found := map[string]bool{"self-review": true}

	cases := map[string]struct {
		request func(root string) ReviewRequest
		launch  *launched
		says    string
	}{
		"a project that cannot be fetched": {
			request: func(root string) ReviewRequest {
				return ReviewRequest{FetchURL: "file://" + root + "/nowhere.git", Repository: root + "/copy", IID: 7,
					BaseSHA: base, HeadSHA: head, Output: root + "/r.xml"}
			},
			launch: &launched{}, says: "could not fetch file://",
		},
		"a merge request with no ref": {
			request: func(root string) ReviewRequest {
				return ReviewRequest{FetchURL: "file://" + canonical, Repository: root + "/copy", IID: 8,
					BaseSHA: base, HeadSHA: head, Output: root + "/r.xml"}
			},
			launch: &launched{}, says: "could not fetch MR !8",
		},
		"a head that is not there": {
			request: func(root string) ReviewRequest {
				return ReviewRequest{FetchURL: "file://" + canonical, Repository: root + "/copy", IID: 7,
					BaseSHA: base, HeadSHA: strings.Repeat("a", 40), Output: root + "/r.xml"}
			},
			launch: &launched{}, says: "could not be fetched; it may have been pushed over",
		},
		"self-review not starting": {
			request: func(root string) ReviewRequest {
				return ReviewRequest{FetchURL: "file://" + canonical, Repository: root + "/copy", IID: 7,
					BaseSHA: base, HeadSHA: head, Output: root + "/r.xml"}
			},
			launch: &launched{err: errors.New("exec format error")}, says: "self-review did not start",
		},
		"self-review failing": {
			request: func(root string) ReviewRequest {
				return ReviewRequest{FetchURL: "file://" + canonical, Repository: root + "/copy", IID: 7,
					BaseSHA: base, HeadSHA: head, Output: root + "/r.xml"}
			},
			launch: &launched{code: 3}, says: "self-review exited with status 3",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := aSelfReview(tc.launch, found).Open(tc.request(t.TempDir()))
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Errorf("error %v, want %q", err, tc.says)
			}
			if tc.says != "self-review did not start" && tc.says != "self-review exited with status 3" && tc.launch.command != nil {
				t.Errorf("self-review was started: %v", tc.launch.command)
			}
		})
	}

	if err := aSelfReview(&launched{}, nil).Open(ReviewRequest{}); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("no binary: %v", err)
	}
}
