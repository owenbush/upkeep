package command

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/baseartifact"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/maintenance"
	"github.com/owenbush/upkeep/internal/workflow"
)

// invoke runs the whole command tree the way the binary does, and reports what
// the process would have exited with.
func invoke(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	return invokeWith(t, NewRootFor(noVolumes{}, noSizer), args...)
}

// invokeWith runs a given tree, for the commands whose behaviour depends on
// what they were wired to.
func invokeWith(t *testing.T, root *cobra.Command, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(errOut)
	// Stdin is set explicitly, and to something that is not a terminal.
	//
	// Left unset it is os.Stdin, which makes the outward-write gate open when
	// the suite is run from a shell and closed when CI runs it — a test whose
	// answer depends on where it ran, which is the one thing a gate's tests
	// must not be. A command that is meant to get through the gate says so
	// with --yes, as a caller would.
	root.SetIn(&bytes.Buffer{})
	root.SetArgs(args)

	code = cli.Execute(root, errOut)

	return code, out.String(), errOut.String()
}

// NewRootFor is the command tree with a stubbed engine factory, for the
// commands that do not need one.
func NewRootFor(volumes Volumes, sizer maintenance.Sizer) *cobra.Command {
	return NewRoot(Surface{
		Engines: adapter.NewDdevContribFactory(nil), Clients: noClients{}, Issues: noIssues{},
		Prompts: noPrompts, Volumes: volumes, Sizer: sizer, Browser: cli.NoBrowser{},
	})
}

// noIssues stands in for drupal.org where a command under test never reaches
// it, or has no issues to find.
type noIssues struct{ warnings []string }

func (n noIssues) Issues() IssueSource { return noIssues{} }

func (n noIssues) Warnings() []string { return n.warnings }

func (noIssues) ProjectIssues(string, []drupal.IssueStatus) []drupal.Issue { return nil }

func (noIssues) Issue(string, int) (drupal.Issue, bool) { return drupal.Issue{}, false }

func (noIssues) User(int) (drupal.User, bool) { return drupal.User{}, false }

func (noIssues) ProjectNid(string) (int, bool) { return 0, false }

func (noIssues) IssuesOnGitLab(string) (bool, bool) { return false, false }

func (noIssues) IssueComments(string, int) ([]drupal.IssueComment, bool) { return nil, false }

// noPrompts stands in where a command under test never reaches a prompt. It
// reports itself non-interactive, which is the answer that does nothing.
func noPrompts(*cobra.Command) cli.Prompt { return scriptedPrompt{} }

// scriptedPrompt answers from a list, and reports what it was asked.
type scriptedPrompt struct {
	interactive bool
	answers     []string
	asked       *[]string
	at          *int
	// before runs just before the answer is given, which is the one moment
	// between a row being classified and its freshness being re-checked — so
	// it is where a test stages something changing underneath a run.
	before func()
}

func (p scriptedPrompt) Interactive() bool { return p.interactive }

// ChooseMany answers from the same list, matched against what is offered, so
// one script drives both kinds of question.
func (p scriptedPrompt) ChooseMany(question string, options []string) []string {
	if p.asked != nil {
		*p.asked = append(*p.asked, question)
	}
	if p.at == nil {
		return nil
	}

	chosen := []string{}
	for _, option := range options {
		for _, answer := range p.answers {
			if answer == option {
				chosen = append(chosen, option)
			}
		}
	}
	*p.at = len(p.answers)

	return chosen
}

func (p scriptedPrompt) Choose(question string, _ []string) string {
	if p.asked != nil {
		*p.asked = append(*p.asked, question)
	}
	if p.before != nil {
		p.before()
	}
	if p.at == nil || *p.at >= len(p.answers) {
		return "skip"
	}
	answer := p.answers[*p.at]
	*p.at++

	return answer
}

// noClients stands in for the GitLab client source where a command under test
// never reaches one.
type noClients struct{}

// A client pointed at a port nothing listens on, so a command that reaches for
// GitLab when it should not fails immediately and loudly rather than going to
// the real drupalcode.org — which a test must never do, and which showed up
// here as a suite that took seven seconds.
func (noClients) ReadOnly(gitlab.Report) *gitlab.Client {
	return gitlab.NewClient(nil, "", unreachableAPI, unreachableAPI)
}

// unreachableAPI refuses a connection at once.
const unreachableAPI = "http://127.0.0.1:1"

func (noClients) Authenticated(gitlab.Report) (*gitlab.Client, error) {
	return nil, errors.New("no GitLab token is configured")
}

// A fresh cockpit is every directory the tool reads from plus a registry that
// shows the shape of an entry.
func TestInitScaffoldsAWholeCockpit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cockpit")

	code, stdout, _ := invoke(t, "init", root)
	if code != workflow.OK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout, root) {
		t.Errorf("it did not say where: %q", stdout)
	}

	where, err := cockpit.New(root)
	if err != nil {
		t.Fatalf("cockpit: %v", err)
	}
	for _, path := range []string{
		where.RegistryPath(),
		where.BaseArtifactsPath(), where.FixturesPath(), where.ProjectsPath(),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was not created", path)
		}
	}

	// The registry is immediately loadable, and shows what an entry looks
	// like: the first thing anyone does next is add one.
	registry, err := os.ReadFile(where.RegistryPath())
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(registry), "core_versions") {
		t.Errorf("the template shows no entry shape:\n%s", registry)
	}
	if _, err := cli.Modules(where); err != nil {
		t.Errorf("a freshly created registry does not load: %v", err)
	}

	// The three directories are empty by design, and git does not track empty
	// directories — so a cockpit kept in version control would lose them.
	for _, dir := range []string{
		where.BaseArtifactsPath(), where.FixturesPath(), where.ProjectsPath(),
	} {
		if _, err := os.Stat(filepath.Join(dir, ".gitkeep")); err != nil {
			t.Errorf("%s would not survive a commit", dir)
		}
	}
}

// Scaffolding over an existing cockpit would replace the registry, which is
// the one file nobody can reconstruct.
func TestInitRefusesOverAnExistingCockpit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cockpit")
	if code, _, _ := invoke(t, "init", root); code != workflow.OK {
		t.Fatalf("exit %d", code)
	}

	where, _ := cockpit.New(root)
	if err := os.WriteFile(where.RegistryPath(), []byte("modules:\n  token:\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	code, _, stderr := invoke(t, "init", root)
	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stderr, "already exists") {
		t.Errorf("stderr: %q", stderr)
	}

	// And the registry is exactly as it was.
	contents, err := os.ReadFile(where.RegistryPath())
	if err != nil || !strings.Contains(string(contents), "token") {
		t.Errorf("the existing registry was replaced: %q (%v)", contents, err)
	}
}

// A directory named registry.yml is not a cockpit, and claiming it is would
// send somebody looking for one.
func TestADirectoryNamedLikeARegistryIsNotACockpit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cockpit")
	if err := os.MkdirAll(filepath.Join(root, cockpit.RegistryFilename), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	code, _, stderr := invoke(t, "init", root)
	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	if strings.Contains(stderr, "already exists") {
		t.Errorf("a directory was reported as an existing cockpit: %q", stderr)
	}
	if !strings.Contains(stderr, cockpit.RegistryFilename) {
		t.Errorf("the refusal does not name the path in the way: %q", stderr)
	}
}

// The listing, and the empty case — which names the command that registers a
// module rather than the file it would be typed into.
func TestModulesListsTheRegistryAndNamesTheCommandThatFillsIt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cockpit")
	if code, _, _ := invoke(t, "init", root); code != workflow.OK {
		t.Fatalf("exit %d", code)
	}

	code, stdout, _ := invoke(t, "modules", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(stdout, "upkeep modules:add") {
		t.Errorf("an empty registry did not name the command that fills it: %q", stdout)
	}
	// And not the path: modules:add is what knows how to find what you
	// maintain, and it reports a missing credential properly.
	if strings.Contains(stdout, cockpit.RegistryFilename) {
		t.Errorf("an empty registry sent somebody to edit a file: %q", stdout)
	}

	where, _ := cockpit.New(root)
	registry := "modules:\n" +
		"  token:\n    project: project/token\n    core_versions: [\"10\", \"11\"]\n" +
		"  pathauto:\n    project: project/pathauto\n    core_versions: [\"11\"]\n"
	if err := os.WriteFile(where.RegistryPath(), []byte(registry), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	code, stdout, _ = invoke(t, "modules", "--cockpit="+root)
	if code != workflow.OK {
		t.Fatalf("exit %d", code)
	}
	for _, expected := range []string{"pathauto", "project/pathauto", "10, 11", "token"} {
		if !strings.Contains(stdout, expected) {
			t.Errorf("the listing is missing %q:\n%s", expected, stdout)
		}
	}
	// Name order, so two runs agree with each other.
	if strings.Index(stdout, "pathauto") > strings.Index(stdout, "token") {
		t.Errorf("the listing is unordered:\n%s", stdout)
	}
}

// Issue #77: run from inside a working copy under <cockpit>/projects, a
// command finds the cockpit above it with no --cockpit and no environment.
func TestACommandRunFromInsideTheCockpitFindsIt(t *testing.T) {
	t.Setenv(cockpit.EnvVar, "")
	root := filepath.Join(t.TempDir(), "cockpit")
	if code, _, _ := invoke(t, "init", root); code != workflow.OK {
		t.Fatalf("exit %d", code)
	}
	registry := "modules:\n  token:\n    project: project/token\n    core_versions: [\"11\"]\n"
	if err := os.WriteFile(filepath.Join(root, cockpit.RegistryFilename), []byte(registry), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	workingCopy := filepath.Join(root, cockpit.ProjectsDir, "token-d11", "web", "modules", "contrib", "token")
	if err := os.MkdirAll(workingCopy, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(workingCopy)

	code, stdout, stderr := invoke(t, "modules")
	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if !strings.Contains(stdout, "project/token") {
		t.Errorf("the cockpit above the working copy was not the one read:\n%s", stdout)
	}
}

// With no cockpit anywhere above, the exit 2 says how to name one.
func TestACommandRunOutsideAnyCockpitSaysHowToNameOne(t *testing.T) {
	t.Setenv(cockpit.EnvVar, "")
	t.Chdir(t.TempDir())

	code, _, stderr := invoke(t, "modules")
	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	for _, want := range []string{"any directory above", "--cockpit", cockpit.EnvVar} {
		if !strings.Contains(stderr, want) {
			t.Errorf("the refusal does not say %q: %q", want, stderr)
		}
	}
}

// init creates a cockpit where it is told, and never walks up: run inside an
// existing cockpit it scaffolds a new one in the working directory rather
// than reporting the one above as already there.
func TestInitDoesNotWalkUpToAnEnclosingCockpit(t *testing.T) {
	t.Setenv(cockpit.EnvVar, "")
	outer := filepath.Join(t.TempDir(), "cockpit")
	if code, _, _ := invoke(t, "init", outer); code != workflow.OK {
		t.Fatalf("exit %d", code)
	}
	inner := filepath.Join(outer, "nested")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	t.Chdir(inner)

	code, _, stderr := invoke(t, "init")
	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(inner, cockpit.RegistryFilename)); err != nil {
		t.Errorf("init did not scaffold in the working directory: %v", err)
	}
}

// A malformed registry is reported once, by the command that needed it.
func TestAMalformedRegistryIsAnInfrastructureFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(root, cockpit.RegistryFilename), []byte("\tnot: [yaml"), 0o644,
	); err != nil {
		t.Fatalf("write: %v", err)
	}

	code, stdout, stderr := invoke(t, "modules", "--cockpit="+root)
	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	if stdout != "" {
		t.Errorf("a failed command still produced output: %q", stdout)
	}
	if stderr == "" {
		t.Error("it failed silently")
	}
}

// `--version` is the target core selector on the commands that take it, so the
// application version is a command of its own — one spelling cannot mean both.
func TestTheApplicationVersionIsACommandNotAFlag(t *testing.T) {
	code, stdout, _ := invoke(t, "version")
	if code != workflow.OK {
		t.Errorf("exit %d", code)
	}
	if strings.TrimSpace(stdout) != Version {
		t.Errorf("got %q, want %q", stdout, Version)
	}
}

// Shell completion comes for free and upkeep needs it, which is why the CLI
// framework was chosen for it.
func TestCompletionIsGeneratedForEveryShell(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		code, stdout, stderr := invoke(t, "completion", shell)
		if code != workflow.OK {
			t.Errorf("%s: exit %d (%s)", shell, code, stderr)
		}
		if len(stdout) < 100 {
			t.Errorf("%s: produced nothing usable: %q", shell, stdout)
		}
	}
}

// Every command is reachable and describes itself: the command list is the
// first thing anybody reads.
func TestEveryCommandIsDescribed(t *testing.T) {
	root := NewRootFor(noVolumes{}, noSizer)

	for _, command := range root.Commands() {
		if command.Short == "" {
			t.Errorf("%q describes itself as nothing", command.Name())
		}
		if strings.HasSuffix(command.Short, ".") {
			t.Errorf("%q ends its summary with a full stop: %q", command.Name(), command.Short)
		}
	}
}

// Nothing outside the composition root names a concrete engine: every command
// that needs one is handed the factory.
func TestCommandsReceiveTheEngineFactoryRatherThanBuildingOne(t *testing.T) {
	var built []string
	root := NewRoot(Surface{
		Engines: recordingFactory{built: &built}, Clients: noClients{}, Issues: noIssues{},
		Prompts: noPrompts, Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	})

	if root.Use != "upkeep" {
		t.Errorf("root %q", root.Use)
	}
	// Assembling the tree must not build an engine: that resolves a projects
	// root and would refuse before a command that needs no environment ran.
	if len(built) != 0 {
		t.Errorf("building the command tree built an engine: %v", built)
	}
}

// noVolumes stands in for the engine's volume listing: a status run in a test
// has no container runtime and must not need one.
type noVolumes struct{}

func (noVolumes) Volumes() []adapter.ProjectVolume { return nil }

// noSizer measures nothing, so a listing test is about the listing.
func noSizer(string) int64 { return 0 }

// recordingFactory stands in for the engine factory.
type recordingFactory struct{ built *[]string }

func (f recordingFactory) Build(
	where *cockpit.Cockpit, projectsRootOption string,
	stageLog adapter.Log, processLog func(string), onIdle func(),
) (adapter.Engine, error) {
	*f.built = append(*f.built, where.Root)

	return nil, nil
}

func (f recordingFactory) BuildArtifacts(
	where *cockpit.Cockpit, _ string, _ adapter.Log, _ func(string), _ func(),
) *baseartifact.Builder {
	*f.built = append(*f.built, where.Root)

	return nil
}

// writeFile replaces a file's contents.
func writeFile(path, contents string) error {
	return os.WriteFile(path, []byte(contents), 0o644)
}

// Every command that takes a module completes it, and every one that takes
// --version completes that too.
//
// Wired per command rather than centrally, so this is the thing that catches a
// new command forgetting: without completion the machine name is the longest
// and most mistyped part of every invocation.
func TestEverySubjectCommandCompletesItsValues(t *testing.T) {
	root := NewRootFor(noVolumes{}, noSizer)

	// The commands whose first argument is a module.
	subjects := map[string]bool{
		"check": true, "review": true, "dev": true, "env:path": true, "exec": true,
	}

	for _, command := range root.Commands() {
		if !subjects[command.Name()] {
			continue
		}
		if command.ValidArgsFunction == nil {
			t.Errorf("%s does not complete its module argument", command.Name())
		}
		if command.Flags().Lookup("version") == nil {
			continue
		}
		if _, wired := command.GetFlagCompletionFunc("version"); !wired {
			t.Errorf("%s does not complete --version", command.Name())
		}
	}
}

// The glossary completes, because it is data on disk and "what was that word?"
// should be two keystrokes.
func TestExplainCompletesItsTerms(t *testing.T) {
	root := NewRootFor(noVolumes{}, noSizer)

	var explain *cobra.Command
	for _, command := range root.Commands() {
		if command.Name() == "explain" {
			explain = command
		}
	}
	if explain == nil || explain.ValidArgsFunction == nil {
		t.Fatal("explain does not complete its term")
	}

	terms, _ := explain.ValidArgsFunction(explain, nil, "sta")
	if len(terms) == 0 {
		t.Error("no terms completed")
	}
	for _, term := range terms {
		if !strings.HasPrefix(term, "sta") {
			t.Errorf("%q does not match what was typed", term)
		}
	}

	// And a second argument is not a term.
	if extra, _ := explain.ValidArgsFunction(explain, []string{"stale"}, ""); len(extra) != 0 {
		t.Errorf("a second argument completed: %v", extra)
	}
}

// A cockpit that cannot be written is a failure naming the path, not a
// half-scaffolded directory reported as created.
func TestInitReportsADirectoryItCannotWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into every directory regardless of its mode")
	}

	locked := t.TempDir()
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	code, stdout, stderr := invoke(t, "init", filepath.Join(locked, "cockpit"))

	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	if stdout != "" {
		t.Errorf("it reported a cockpit it could not create: %q", stdout)
	}
	if !strings.Contains(stderr, "could not scaffold") {
		t.Errorf("stderr: %q", stderr)
	}
}

// A registry that cannot be written takes the whole scaffold with it: a
// cockpit reported as created but missing its registry is the worst outcome
// here, because the next command then reports a missing registry rather than a
// failed init.
func TestInitFailsWhenTheRegistryCannotBeWritten(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into every directory regardless of its mode")
	}

	root := t.TempDir()
	// A directory where the registry has to go.
	if err := os.MkdirAll(filepath.Join(root, cockpit.RegistryFilename), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	code, stdout, _ := invoke(t, "init", root)

	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
	if strings.Contains(stdout, "Cockpit created") {
		t.Errorf("it reported a cockpit with no registry:\n%s", stdout)
	}
}

// No test may reach the real drupalcode.org.
//
// The fakes here stand in for a network, and one that quietly fell back to the
// default API base would turn every test into a live request: slow, flaky, and
// dependent on somebody else's uptime. It showed up as a suite that took seven
// seconds and is pinned here so it cannot come back.
func TestTheStandInClientsPointAtNothingReal(t *testing.T) {
	client := noClients{}.ReadOnly(func(string) {})
	if client == nil {
		t.Fatal("no client")
	}

	// A request against it fails at once rather than travelling.
	_, failure := client.Project("project/pathauto")
	if failure == nil {
		t.Fatal("the stand-in client reached something")
	}
	if strings.Contains(failure.Message, "drupalcode.org") {
		t.Errorf("a test was about to talk to the real API: %s", failure.Message)
	}
}
