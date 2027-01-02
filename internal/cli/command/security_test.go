package command

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/check"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/security"
	"github.com/owenbush/upkeep/internal/workflow"
)

// aForkPage is a stand-in fork: no real one has this number. The module is
// the one anEnvironmentCockpit registers.
const aForkPage = "https://git.drupalcode.org/security/1234567-pathauto-security/-/work_items/1"

// securityEngine answers the security half of the engine.
type securityEngine struct {
	adapter.Engine

	ensured    []string
	ensureErr  error
	reusedFrom string
	reuseErr   error
	status     adapter.WorkingCopyStatus
	run        check.RunResult
	runErr     error
	removed    []string
	removeErr  error
	removeFork security.Fork
}

func (e *securityEngine) EnsureSecurityEnv(
	module cockpit.Module, fork security.Fork, coreMajor string,
) (adapter.Environment, error) {
	e.ensured = append(e.ensured, module.Name+" "+fork.Path+" "+coreMajor)

	return adapter.Environment{ProjectPath: "/projects/upkeepsec-x-d" + coreMajor}, e.ensureErr
}

func (e *securityEngine) ReuseSecurityEnv(dir string) (adapter.Environment, error) {
	e.reusedFrom = dir

	return adapter.Environment{ModuleName: "pathauto", CoreMajor: "11"}, e.reuseErr
}

func (e *securityEngine) InspectEnvironment(adapter.Environment) adapter.WorkingCopyStatus {
	return e.status
}

func (e *securityEngine) RunChecks(adapter.Environment, []check.Type) (check.RunResult, error) {
	return e.run, e.runErr
}

func (e *securityEngine) RemoveSecurityEnvs(fork security.Fork) ([]string, error) {
	e.removeFork = fork

	return e.removed, e.removeErr
}

// runSecurity invokes the tree against the security engine, with a prompt
// that is or is not a terminal.
func runSecurity(t *testing.T, engine *securityEngine, terminal bool, args ...string) (int, string, string) {
	t.Helper()

	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}, replace: engine}, Clients: noClients{},
		Issues: noIssues{}, Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
		Prompts: func(*cobra.Command) cli.Prompt { return scriptedPrompt{interactive: terminal} },
	})
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(errOut)
	root.SetIn(&bytes.Buffer{})
	root.SetArgs(args)

	return cli.Execute(root, errOut), out.String(), errOut.String()
}

// At a terminal, the fork is cloned for the module its name carries, and
// stdout is the working copy's path alone.
func TestSecurityCheckoutPrintsTheWorkingCopyAlone(t *testing.T) {
	root := anEnvironmentCockpit(t)
	engine := &securityEngine{}

	code, stdout, stderr := runSecurity(t, engine, true,
		"security:checkout", aForkPage, "--cockpit", root, "--version", "10")
	if code != workflow.OK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if stdout != "/projects/upkeepsec-x-d10/module\n" {
		t.Errorf("stdout %q", stdout)
	}
	if len(engine.ensured) != 1 || engine.ensured[0] != "pathauto security/1234567-pathauto-security 10" {
		t.Errorf("ensured %q", engine.ensured)
	}
	if !strings.Contains(stderr, "security:check") || !strings.Contains(stderr, `"public"`) {
		t.Errorf("stderr does not say what to do next: %s", stderr)
	}
}

// Without a terminal there is nobody to type the token, and there is no
// --yes to get past that.
func TestSecurityCheckoutNeedsSomebodyAtATerminal(t *testing.T) {
	root := anEnvironmentCockpit(t)
	engine := &securityEngine{}

	code, _, stderr := runSecurity(t, engine, false, "security:checkout", aForkPage, "--cockpit", root)
	if code != workflow.Infrastructure || !strings.Contains(stderr, "needs a person at a terminal") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if len(engine.ensured) != 0 {
		t.Errorf("cloned without a terminal: %q", engine.ensured)
	}

	code, _, stderr = runSecurity(t, engine, false, "security:checkout", aForkPage, "--yes")
	if code != workflow.Infrastructure || !strings.Contains(stderr, "unknown flag: --yes") {
		t.Errorf("--yes: exit %d: %s", code, stderr)
	}
}

// A URL that is not a fork's is refused before anything else is asked.
func TestSecurityCheckoutRefusesWhatIsNotAFork(t *testing.T) {
	engine := &securityEngine{}

	code, _, stderr := runSecurity(t, engine, true,
		"security:checkout", "https://git.drupalcode.org/project/pathauto")
	if code != workflow.Infrastructure || !strings.Contains(stderr, "not a private security fork") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// What the engine refuses reaches the person, and so does a core the module
// does not track, or an unresolvable cockpit or engine.
func TestSecurityCheckoutReportsWhatStoppedIt(t *testing.T) {
	root := anEnvironmentCockpit(t)

	code, stdout, stderr := runSecurity(t, &securityEngine{ensureErr: errors.New("clone failed")}, true,
		"security:checkout", aForkPage, "--cockpit", root)
	if code != workflow.Infrastructure || !strings.Contains(stderr, "clone failed") || stdout != "" {
		t.Errorf("exit %d, stdout %q: %s", code, stdout, stderr)
	}

	code, _, stderr = runSecurity(t, &securityEngine{}, true,
		"security:checkout", aForkPage, "--cockpit", root, "--version", "9")
	if code != workflow.Infrastructure {
		t.Errorf("untracked core: exit %d: %s", code, stderr)
	}

	code, _, stderr = runSecurity(t, &securityEngine{}, true,
		"security:checkout", aForkPage, "--cockpit", root, "--projects-root", "/elsewhere")
	if code != workflow.Infrastructure {
		t.Errorf("projects root outside home: exit %d: %s", code, stderr)
	}
}

// standingIn makes the commands under test run from dir.
func standingIn(t *testing.T, dir string, err error) {
	t.Helper()

	previous := workingDirectory
	workingDirectory = func() (string, error) { return dir, err }
	t.Cleanup(func() { workingDirectory = previous })
}

// From inside a checkout, the checks run there, the branch is named, and the
// exit code is the verdict.
func TestSecurityCheckRunsInTheCheckoutYouAreIn(t *testing.T) {
	root := anEnvironmentCockpit(t)
	standingIn(t, "/projects/upkeepsec-x-d11/module", nil)

	for name, want := range map[check.Status]int{check.Passed: workflow.OK, check.Failed: workflow.Failed} {
		engine := &securityEngine{
			status: adapter.WorkingCopyStatus{CurrentBranch: "fix", HasUnstagedChanges: true},
			run:    check.RunResult{Results: []check.Result{{Type: check.PhpUnit, Status: name}}},
		}

		code, stdout, stderr := runSecurity(t, engine, false, "security:check", "--cockpit", root)
		if code != want {
			t.Errorf("%s: exit %d: %s", name, code, stderr)
		}
		if engine.reusedFrom != "/projects/upkeepsec-x-d11/module" {
			t.Errorf("reused from %q", engine.reusedFrom)
		}
		if !strings.Contains(stdout, "Checked the security checkout on fix on core 11. Nothing was cached.") {
			t.Errorf("stdout %q", stdout)
		}
		if !strings.Contains(stderr, "Uncommitted changes") {
			t.Errorf("the dirty tree went unmentioned: %s", stderr)
		}
	}
}

// A detached working copy is checked without naming a branch.
func TestSecurityCheckOnADetachedHead(t *testing.T) {
	root := anEnvironmentCockpit(t)
	standingIn(t, "/projects/upkeepsec-x-d11/module", nil)

	_, stdout, _ := runSecurity(t, &securityEngine{}, false, "security:check", "--cockpit", root)
	if !strings.Contains(stdout, "Checked the security checkout on core 11.") {
		t.Errorf("stdout %q", stdout)
	}
}

// Outside a checkout it says where to stand; other failures are reported.
func TestSecurityCheckReportsWhatStoppedIt(t *testing.T) {
	root := anEnvironmentCockpit(t)
	standingIn(t, "/somewhere", nil)

	for engine, want := range map[*securityEngine]string{
		{reuseErr: adapter.ErrNotInSecurityCheckout}: "not inside one",
		{reuseErr: errors.New("needs rebuilding")}:   "needs rebuilding",
		{runErr: errors.New("engine gone")}:          "engine gone",
	} {
		code, _, stderr := runSecurity(t, engine, false, "security:check", "--cockpit", root)
		if code != workflow.Infrastructure || !strings.Contains(stderr, want) {
			t.Errorf("exit %d, want %q: %s", code, want, stderr)
		}
	}

	standingIn(t, "", errors.New("getwd failed"))
	code, _, stderr := runSecurity(t, &securityEngine{}, false, "security:check", "--cockpit", root)
	if code != workflow.Infrastructure || !strings.Contains(stderr, "getwd failed") {
		t.Errorf("exit %d: %s", code, stderr)
	}

	code, _, _ = runSecurity(t, &securityEngine{}, false,
		"security:check", "--cockpit", root, "--projects-root", "/elsewhere")
	if code != workflow.Infrastructure {
		t.Errorf("projects root outside home: exit %d", code)
	}
}

// Removal names what went, says so when there was nothing, and reports a
// refusal after naming what it had already removed.
func TestSecurityRemove(t *testing.T) {
	root := anEnvironmentCockpit(t)

	engine := &securityEngine{removed: []string{"upkeepsec-a-d10", "upkeepsec-a-d11"}}
	code, stdout, stderr := runSecurity(t, engine, false, "security:remove", aForkPage, "--cockpit", root)
	if code != workflow.OK || stdout != "Removed upkeepsec-a-d10.\nRemoved upkeepsec-a-d11.\n" {
		t.Errorf("exit %d, stdout %q: %s", code, stdout, stderr)
	}
	if engine.removeFork.Path != "security/1234567-pathauto-security" {
		t.Errorf("removed fork %+v", engine.removeFork)
	}

	code, stdout, _ = runSecurity(t, &securityEngine{}, false, "security:remove", aForkPage, "--cockpit", root)
	if code != workflow.OK || !strings.Contains(stdout, "nothing to remove") {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}

	engine = &securityEngine{removed: []string{"upkeepsec-a-d10"}, removeErr: errors.New("has local work")}
	code, stdout, stderr = runSecurity(t, engine, false, "security:remove", aForkPage, "--cockpit", root)
	if code != workflow.Infrastructure || stdout != "Removed upkeepsec-a-d10.\n" ||
		!strings.Contains(stderr, "has local work") {
		t.Errorf("exit %d, stdout %q: %s", code, stdout, stderr)
	}

	code, _, stderr = runSecurity(t, &securityEngine{}, false, "security:remove", "https://example.com/x")
	if code != workflow.Infrastructure || !strings.Contains(stderr, "not a private security fork") {
		t.Errorf("exit %d: %s", code, stderr)
	}

	code, _, _ = runSecurity(t, &securityEngine{}, false,
		"security:remove", aForkPage, "--cockpit", root, "--projects-root", "/elsewhere")
	if code != workflow.Infrastructure {
		t.Errorf("projects root outside home: exit %d", code)
	}
}

// None of the three acts in public, so none is behind the private-fork guard:
// security:check is exactly what somebody standing in a fork should run.
func TestTheSecurityCommandsAreNotOutward(t *testing.T) {
	for _, cmd := range allCommands(NewRootFor(noVolumes{}, noSizer)) {
		if strings.HasPrefix(cmd.Name(), "security:") && outward(cmd) {
			t.Errorf("%s is guarded as outward", cmd.Name())
		}
	}
}

// brokenEngines is a factory that cannot build an engine.
type brokenEngines struct{ *fakeFactory }

func (brokenEngines) Build(
	*cockpit.Cockpit, string, adapter.Log, func(string), func(),
) (adapter.Engine, error) {
	return nil, errors.New("no engine here")
}

// An engine that cannot be built, or a cockpit that cannot be resolved, stops
// each command before it does anything.
func TestTheSecurityCommandsStopWithoutAnEngineOrACockpit(t *testing.T) {
	root := anEnvironmentCockpit(t)
	standingIn(t, "/projects/upkeepsec-x-d11/module", nil)

	for _, args := range [][]string{
		{"security:checkout", aForkPage},
		{"security:check"},
		{"security:remove", aForkPage},
	} {
		tree := NewRoot(Surface{
			Engines: brokenEngines{&fakeFactory{}}, Clients: noClients{}, Issues: noIssues{}, Volumes: noVolumes{},
			Sizer: noSizer, Browser: cli.NoBrowser{},
			Prompts: func(*cobra.Command) cli.Prompt { return scriptedPrompt{interactive: true} },
		})
		code, _, stderr := invokeWith(t, tree, append(args, "--cockpit", root)...)
		if code != workflow.Infrastructure || !strings.Contains(stderr, "no engine here") {
			t.Errorf("%v: exit %d: %s", args, code, stderr)
		}

		code, _, stderr = runSecurity(t, &securityEngine{}, true, append(args, "--cockpit", "")...)
		if code != workflow.Infrastructure {
			t.Errorf("%v with no cockpit: exit %d: %s", args, code, stderr)
		}
	}
}
