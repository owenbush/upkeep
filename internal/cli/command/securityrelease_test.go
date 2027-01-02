package command

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/workflow"
)

const (
	pathautoFork   = "https://git.drupalcode.org/security/3555555-pathauto-security.git"
	releasedCommit = "cccccccc0000000000000000000000000000000c"
	fixCommit      = "dddddddd0000000000000000000000000000000d"
)

// recordingSecurityReleaser records what it was asked to build and push.
type recordingSecurityReleaser struct {
	requests   []adapter.SecurityReleaseRequest
	prepared   adapter.PreparedSecurityRelease
	prepareErr error
	pushes     []adapter.ReleasePush
	branches   []string
	pushErr    error
}

func (r *recordingSecurityReleaser) PrepareSecurityRelease(
	request adapter.SecurityReleaseRequest,
) (*adapter.PreparedSecurityRelease, error) {
	if request.Building == nil {
		panic("the build is not announced")
	}
	// A refusal stands for one over the checkout, which comes before the
	// build is announced, as the adapter orders them.
	announce := request.Building
	request.Building = nil
	r.requests = append(r.requests, request)
	if r.prepareErr != nil {
		return nil, r.prepareErr
	}
	announce()
	prepared := r.prepared

	return &prepared, nil
}

func (r *recordingSecurityReleaser) PushSecurityRelease(
	_ *adapter.PreparedSecurityRelease, push adapter.ReleasePush, branch string,
) error {
	r.pushes = append(r.pushes, push)
	r.branches = append(r.branches, branch)

	return r.pushErr
}

func aSecurityReleaser() *recordingSecurityReleaser {
	return &recordingSecurityReleaser{prepared: adapter.PreparedSecurityRelease{
		Fix: fixCommit, SHA: releasedCommit, Files: []string{"src/Alias.php"},
		Stat: " src/Alias.php | 2 +-\n 1 file changed",
	}}
}

// at stands the release clock at a moment, UTC.
func at(t *testing.T, moment string) {
	t.Helper()

	when, err := time.Parse(time.RFC3339, moment)
	if err != nil {
		t.Fatal(err)
	}
	previous := securityReleaseNow
	securityReleaseNow = func() time.Time { return when }
	t.Cleanup(func() { securityReleaseNow = previous })
}

// inTheWindow is a Tuesday evening, UTC.
const inTheWindow = "2027-01-05T18:30:00Z"

// invokeSecurityRelease invokes security:release from a checkout of the
// pathauto fork, with a scripted GitLab and prompt. A nil releaser is the
// tree with none.
func invokeSecurityRelease(
	t *testing.T, scene *releasingGitlab, prompt scriptedPrompt, releaser SecurityReleaser, args ...string,
) (int, string, string) {
	t.Helper()

	count := 0
	prompt.at = &count
	surface := Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: scene.client()},
		Issues:  scriptedIssues{projectNids: map[string]int{"pathauto": 17345}},
		Prompts: func(*cobra.Command) cli.Prompt { return prompt },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	}
	if releaser != nil {
		surface.SecurityReleases = releaser
	}

	return invokeWith(t, NewRoot(surface), append([]string{"security:release"}, args...)...)
}

func aPersonSaying(answers ...string) (scriptedPrompt, *[]string) {
	asked := []string{}

	return scriptedPrompt{interactive: true, answers: answers, asked: &asked}, &asked
}

// The release: the fix built onto the line's tip, shown, confirmed, pushed
// with its tag, then the link with the Security update reminder. Inside the
// window with no tests and a pushed fix, it warns about nothing.
func TestSecurityReleasePushesTheFixWithItsTag(t *testing.T) {
	inCheckout(t, pathautoFork)
	at(t, inTheWindow)
	releaser := aSecurityReleaser()
	prompt, asked := aPersonSaying("yes")

	code, stdout, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, releaser,
		"2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	dir, _ := workingDirectory()
	wantRequest := adapter.SecurityReleaseRequest{
		Checkout: dir, FetchURL: "https://git.drupalcode.org/project/pathauto.git",
		Branch: "2.0.x", Tip: tipOf20x, Message: "Security fix",
	}
	if len(releaser.requests) != 1 || !reflect.DeepEqual(releaser.requests[0], wantRequest) {
		t.Errorf("asked to build %+v, want %+v", releaser.requests, wantRequest)
	}
	wantPush := adapter.ReleasePush{
		FetchURL: "https://git.drupalcode.org/project/pathauto.git",
		PushURL:  "git@git.drupal.org:project/pathauto.git", SHA: releasedCommit, Tag: "2.0.2",
	}
	if len(releaser.pushes) != 1 || releaser.pushes[0] != wantPush || releaser.branches[0] != "2.0.x" {
		t.Fatalf("pushed %+v to %v, want %+v to 2.0.x", releaser.pushes, releaser.branches, wantPush)
	}
	if len(*asked) != 1 || (*asked)[0] != "Push this commit to 2.0.x of project/pathauto, with tag 2.0.2?" {
		t.Errorf("asked %q", *asked)
	}
	for _, expected := range []string{
		"Security release 2.0.2 of project/pathauto", "Tag:     2.0.2",
		"Commit:  " + releasedCommit + ` ("Security fix")`, "On:      2.0.x, at its tip aaaaaaaa",
		"Fix:     dddddddd in the checkout", "Push to: git@git.drupal.org:project/pathauto.git",
		"Building the release commit", "1 file changed", "Pushed cccccccc to 2.0.x and tagged it 2.0.2.",
		`tick "Security update"`, "https://www.drupal.org/node/add/project-release/17345",
	} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
	if strings.Contains(stderr, "Warning") {
		t.Errorf("warned with nothing to warn about:\n%s", stderr)
	}
	if stdout != "" {
		t.Errorf("stdout: %q", stdout)
	}
}

// What a person should stop and think about is said, and none of it refuses.
func TestSecurityReleaseWarnsWithoutRefusing(t *testing.T) {
	inCheckout(t, pathautoFork)
	at(t, "2027-01-05T16:59:00Z")
	releaser := aSecurityReleaser()
	releaser.prepared.Unpushed = true
	releaser.prepared.Upstream = "eeeeeeeeeeee"
	releaser.prepared.Files = []string{
		"src/Alias.php", "lib/FooTest.php", "tests/fixture.yml", "sub/tests/data.yml", "src/Contests.php",
	}
	prompt, _ := aPersonSaying("yes")

	code, _, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, releaser,
		"2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || len(releaser.pushes) != 1 {
		t.Fatalf("exit %d, pushed %d (%s)", code, len(releaser.pushes), stderr)
	}
	for _, expected := range []string{
		"dddddddd is on no branch of the fork",
		"which is at eeeeeeee",
		"tests (lib/FooTest.php, tests/fixture.yml, sub/tests/data.yml)",
		"it is Tuesday 16:59 UTC",
	} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
	if strings.Contains(stderr, "src/Alias.php,") || strings.Contains(stderr, "Contests") {
		t.Errorf("a source file was called a test:\n%s", stderr)
	}
}

// Any day but Tuesday is outside the window, whatever the hour.
func TestSecurityReleaseWindowIsTuesdayEvening(t *testing.T) {
	for moment, warned := range map[string]bool{
		"2027-01-05T17:00:00Z": false,
		"2027-01-05T23:59:00Z": false,
		"2027-01-06T18:00:00Z": true,
		"2027-01-04T18:00:00Z": true,
	} {
		t.Run(moment, func(t *testing.T) {
			inCheckout(t, pathautoFork)
			at(t, moment)
			prompt, _ := aPersonSaying("no")

			_, _, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, aSecurityReleaser(),
				"2.0.2", "--cockpit="+aDashboardCockpit(t))

			if strings.Contains(stderr, "usually go out on a Tuesday") != warned {
				t.Errorf("warned=%t, want %t:\n%s", !warned, warned, stderr)
			}
		})
	}
}

// A dry run builds and shows the commit and asks nothing; a person saying no
// pushes nothing. Either way the scratch clone is the adapter's to remove.
func TestSecurityReleaseCanStopBeforeThePush(t *testing.T) {
	for name, args := range map[string][]string{
		"dry run": {"--dry-run"},
		"no":      {},
	} {
		t.Run(name, func(t *testing.T) {
			inCheckout(t, pathautoFork)
			at(t, inTheWindow)
			releaser := aSecurityReleaser()
			prompt, asked := aPersonSaying("no")

			code, _, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, releaser,
				append([]string{"2.0.2", "--cockpit=" + aDashboardCockpit(t)}, args...)...)

			if code != workflow.OK || len(releaser.pushes) != 0 || len(releaser.requests) != 1 {
				t.Fatalf("exit %d, built %d, pushed %d (%s)",
					code, len(releaser.requests), len(releaser.pushes), stderr)
			}
			if !strings.Contains(stderr, "Nothing was pushed.") && !strings.Contains(stderr, "nothing was pushed") {
				t.Errorf("stderr:\n%s", stderr)
			}
			if name == "dry run" && len(*asked) != 0 {
				t.Errorf("a dry run asked %q", *asked)
			}
		})
	}
}

// The message is the person's to choose, and must not be empty.
func TestSecurityReleaseTakesAMessage(t *testing.T) {
	inCheckout(t, pathautoFork)
	at(t, inTheWindow)
	releaser := aSecurityReleaser()
	prompt, _ := aPersonSaying("no")

	code, _, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, releaser,
		"2.0.2", "--message=  Security release  ", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || releaser.requests[0].Message != "Security release" {
		t.Fatalf("exit %d, built %+v (%s)", code, releaser.requests, stderr)
	}
}

// Every refusal comes before anything is built or pushed, and says why.
func TestSecurityReleaseRefuses(t *testing.T) {
	cases := map[string]struct {
		prompt   scriptedPrompt
		remote   string
		arrange  func(*releasingGitlab, *recordingSecurityReleaser)
		args     []string
		none     bool
		want     string
		built    bool
		outsider bool
	}{
		"no terminal": {
			prompt: scriptedPrompt{}, want: "needs a person at a terminal, and has no --yes",
		},
		"no releaser": {none: true, want: "no way to push a release"},
		"outside a checkout": {
			outsider: true, want: "this directory is not inside one",
		},
		"an SSH remote": {
			remote: "git@git.drupal.org:security/3555555-pathauto-security.git", want: "SSH",
		},
		"not a version":  {args: []string{"2.0"}, want: "not a drupal.org release version"},
		"already tagged": {args: []string{"2.0.1"}, want: "tag 2.0.1 already exists"},
		"no line branch": {
			args: []string{"3.0.0"}, want: "has no branch 3.0.x or 3.x for 3.0.0. A security release goes on a line",
		},
		"an empty message": {args: []string{"2.0.2", "--message= "}, want: "--message is empty"},
		"no project": {
			arrange: func(s *releasingGitlab, _ *recordingSecurityReleaser) { s.project = "" },
			want:    "project lookup failed",
		},
		"no SSH URL": {
			arrange: func(s *releasingGitlab, _ *recordingSecurityReleaser) {
				s.project = strings.Replace(s.project, "git@git.drupal.org:project/pathauto.git", "", 1)
			},
			want: "no SSH URL",
		},
		"unreadable tags": {
			arrange: func(s *releasingGitlab, _ *recordingSecurityReleaser) { s.tagStatus = http.StatusInternalServerError },
			want:    "tag list failed",
		},
		"unreadable branches": {
			arrange: func(s *releasingGitlab, _ *recordingSecurityReleaser) {
				s.branchStatus = http.StatusInternalServerError
			},
			want: "branch list failed",
		},
		"unreadable tip": {
			arrange: func(s *releasingGitlab, _ *recordingSecurityReleaser) { s.refStatus = http.StatusInternalServerError },
			want:    "branch lookup failed",
		},
		"the fix will not build": {
			arrange: func(_ *releasingGitlab, r *recordingSecurityReleaser) {
				r.prepareErr = errors.New("the fix does not apply cleanly")
			},
			want: "the fix does not apply cleanly", built: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			remote := pathautoFork
			if tc.remote != "" {
				remote = tc.remote
			}
			if tc.outsider {
				standingIn(t, t.TempDir(), nil)
			} else {
				inCheckout(t, remote)
			}
			at(t, inTheWindow)
			prompt := tc.prompt
			if name != "no terminal" {
				prompt, _ = aPersonSaying("yes")
			}
			scene, releaser := aReleasableProject(t), aSecurityReleaser()
			if tc.arrange != nil {
				tc.arrange(scene, releaser)
			}
			args := tc.args
			if args == nil {
				args = []string{"2.0.2"}
			}
			var given SecurityReleaser = releaser
			if tc.none {
				given = nil
			}

			code, _, stderr := invokeSecurityRelease(t, scene, prompt, given,
				append(args, "--cockpit="+aDashboardCockpit(t))...)

			if code != workflow.Infrastructure || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit %d, stderr:\n%s\nwant %q", code, stderr, tc.want)
			}
			if len(releaser.pushes) != 0 || (len(releaser.requests) != 0) != tc.built {
				t.Errorf("built %d, pushed %d", len(releaser.requests), len(releaser.pushes))
			}
			if strings.Contains(stderr, "Building the release commit") {
				t.Errorf("a refusal was announced as a build:\n%s", stderr)
			}
			if strings.Contains(stderr, "3555555") {
				t.Errorf("the refusal names the issue:\n%s", stderr)
			}
		})
	}
}

// A refused push is said, with nothing claimed as pushed.
func TestSecurityReleaseReportsARefusedPush(t *testing.T) {
	inCheckout(t, pathautoFork)
	at(t, inTheWindow)
	releaser := aSecurityReleaser()
	releaser.pushErr = errors.New("Pushing tag 2.0.2 was refused")
	prompt, _ := aPersonSaying("yes")

	code, _, stderr := invokeSecurityRelease(t, aReleasableProject(t), prompt, releaser,
		"2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || !strings.Contains(stderr, "was refused") ||
		strings.Contains(stderr, "Pushed ") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}

// With no project nid the link falls back to the project page.
func TestSecurityReleaseLinksTheProjectWhenItsNidIsUnknown(t *testing.T) {
	inCheckout(t, pathautoFork)
	at(t, inTheWindow)
	prompt, _ := aPersonSaying("yes")
	count := 0
	prompt.at = &count
	surface := Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: aReleasableProject(t).client()},
		Issues:  scriptedIssues{}, Prompts: func(*cobra.Command) cli.Prompt { return prompt },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
		SecurityReleases: aSecurityReleaser(),
	}

	code, _, stderr := invokeWith(t, NewRoot(surface), "security:release", "2.0.2", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || !strings.Contains(stderr, "https://www.drupal.org/project/pathauto\n") {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
}
