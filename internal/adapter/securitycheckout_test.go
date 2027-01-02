package adapter

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/security"
)

// aSecurityFork is a stand-in: no real fork has this number.
var aSecurityFork = security.Fork{Path: "security/1234567-pathauto-security", Issue: "1234567", Module: "pathauto"}

// aForkEnvironmentName is the project name aSecurityFork gets on core 11.
func aForkEnvironmentName(t *testing.T) string {
	t.Helper()

	name, err := SecurityProjectName(aSecurityFork, "11")
	if err != nil {
		t.Fatalf("name: %v", err)
	}

	return name
}

// interactiveClone stands in for the clone a person types a token into, and
// records what it was asked to run.
type interactiveClone struct {
	ran  [][]string
	code int
	err  error
}

func (c *interactiveClone) run(command []string, _ string, _ io.Reader, _, _ io.Writer) (*int, error) {
	c.ran = append(c.ran, command)
	if c.err != nil {
		return nil, c.err
	}
	if c.code == 0 {
		dest := command[len(command)-1]
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return nil, err
		}
	}

	return &c.code, nil
}

// The name is a hash: it says neither the module nor the issue, and it is not
// the shape prune attributes to a module.
func TestASecurityCheckoutsNameSaysNothing(t *testing.T) {
	name := aForkEnvironmentName(t)

	if strings.Contains(name, "pathauto") || strings.Contains(name, "1234567") {
		t.Errorf("the name gives the fork away: %q", name)
	}
	if !securityProjectName.MatchString(name) || !strings.HasSuffix(name, "-d11") {
		t.Errorf("name %q", name)
	}
	if strings.HasPrefix(name, "upkeep-") {
		t.Errorf("%q has the shape prune reads as upkeep-<module>-d<core>", name)
	}
	if _, err := SecurityProjectName(aSecurityFork, "eleven"); err == nil {
		t.Error("a core that is not a major version was accepted")
	}
}

// Provisioning clones the fork at the terminal with credential helpers
// emptied for the clone and in the new repository, then adds the public
// project as a remote nothing can push to.
func TestASecurityCheckoutClonesTheForkWithNothingStoringTheToken(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	projectPath := filepath.Join(root, aForkEnvironmentName(t))
	aSuccessfulProvision(t, runner, projectPath)
	clone := &interactiveClone{}
	engine.interactive = clone.run

	environment, err := engine.EnsureSecurityEnv(pathauto, aSecurityFork, "11")
	if err != nil {
		t.Fatalf("ensure: %v\n%s", err, runner.transcript())
	}

	if runner.didRun("git clone") {
		t.Errorf("the public project was cloned instead:\n%s", runner.transcript())
	}
	want := "git -c credential.helper= clone -c credential.helper= " +
		"https://git.drupalcode.org/security/1234567-pathauto-security.git " + moduleWorkingCopy(projectPath)
	if len(clone.ran) != 1 || strings.Join(clone.ran[0], " ") != want {
		t.Errorf("clone ran %q, want %q", clone.ran, want)
	}
	if !runner.didRun("remote add "+PublicRemote, HTTPSURL(pathauto.Project)) {
		t.Errorf("no public remote:\n%s", runner.transcript())
	}
	if !runner.didRun("remote set-url --push " + PublicRemote + " " + NoPushURL) {
		t.Errorf("the public remote can be pushed to:\n%s", runner.transcript())
	}
	if environment.ProjectPath != projectPath || environment.ProjectName != aForkEnvironmentName(t) {
		t.Errorf("environment %+v", environment)
	}
	if environment.WorkingCopyPath() != moduleWorkingCopy(projectPath) {
		t.Errorf("working copy %q", environment.WorkingCopyPath())
	}
}

// A clone that fails or never starts stops the provision and says what the
// token needs, and the half-built environment is torn down.
func TestAFailedForkCloneStopsTheProvision(t *testing.T) {
	for name, clone := range map[string]*interactiveClone{
		"refused":       {code: 128},
		"never started": {err: errors.New("no git")},
	} {
		t.Run(name, func(t *testing.T) {
			root, engine, runner := aProjectsRoot(t, "11")
			projectPath := filepath.Join(root, aForkEnvironmentName(t))
			aSuccessfulProvision(t, runner, projectPath)
			engine.interactive = clone.run

			_, err := engine.EnsureSecurityEnv(pathauto, aSecurityFork, "11")
			if err == nil || !strings.Contains(err.Error(), "Code: Download") {
				t.Fatalf("err %v", err)
			}
			if strings.Contains(err.Error(), "1234567") {
				t.Errorf("the refusal names the issue: %v", err)
			}
			if runner.didRun("ddev config") {
				t.Errorf("provisioning went on without a working copy:\n%s", runner.transcript())
			}
		})
	}
}

// Adding the public remote can fail too, and that stops the provision.
func TestAPublicRemoteThatCannotBeAddedStopsTheProvision(t *testing.T) {
	for _, step := range []string{"remote add", "remote set-url"} {
		t.Run(step, func(t *testing.T) {
			root, engine, runner := aProjectsRoot(t, "11")
			aSuccessfulProvision(t, runner, filepath.Join(root, aForkEnvironmentName(t)))
			runner.fails(step)
			engine.interactive = (&interactiveClone{}).run

			if _, err := engine.EnsureSecurityEnv(pathauto, aSecurityFork, "11"); err == nil {
				t.Fatal("provisioned without the no-push public remote")
			}
		})
	}
}

// The module the fork is for is the module the environment is built for.
func TestASecurityCheckoutRefusesAModuleTheForkIsNotFor(t *testing.T) {
	_, engine, runner := aProjectsRoot(t, "11")

	_, err := engine.EnsureSecurityEnv(cockpit.Module{Name: "token", Project: "token"}, aSecurityFork, "11")
	if err == nil || len(runner.ran) != 0 {
		t.Fatalf("err %v, ran:\n%s", err, runner.transcript())
	}
	if _, err := engine.EnsureSecurityEnv(pathauto, aSecurityFork, "x"); err == nil {
		t.Error("a core that is not a major version was accepted")
	}
}

// existingSecurityCheckout is a provisioned security checkout on disk.
func existingSecurityCheckout(t *testing.T, root string, meta EnvironmentMeta) string {
	t.Helper()

	projectPath := filepath.Join(root, aForkEnvironmentName(t))
	if err := os.MkdirAll(moduleWorkingCopy(projectPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := meta.WriteTo(projectPath); err != nil {
		t.Fatalf("write: %v", err)
	}

	return projectPath
}

// From inside a healthy checkout, it is started and handed back.
func TestReusingTheSecurityCheckoutYouAreIn(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	projectPath := existingSecurityCheckout(t, root, aCurrentMeta())
	runner.answer("describe", describeJSON("running", projectPath, "https://x.ddev.site"))

	for _, dir := range []string{projectPath, filepath.Join(moduleWorkingCopy(projectPath), "src")} {
		environment, err := engine.ReuseSecurityEnv(dir)
		if err != nil {
			t.Fatalf("reuse from %s: %v\n%s", dir, err, runner.transcript())
		}
		if !environment.Reused || environment.ModuleName != "pathauto" || environment.CoreMajor != "11" ||
			environment.ProjectPath != projectPath {
			t.Errorf("environment %+v", environment)
		}
	}
	if runner.didRun("cp -a") || runner.didRun("ddev delete") {
		t.Errorf("a healthy checkout was rebuilt:\n%s", runner.transcript())
	}
}

// A projects root reached through a symlink still contains what is in it.
func TestReusingThroughASymlinkedProjectsRoot(t *testing.T) {
	real, engine, runner := aProjectsRoot(t, "11")
	projectPath := existingSecurityCheckout(t, real, aCurrentMeta())
	runner.answer("describe", describeJSON("running", projectPath, "https://x.ddev.site"))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	engine.projectsRoot = link

	if _, err := engine.ReuseSecurityEnv(filepath.Join(real, aForkEnvironmentName(t), "module")); err != nil {
		t.Errorf("reuse: %v", err)
	}
}

// Anywhere else is not a security checkout: outside the projects root, the
// root itself, or an ordinary environment.
func TestReusingFromOutsideASecurityCheckout(t *testing.T) {
	root, engine, _ := aProjectsRoot(t, "11")
	ordinary := existingEnvironment(t, root, aCurrentMeta())

	for _, dir := range []string{
		t.TempDir(), root, ordinary, filepath.Join(ordinary, "module"), "relative/path",
		filepath.Join(root, aForkEnvironmentName(t)+".bak"),
	} {
		if _, err := engine.ReuseSecurityEnv(dir); !errors.Is(err, ErrNotInSecurityCheckout) {
			t.Errorf("%s: err %v", dir, err)
		}
	}
}

// A checkout that did not finish, or whose marker cannot be read, is not
// reused, and nothing is rebuilt.
func TestAnUnfinishedSecurityCheckoutIsNotReused(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	projectPath := filepath.Join(root, aForkEnvironmentName(t))
	if err := os.MkdirAll(projectPath, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if _, err := engine.ReuseSecurityEnv(projectPath); err == nil ||
		!strings.Contains(err.Error(), "did not finish") {
		t.Errorf("err %v", err)
	}

	if err := os.WriteFile(EnvMetaPath(projectPath), []byte("- a list"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := engine.ReuseSecurityEnv(projectPath); err == nil ||
		!strings.Contains(err.Error(), "unreadable") {
		t.Errorf("err %v", err)
	}
	if len(runner.ran) != 0 {
		t.Errorf("ran:\n%s", runner.transcript())
	}
}

// A stale checkout is a refusal naming the command that rebuilds it: that
// clones the fork again, which needs a person to type the token.
func TestAStaleSecurityCheckoutIsARefusalNotARebuild(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	meta := aCurrentMeta()
	meta.SeedCoreVersion = "11.3.0"
	projectPath := existingSecurityCheckout(t, root, meta)
	runner.answer("describe", describeJSON("running", projectPath, "https://x.ddev.site"))

	_, err := engine.ReuseSecurityEnv(projectPath)
	if err == nil || !strings.Contains(err.Error(), "security:checkout") ||
		!strings.Contains(err.Error(), "--version=11") || !strings.Contains(err.Error(), "Seed skew") {
		t.Fatalf("err %v", err)
	}
	if runner.didRun("ddev delete") || runner.didRun("cp -a") {
		t.Errorf("a stale checkout was rebuilt:\n%s", runner.transcript())
	}
}

// A core with no base artifacts is reported as such.
func TestReusingASecurityCheckoutWithoutArtifactsForItsCore(t *testing.T) {
	root, engine, _ := aProjectsRoot(t, "11")
	meta := aCurrentMeta()
	meta.CoreMajor = "10"
	projectPath := existingSecurityCheckout(t, root, meta)

	if _, err := engine.ReuseSecurityEnv(projectPath); err == nil {
		t.Error("reused a checkout for a core with no base artifacts")
	}
}

// Removal takes every core's checkout of that fork and nothing else.
func TestRemovingAForksSecurityCheckouts(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	other := security.Fork{Path: "security/7654321-token-security", Issue: "7654321", Module: "token"}
	var keep []string
	for _, fork := range []security.Fork{aSecurityFork, other} {
		for _, core := range []string{"10", "11"} {
			name, _ := SecurityProjectName(fork, core)
			if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if fork == other {
				keep = append(keep, name)
			}
		}
	}
	ordinary := existingEnvironment(t, root, aCurrentMeta())
	stray, _ := SecurityProjectName(aSecurityFork, "11")
	stray += ".bak"
	if err := os.MkdirAll(filepath.Join(root, stray), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	keep = append(keep, stray)
	runner.does("ddev delete", func() {})

	removed, err := engine.RemoveSecurityEnvs(aSecurityFork)
	if err != nil {
		t.Fatalf("remove: %v\n%s", err, runner.transcript())
	}
	want10, _ := SecurityProjectName(aSecurityFork, "10")
	want11, _ := SecurityProjectName(aSecurityFork, "11")
	if strings.Join(removed, ",") != want10+","+want11 {
		t.Errorf("removed %q", removed)
	}
	for _, name := range append(keep, filepath.Base(ordinary)) {
		if runner.didRun(name) {
			t.Errorf("%s was touched:\n%s", name, runner.transcript())
		}
	}
}

// A checkout holding local work is refused, and what was removed before it is
// still reported.
func TestRemovingStopsAtACheckoutHoldingLocalWork(t *testing.T) {
	root, engine, runner := aProjectsRoot(t, "11")
	for _, core := range []string{"10", "11"} {
		name, _ := SecurityProjectName(aSecurityFork, core)
		if err := os.MkdirAll(moduleWorkingCopy(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	dirty, _ := SecurityProjectName(aSecurityFork, "11")
	runner.answer(filepath.Join(root, dirty)+"/module status --porcelain", " M src/Fix.php\n")
	runner.answer("status --porcelain", "").
		answer("symbolic-ref --short HEAD", "2.0.x\n").
		answer("rev-list --count @{upstream}..HEAD", "0\n")

	removed, err := engine.RemoveSecurityEnvs(aSecurityFork)
	if err == nil || !strings.Contains(err.Error(), "local work") {
		t.Fatalf("err %v\n%s", err, runner.transcript())
	}
	if len(removed) != 1 || !strings.HasSuffix(removed[0], "-d10") {
		t.Errorf("removed %q", removed)
	}
}

// No projects root yet means nothing to remove; an unreadable one is an error.
func TestRemovingWithNoProjectsRoot(t *testing.T) {
	_, engine, _ := aProjectsRoot(t, "11")
	if removed, err := engine.RemoveSecurityEnvs(aSecurityFork); err != nil || len(removed) != 0 {
		t.Errorf("removed %q, err %v", removed, err)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	engine.projectsRoot = file
	if _, err := engine.RemoveSecurityEnvs(aSecurityFork); err == nil {
		t.Error("an unreadable projects root read as empty")
	}
}

// The git state of an environment's working copy is read from the copy.
func TestInspectingAnEnvironmentsWorkingCopy(t *testing.T) {
	_, engine, runner := aProjectsRoot(t, "11")
	runner.answer("symbolic-ref --short HEAD", "fix\n")

	status := engine.InspectEnvironment(Environment{ProjectPath: "/p"})
	if status.CurrentBranch != "fix" || !runner.didRun("git -C /p/module") {
		t.Errorf("status %+v\n%s", status, runner.transcript())
	}
}
