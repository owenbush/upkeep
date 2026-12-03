package command

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/workflow"
)

const (
	tipOf20x = "aaaaaaaa0000000000000000000000000000000a"
	tipOf21x = "bbbbbbbb0000000000000000000000000000000b"
)

// recordingPusher records what it was asked to push, and fails when told to.
type recordingPusher struct {
	pushed []adapter.ReleasePush
	err    error
}

func (p *recordingPusher) PushRelease(push adapter.ReleasePush) error {
	p.pushed = append(p.pushed, push)

	return p.err
}

// aReleasableProject is pathauto with a 2.0.x line released to 2.0.1 and its
// tip at tipOf20x.
func aReleasableProject(t *testing.T) *releasingGitlab {
	t.Helper()

	scene := aReleasingGitlab(t)
	scene.merged = someMergedWork
	scene.refs = map[string]string{"2.0.x": tipOf20x, tipOf20x: tipOf20x, "aaaaaaaa": tipOf20x}

	return scene
}

// runReleaseCommand invokes the tree with a scripted GitLab, prompt and
// pusher. A nil pusher is the tree with none.
func runReleaseCommand(
	t *testing.T, scene *releasingGitlab, prompt scriptedPrompt, pusher ReleasePusher, args ...string,
) (int, string, string) {
	t.Helper()

	at := 0
	prompt.at = &at

	surface := Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: scene.client()},
		Issues:  scriptedIssues{projectNids: map[string]int{"pathauto": 17345}},
		Prompts: func(*cobra.Command) cli.Prompt { return prompt },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	}
	if pusher != nil {
		surface.Releases = pusher
	}

	return invokeWith(t, NewRoot(surface), append([]string{"release"}, args...)...)
}

// The ordinary release: the next patch on an existing line, tagged at the
// branch's tip, confirmed at the prompt, then the link to make the release.
func TestReleaseTagsTheTipOfTheLinesBranch(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}
	asked := []string{}

	code, stdout, stderr := runReleaseCommand(t, scene,
		scriptedPrompt{interactive: true, answers: []string{"yes"}, asked: &asked}, pusher,
		"pathauto", "2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if len(pusher.pushed) != 1 {
		t.Fatalf("pushed %d times", len(pusher.pushed))
	}
	want := adapter.ReleasePush{
		FetchURL: "https://git.drupalcode.org/project/pathauto.git",
		PushURL:  "git@git.drupal.org:project/pathauto.git",
		SHA:      tipOf20x, Tag: "2.0.2",
	}
	if pusher.pushed[0] != want {
		t.Errorf("pushed %+v, want %+v", pusher.pushed[0], want)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "Push tag 2.0.2 to project/pathauto?") {
		t.Errorf("asked %q", asked)
	}
	// What will be pushed is said before it is.
	for _, expected := range []string{"Tag:     2.0.2", "Commit:  " + tipOf20x, "Branch:  2.0.x (its tip)", "Push to: git@"} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
	// The notes are the payload, drafted up to the commit being tagged, as the
	// release node's HTML body; the range they cover is said on stderr.
	if !strings.HasPrefix(stdout, "<h3>") || !strings.Contains(stdout, ">!42</a>") {
		t.Errorf("stdout is not the HTML body:\n%s", stdout)
	}
	if strings.Contains(stdout, "since") || !strings.Contains(stderr, "2.0.x since 2.0.1") {
		t.Errorf("the range is not on stderr alone:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	if !scene.asked("ref_name=2.0.1.." + tipOf20x) {
		t.Errorf("the notes were not drafted up to the commit: %v", scene.requests)
	}
	if !strings.Contains(stderr, "https://www.drupal.org/node/add/project-release/17345") {
		t.Errorf("no release link:\n%s", stderr)
	}
}

// A new minor: the branch does not exist, --ref names where to cut it, and
// the branch and tag go together.
func TestReleaseCreatesTheLinesBranchFromRef(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}

	code, stdout, stderr := runReleaseCommand(t, scene, scriptedPrompt{}, pusher,
		"pathauto", "2.1.0", "--ref=2.0.x", "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if len(pusher.pushed) != 1 || pusher.pushed[0].NewBranch != "2.1.x" || pusher.pushed[0].SHA != tipOf20x {
		t.Fatalf("pushed %+v", pusher.pushed)
	}
	if !strings.Contains(stderr, "2.1.x (new — created at this commit)") ||
		!strings.Contains(stderr, "and created branch 2.1.x") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if !strings.Contains(stderr, "2.1.x since 2.0.1") || !strings.Contains(stdout, "!42") {
		t.Errorf("the notes are not drafted for the new branch:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	// A new branch has no merge requests of its own: any target counts, and
	// history decides.
	if scene.asked("target_branch=") {
		t.Errorf("the merged listing was narrowed to a branch: %v", scene.requests)
	}
}

// --dry-run checks and shows everything and pushes nothing, and needs nobody
// there to confirm.
func TestReleaseDryRunPushesNothing(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}

	code, stdout, stderr := runReleaseCommand(t, scene, scriptedPrompt{}, pusher,
		"pathauto", "2.0.2", "--dry-run", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if len(pusher.pushed) != 0 {
		t.Errorf("a dry run pushed %+v", pusher.pushed)
	}
	if !strings.Contains(stderr, "nothing was pushed") || !strings.Contains(stdout, "!42") {
		t.Errorf("stdout %q\nstderr %q", stdout, stderr)
	}
}

// The default answer is no, and no pushes nothing.
func TestReleaseDeclinedPushesNothing(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}

	code, _, stderr := runReleaseCommand(t, scene, scriptedPrompt{interactive: true, answers: []string{""}}, pusher,
		"pathauto", "2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || len(pusher.pushed) != 0 || !strings.Contains(stderr, "Nothing was pushed.") {
		t.Errorf("exit %d, pushed %+v, stderr %q", code, pusher.pushed, stderr)
	}
}

// Nobody there and no --yes: refused before a single request.
func TestReleaseWithNobodyToConfirmRefusesFirst(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}

	code, _, stderr := runReleaseCommand(t, scene, scriptedPrompt{}, pusher,
		"pathauto", "2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || !strings.Contains(stderr, "--yes") || !strings.Contains(stderr, "--dry-run") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	if len(scene.requests) != 0 || len(pusher.pushed) != 0 {
		t.Errorf("it went ahead: %v %+v", scene.requests, pusher.pushed)
	}
}

// drupal.org's rules, each refused before anything is pushed.
func TestReleaseRefusesWhatDrupalOrgWouldNot(t *testing.T) {
	for name, scene := range map[string]struct {
		args    []string
		breaks  func(*releasingGitlab)
		expects string
	}{
		"not a version":     {args: []string{"v2.0.2"}, expects: "not a drupal.org release version"},
		"already tagged":    {args: []string{"2.0.1"}, expects: "tag 2.0.1 already exists"},
		"older on its line": {args: []string{"2.0.1-rc1"}, expects: "not newer than 2.0.1"},
		"no branch and no ref": {
			args: []string{"2.1.0"}, expects: "has no branch 2.1.x or 2.x for 2.1.0. Pass --ref",
		},
		"a ref behind the tip": {
			args: []string{"2.0.2", "--ref=" + tipOf21x},
			breaks: func(s *releasingGitlab) {
				s.refs[tipOf21x] = tipOf21x
			},
			expects: "a release is tagged at its tip (aaaaaaaa), not at",
		},
		"an unknown ref": {args: []string{"2.1.0", "--ref=nope"}, expects: "--ref lookup failed"},
		"no ssh url": {
			args: []string{"2.0.2"},
			breaks: func(s *releasingGitlab) {
				s.project = `{"id":1,"path":"pathauto","path_with_namespace":"project/pathauto"}`
			},
			expects: "no SSH URL",
		},
		"the project is not there": {
			args: []string{"2.0.2"}, breaks: func(s *releasingGitlab) { s.project = "" },
			expects: "project lookup failed",
		},
		"the tags do not list": {
			args: []string{"2.0.2"}, breaks: func(s *releasingGitlab) { s.tagStatus = http.StatusInternalServerError },
			expects: "tag list failed",
		},
		"the branches do not list": {
			args:    []string{"2.0.2"},
			breaks:  func(s *releasingGitlab) { s.branchStatus = http.StatusInternalServerError },
			expects: "branch list failed",
		},
		"the branch tip does not read": {
			args: []string{"2.0.2"}, breaks: func(s *releasingGitlab) { s.refStatus = http.StatusInternalServerError },
			expects: "branch lookup failed",
		},
		"the notes do not draft": {
			args:    []string{"2.0.2"},
			breaks:  func(s *releasingGitlab) { s.commitStatus = http.StatusInternalServerError },
			expects: "tag history check failed",
		},
	} {
		gitlab := aReleasableProject(t)
		if scene.breaks != nil {
			scene.breaks(gitlab)
		}
		pusher := &recordingPusher{}

		code, stdout, stderr := runReleaseCommand(t, gitlab, scriptedPrompt{}, pusher,
			append(append([]string{"pathauto"}, scene.args...), "--yes", "--cockpit="+aDashboardCockpit(t))...)

		if code != workflow.Infrastructure || !strings.Contains(stderr, scene.expects) {
			t.Errorf("%s: exit %d, stderr %q", name, code, stderr)
		}
		if len(pusher.pushed) != 0 || stdout != "" {
			t.Errorf("%s: it went ahead: %+v %q", name, pusher.pushed, stdout)
		}
	}
}

// CI is reported, allowed-to-fail jobs included, and never refuses.
func TestReleaseWarnsAboutCI(t *testing.T) {
	for name, scene := range map[string]struct {
		setup   func(*releasingGitlab)
		expects string
	}{
		"no pipeline": {setup: func(*releasingGitlab) {}, expects: "no CI pipeline has run on aaaaaaaa"},
		"failed jobs": {
			setup: func(s *releasingGitlab) {
				s.pipelines = `[{"id":9,"status":"success","web_url":"https://ci/9"}]`
				s.jobs = `[{"name":"phpunit","status":"success"},{"name":"phpcs","status":"failed","allow_failure":true},
				           {"name":"composer","status":"failed"}]`
			},
			expects: "has failed jobs: phpcs (allowed to fail), composer — https://ci/9",
		},
		"not successful": {
			setup: func(s *releasingGitlab) {
				s.pipelines = `[{"id":9,"status":"running","web_url":"https://ci/9"}]`
			},
			expects: "is running, not success",
		},
		"pipelines unreadable": {
			setup:   func(s *releasingGitlab) { s.pipeStatus = http.StatusInternalServerError },
			expects: "could not read CI for aaaaaaaa",
		},
		"jobs unreadable": {
			setup: func(s *releasingGitlab) {
				s.pipelines = `[{"id":9,"status":"failed"}]`
				s.jobsStatus = http.StatusInternalServerError
			},
			expects: "could not read the jobs of pipeline 9",
		},
	} {
		gitlab := aReleasableProject(t)
		scene.setup(gitlab)

		code, _, stderr := runReleaseCommand(t, gitlab, scriptedPrompt{}, &recordingPusher{},
			"pathauto", "2.0.2", "--dry-run", "--cockpit="+aDashboardCockpit(t))

		if code != workflow.OK || !strings.Contains(stderr, "Warning: ") || !strings.Contains(stderr, scene.expects) {
			t.Errorf("%s: exit %d, stderr %q", name, code, stderr)
		}
	}

	// A clean pipeline says nothing.
	gitlab := aReleasableProject(t)
	gitlab.pipelines = `[{"id":9,"status":"success"}]`
	gitlab.jobs = `[{"name":"phpunit","status":"success"}]`
	_, _, stderr := runReleaseCommand(t, gitlab, scriptedPrompt{}, &recordingPusher{},
		"pathauto", "2.0.2", "--dry-run", "--cockpit="+aDashboardCockpit(t))
	if strings.Contains(stderr, "CI") {
		t.Errorf("a clean pipeline was warned about: %q", stderr)
	}
}

// A refused push is the error, and no link is printed for a release that
// does not exist.
func TestReleaseReportsARefusedPush(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{err: errors.New("Pushing tag 2.0.2 to git@x was refused")}

	code, _, stderr := runReleaseCommand(t, scene, scriptedPrompt{}, pusher,
		"pathauto", "2.0.2", "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || !strings.Contains(stderr, "was refused") || strings.Contains(stderr, "node/add") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// With no node id the link is the project page, not nothing.
func TestReleaseLinksTheProjectWhenItsNodeCannotBeRead(t *testing.T) {
	scene := aReleasableProject(t)
	pusher := &recordingPusher{}
	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: scene.client()},
		Issues:  noIssues{}, Prompts: noPrompts, Volumes: noVolumes{}, Sizer: noSizer,
		Browser: cli.NoBrowser{}, Releases: pusher,
	})

	code, _, stderr := invokeWith(t, root, "release", "pathauto", "2.0.2", "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || !strings.Contains(stderr, "https://www.drupal.org/project/pathauto\n") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// A tree built without a pusher refuses at the push, having checked
// everything.
func TestReleaseWithNoPusherRefuses(t *testing.T) {
	scene := aReleasableProject(t)

	code, _, stderr := runReleaseCommand(t, scene, scriptedPrompt{}, nil,
		"pathauto", "2.0.2", "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || !strings.Contains(stderr, "no way to push a release") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}
