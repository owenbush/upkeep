package adapter

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// A security release: the fix from a private fork's checkout, applied to the
// public project's release branch as one commit with a message that says
// nothing about it, and pushed with its tag (#106).
//
// The fix is taken from the person's own checkout, not downloaded: the
// checkout already holds it, fetched with the token they typed, so the
// release needs no token and reaches nothing private. Everything else — the
// release branch, the push — is the public project, exactly as `release`.

// SecurityReleaseRequest is what to release and from where.
type SecurityReleaseRequest struct {
	// Checkout is a directory inside the security checkout holding the fix.
	Checkout string
	// FetchURL is the public project's anonymous HTTPS clone URL.
	FetchURL string
	// Branch is the public release branch the fix is applied to.
	Branch string
	// Tip is the commit Branch was read at. The clone must find it there,
	// so the commit shown is built on the commit checked.
	Tip string
	// Message is the commit message: generic, by the Security Team's rule.
	Message string
	// Building is called once the checkout has passed its checks, just
	// before the clone: the moment to say the build has started, so a
	// refusal over the checkout is not announced as one. Nil says nothing.
	Building func()
}

// PreparedSecurityRelease is the commit built in a scratch clone, ready to
// push. Remove it when done, pushed or not.
type PreparedSecurityRelease struct {
	// Dir is the scratch clone holding the commit.
	Dir string
	// Fix is the checkout commit the change was taken from.
	Fix string
	// SHA is the new commit on top of the release branch's tip.
	SHA string
	// Files are the paths the commit changes.
	Files []string
	// Stat is git's summary of the change, for showing before the push.
	Stat string
	// Unpushed is set when no branch of the fork holds the checkout's
	// commit, as of git's last fetch: it exists only on this machine, so the
	// Security Team cannot have reviewed it. Asked of every remote-tracking
	// branch rather than only the upstream, because a branch made locally has
	// no upstream and is the clearest case of all.
	Unpushed bool
	// Upstream is the commit the checkout's branch has in the fork, set only
	// when the fix is on the fork but that branch has moved on from it: the
	// reviewed fix may include more than what is about to be released.
	Upstream string
}

// Remove deletes the scratch clone.
func (p *PreparedSecurityRelease) Remove() {
	if p != nil && p.Dir != "" {
		_ = os.RemoveAll(p.Dir)
	}
}

// securityCloneTimeout bounds the one step that moves a whole branch's
// history: merging the fix needs the commit it branched from.
const securityCloneTimeout = 10 * time.Minute

// PrepareSecurityRelease builds the release commit, or says why it cannot.
//
// The fix is everything the checkout's HEAD has that the release branch does
// not, merged as one squashed change, so a fix branched from an older commit
// of the line still lands on the tip, and a conflict stops it rather than
// releasing something nobody reviewed.
func (p *ReleasePusher) PrepareSecurityRelease(request SecurityReleaseRequest) (*PreparedSecurityRelease, error) {
	state, err := p.readFix(request.Checkout)
	if err != nil {
		return nil, err
	}
	if request.Building != nil {
		request.Building()
	}

	dir, err := os.MkdirTemp(p.scratch, "upkeep-security-release-")
	if err != nil {
		return nil, fmt.Errorf("could not make a scratch clone for the release: %w", err)
	}
	prepared := &PreparedSecurityRelease{
		Dir: dir, Fix: state.fix, Unpushed: state.unpushed, Upstream: state.upstream,
	}

	if err := p.buildSecurityCommit(prepared, state.top, request); err != nil {
		prepared.Remove()

		return nil, err
	}

	return prepared, nil
}

// fixState is what readFix learns about the checkout.
type fixState struct {
	top, fix, upstream string
	unpushed           bool
}

// readFix is the checkout's top level and HEAD, refusing uncommitted changes
// to tracked files: the release is the commit, and an edit left out of it is
// an edit the release would silently drop.
func (p *ReleasePusher) readFix(dir string) (fixState, error) {
	top, err := p.runner.Run([]string{"git", "-C", dir, "rev-parse", "--show-toplevel"}, "", releaseTimeout)
	if err != nil {
		return fixState{}, fmt.Errorf("could not find the checkout's repository: %w", err)
	}
	top = strings.TrimSpace(top)

	changes, err := p.runner.Run([]string{
		"git", "-C", top, "status", "--porcelain", "--untracked-files=no",
	}, "", releaseTimeout)
	if err != nil {
		return fixState{}, err
	}
	if strings.TrimSpace(changes) != "" {
		return fixState{}, errors.New(
			"the checkout has uncommitted changes. The release is made from the checkout's last " +
				"commit, so commit the fix (and push it to the fork for review) first",
		)
	}

	fix, err := p.runner.Run([]string{"git", "-C", top, "rev-parse", "HEAD"}, "", releaseTimeout)
	if err != nil {
		return fixState{}, err
	}
	state := fixState{top: top, fix: strings.TrimSpace(fix)}

	// The public project's branches are remote-tracking too, and cannot hold
	// an unreleased fix; a HEAD they do hold releases nothing and is refused
	// later as an empty change.
	holders, err := p.runner.Run([]string{
		"git", "-C", top, "for-each-ref", "--contains", state.fix, "--format=%(refname)", "refs/remotes",
	}, "", releaseTimeout)
	if err != nil {
		return fixState{}, err
	}
	state.unpushed = strings.TrimSpace(holders) == ""

	// No upstream is not a finding here: whether the fix is on the fork at all
	// is asked above.
	upstream, tracked := p.runner.TryRun([]string{
		"git", "-C", top, "rev-parse", "--verify", "--quiet", "@{upstream}",
	}, "", releaseTimeout)
	if upstream = strings.TrimSpace(upstream); tracked && !state.unpushed && upstream != state.fix {
		state.upstream = upstream
	}

	return state, nil
}

// buildSecurityCommit clones the release branch, takes the fix from the
// checkout over the local filesystem, and commits it squashed.
func (p *ReleasePusher) buildSecurityCommit(
	prepared *PreparedSecurityRelease, checkout string, request SecurityReleaseRequest,
) error {
	dir := prepared.Dir
	git := func(args ...string) (string, error) {
		return p.runner.Run(append([]string{"git", "-C", dir}, args...), "", releaseTimeout)
	}

	if _, err := p.runner.Run([]string{
		"git", "clone", "--quiet", "--single-branch", "--branch", request.Branch, request.FetchURL, dir,
	}, "", securityCloneTimeout); err != nil {
		return fmt.Errorf("could not clone %s of the public project: %w", request.Branch, err)
	}
	head, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != request.Tip {
		return fmt.Errorf("%s moved while the release was being prepared (it was %s, the clone has %s). "+
			"Run it again", request.Branch, request.Tip, strings.TrimSpace(head))
	}

	// A path on this machine: nothing leaves it, and no token is asked for.
	if _, err := git("fetch", "--quiet", checkout, prepared.Fix); err != nil {
		return fmt.Errorf("could not take the fix from the checkout: %w", err)
	}

	merged := p.runner.Capture([]string{
		"git", "-C", dir, "merge", "--squash", "--no-commit", "--quiet", prepared.Fix,
	}, "", releaseTimeout)
	if !merged.Succeeded() {
		return fmt.Errorf("the fix does not apply cleanly to the tip of %s:\n%s\n\n"+
			"Bring the fix up to date with %s in the fork, push it for review, and run this again",
			request.Branch, strings.TrimSpace(merged.Output), request.Branch)
	}

	files, err := git("diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	// One path a line: a path may hold a space, and git quotes only the odd ones.
	prepared.Files = strings.FieldsFunc(files, func(r rune) bool { return r == '\n' })
	if len(prepared.Files) == 0 {
		return fmt.Errorf("the checkout's commit changes nothing that %s does not already have", request.Branch)
	}

	if _, err := git("commit", "--quiet", "-m", request.Message); err != nil {
		return fmt.Errorf("could not commit the fix: %w", err)
	}
	sha, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	prepared.SHA = strings.TrimSpace(sha)
	stat, err := git("diff", "--stat", request.Tip, prepared.SHA)
	if err != nil {
		return err
	}
	prepared.Stat = strings.TrimRight(stat, "\n")

	return nil
}

// PushSecurityRelease pushes the prepared commit onto its branch with its tag,
// atomically, over SSH. The branch update is a fast-forward from the tip the
// commit was built on, so if anything landed meanwhile the push is refused and
// nothing — not even the tag — is published.
//
// push names the tag and where it goes; branch is the existing release branch.
func (p *ReleasePusher) PushSecurityRelease(prepared *PreparedSecurityRelease, push ReleasePush, branch string) error {
	pushed := p.runner.Capture([]string{
		"git", "-C", prepared.Dir, "push", "--atomic", "--porcelain", push.PushURL,
		prepared.SHA + ":refs/heads/" + branch,
		prepared.SHA + ":refs/tags/" + push.Tag,
	}, "", releaseTimeout)
	if !pushed.Succeeded() {
		return fmt.Errorf("%s", ExplainReleaseRefusal(push, pushed.Output))
	}

	return nil
}
