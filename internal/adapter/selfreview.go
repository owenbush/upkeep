package adapter

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/owenbush/upkeep/internal/proc"
)

// SelfReviewEnvVar names the self-review binary to run, overriding the
// search of PATH: for a build somewhere unusual, or `npx`'s.
const SelfReviewEnvVar = "UPKEEP_SELF_REVIEW"

// selfReviewBinaries are looked for in this order: the desktop app, then
// the browser version, which needs no display.
var selfReviewBinaries = []string{"self-review", "self-review-serve"}

// selfReviewInstall is what a missing binary is told.
const selfReviewInstall = "Install it (https://github.com/e0ipso/self-review): " +
	"`brew install --cask e0ipso/self-review/self-review` on macOS, or " +
	"`npm install -g @self-review/serve` anywhere Node runs; or point " + SelfReviewEnvVar + " at it"

// reviewFetchTimeout bounds each git step. The first fetch of a project is
// its history without file contents; later ones are a branch.
const reviewFetchTimeout = 5 * time.Minute

// ReviewRequest is a merge request to open for review.
type ReviewRequest struct {
	// FetchURL is the project's anonymous HTTPS clone URL.
	FetchURL string
	// Repository is where the project's review copy lives, kept between
	// reviews so the history is fetched once.
	Repository string
	IID        int
	// BaseSHA and HeadSHA are the merge request's diff_refs: the review is of
	// exactly this range, and says so, so mr:comment can tell whether it is
	// still the merge request's current version.
	BaseSHA, HeadSHA string
	// Output is the review file; one already there is resumed, not replaced.
	Output string
}

// SelfReview opens a merge request in self-review.
//
// Nothing here needs an environment: the review is of the diff, so the
// project is fetched without file contents (git fetches a file only when the
// diff reads it) into a copy kept under the cockpit, and the merge request
// arrives through the ref GitLab publishes for it — which serves a fork's
// branch from the project itself, so no fork is ever named.
type SelfReview struct {
	runner         proc.Runner
	stdin          io.Reader
	stdout, stderr io.Writer
	// lookPath and run are the seams a test replaces.
	lookPath func(string) (string, error)
	run      func(command []string, dir string, stdin io.Reader, stdout, stderr io.Writer) (*int, error)
}

// NewSelfReview builds one that talks to the terminal through the given
// streams.
func NewSelfReview(runner proc.Runner, stdin io.Reader, stdout, stderr io.Writer) *SelfReview {
	return &SelfReview{
		runner: runner, stdin: stdin, stdout: stdout, stderr: stderr,
		lookPath: exec.LookPath, run: proc.Passthrough,
	}
}

// Open fetches the merge request and runs self-review on it, returning when
// the review is finished or abandoned.
func (s *SelfReview) Open(request ReviewRequest) error {
	binary, err := s.binary()
	if err != nil {
		return err
	}
	if err := s.fetch(request); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(request.Output), 0o700); err != nil {
		return fmt.Errorf("could not make a place for the review file: %w", err)
	}

	command := []string{binary, request.BaseSHA + ".." + request.HeadSHA, "--output", request.Output}
	if _, err := os.Stat(request.Output); err == nil {
		command = append(command, "--resume-from", request.Output)
	}

	code, err := s.run(command, request.Repository, s.stdin, s.stdout, s.stderr)
	if err != nil {
		return fmt.Errorf("self-review did not start: %w", err)
	}
	if code != nil && *code != 0 {
		return fmt.Errorf("self-review exited with status %d", *code)
	}

	return nil
}

func (s *SelfReview) binary() (string, error) {
	if named := strings.TrimSpace(os.Getenv(SelfReviewEnvVar)); named != "" {
		return named, nil
	}
	for _, name := range selfReviewBinaries {
		if found, err := s.lookPath(name); err == nil {
			return found, nil
		}
	}

	return "", errors.New("self-review is not installed. " + selfReviewInstall)
}

// fetch brings the review copy up to date with the merge request.
func (s *SelfReview) fetch(request ReviewRequest) error {
	if _, err := os.Stat(filepath.Join(request.Repository, ".git")); err != nil {
		if err := os.MkdirAll(filepath.Dir(request.Repository), 0o700); err != nil {
			return fmt.Errorf("could not make a place for the review copy: %w", err)
		}
		// History and trees, no file contents and no checkout: self-review
		// reads the diff, and git fetches just the files it touches.
		if _, err := s.runner.Run([]string{
			"git", "clone", "--quiet", "--filter=blob:none", "--no-checkout", request.FetchURL, request.Repository,
		}, "", reviewFetchTimeout); err != nil {
			return fmt.Errorf("could not fetch %s: %w", request.FetchURL, err)
		}
	}

	ref := fmt.Sprintf("+refs/merge-requests/%d/head:refs/upkeep/mr-%d", request.IID, request.IID)
	if _, err := s.runner.Run([]string{
		"git", "-C", request.Repository, "fetch", "--quiet", "origin", ref, request.BaseSHA,
	}, "", reviewFetchTimeout); err != nil {
		return fmt.Errorf("could not fetch MR !%d: %w", request.IID, err)
	}

	// The review is of the head GitLab reported, named by SHA, so the file
	// records exactly which version it was of whatever the ref has moved to
	// since — and mr:comment compares that with the merge request when the
	// comments go out.
	if _, err := s.runner.Run([]string{
		"git", "-C", request.Repository, "cat-file", "-e", request.HeadSHA + "^{commit}",
	}, "", reviewFetchTimeout); err != nil {
		return fmt.Errorf("MR !%d's head %s could not be fetched; it may have been pushed over. Run this again",
			request.IID, request.HeadSHA)
	}

	return nil
}
