package adapter

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/owenbush/upkeep/internal/proc"
)

// ReleasePush is one release tag, and the branch to create with it when the
// release line has none yet.
type ReleasePush struct {
	// FetchURL is the project's anonymous HTTPS clone URL.
	FetchURL string
	// PushURL is the SSH URL GitLab advertises, never assembled (remote.go).
	PushURL string
	// SHA is the full commit to tag: a SHA, never a name, so the commit
	// confirmed is the commit pushed however the branch moves meanwhile.
	SHA string
	Tag string
	// NewBranch is the branch to create at SHA, or "" when it exists.
	NewBranch string
}

// releaseTimeout bounds each git step. The fetch is one commit with no trees,
// and the push sends nothing the server lacks.
const releaseTimeout = 2 * time.Minute

// ReleasePusher pushes a release tag without a working copy.
//
// A release needs no environment: the commit is already on drupal.org, and
// all a push has to do is name it. So this fetches exactly that commit — one
// commit, no history, no trees — into a scratch bare repository and pushes
// refs pointing at it. Over SSH, as `issue:publish` does, because upkeep never hands
// git a credential. Atomic, so a new branch and its first tag land together or
// not at all.
type ReleasePusher struct {
	runner proc.Runner
	// scratch is where the bare repository is made; "" is the system's
	// temporary directory.
	scratch string
}

// NewReleasePusher builds one over a runner.
func NewReleasePusher(runner proc.Runner) *ReleasePusher { return &ReleasePusher{runner: runner} }

// PushRelease pushes the tag (and branch), or says why it could not.
func (p *ReleasePusher) PushRelease(push ReleasePush) error {
	dir, err := os.MkdirTemp(p.scratch, "upkeep-release-")
	if err != nil {
		return fmt.Errorf("could not make a scratch repository for the release: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	if _, err := p.runner.Run([]string{"git", "init", "--quiet", "--bare", dir}, "", releaseTimeout); err != nil {
		return err
	}
	if _, err := p.runner.Run([]string{
		"git", "-C", dir, "fetch", "--quiet", "--depth=1", "--filter=tree:0", push.FetchURL, push.SHA,
	}, "", releaseTimeout); err != nil {
		return fmt.Errorf("could not fetch %s from %s: %w", push.SHA, push.FetchURL, err)
	}

	command := []string{"git", "-C", dir, "push", "--atomic", "--porcelain", push.PushURL}
	if push.NewBranch != "" {
		command = append(command, push.SHA+":refs/heads/"+push.NewBranch)
	}
	command = append(command, push.SHA+":refs/tags/"+push.Tag)

	pushed := p.runner.Capture(command, "", releaseTimeout)
	if !pushed.Succeeded() {
		return fmt.Errorf("%s", ExplainReleaseRefusal(push, pushed.Output))
	}

	return nil
}

// ExplainReleaseRefusal builds the message for a refused release push.
//
// The two refusals ExplainPushRefusal tells apart apply here too, with the
// authorization answer changed: a release is pushed to the project itself,
// where only a maintainer with write access may create tags and branches, so
// there is no button to click — the access is the project's to give.
func ExplainReleaseRefusal(push ReleasePush, output string) string {
	preamble := fmt.Sprintf("Pushing tag %s to %s was refused:\n%s", push.Tag, push.PushURL, strings.TrimSpace(output))

	if authorizationRefusal.MatchString(output) {
		return preamble + "\n\nYour SSH key worked — GitLab knows who you are and will not let you " +
			"create tags or branches on this project. Releasing needs write access to it, which a " +
			"maintainer of the project grants."
	}
	if authenticationRefusal.MatchString(output) {
		return preamble + "\n\n" + authenticationHelp(GitRemote{URL: push.PushURL})
	}

	return preamble
}
