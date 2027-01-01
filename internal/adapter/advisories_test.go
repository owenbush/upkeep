package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/check"
	"github.com/owenbush/upkeep/internal/cockpit"
)

var html5Ignore = cockpit.AdvisoryIgnore{
	Package: "masterminds/html5", Constraint: "<2.13.1", Reason: "Core 11.5.1 pins ~2.12.0",
}

const html5Policy = `{"masterminds/html5":{"constraint":"<2.13.1","reason":"Core 11.5.1 pins ~2.12.0"}}`

// withSiteManifest gives the environment a composer.json.
func withSiteManifest(t *testing.T, environment Environment, manifest string) Environment {
	t.Helper()

	return withProjectFile(t, environment, "composer.json", manifest)
}

func loggingEngine(runner *recordingRunner, ignores ...cockpit.AdvisoryIgnore) (*DdevContrib, *[]string) {
	logged := []string{}
	engine := NewDdevContrib(nil, "/projects", runner, func(line string) { logged = append(logged, line) })

	return engine.WithAdvisoryIgnores(ignores), &logged
}

// The cockpit's ignores are written as Composer's policy, whole, and said
// with every package, its versions and its reason — once, however many
// requires follow.
func TestTheCockpitsIgnoresAreWrittenAndSaid(t *testing.T) {
	environment := withSiteManifest(t, anEnvironment(t), `{"require":{}}`)
	runner := newRunner()
	engine, logged := loggingEngine(runner, html5Ignore, cockpit.AdvisoryIgnore{Package: "acme/*", Reason: "Ours"})

	engine.applyAdvisoryIgnores(environment.ProjectPath)
	engine.applyAdvisoryIgnores(environment.ProjectPath)

	want := `ddev exec --raw composer config --json policy.advisories.ignore ` +
		`{"acme/*":{"reason":"Ours"},` + html5Policy[1:]
	if !runner.didRun(want) {
		t.Errorf("want %s:\n%s", want, runner.transcript())
	}
	said := strings.Join(*logged, "\n")
	for _, expected := range []string{
		"Proceeding past security advisories",
		"masterminds/html5 (<2.13.1): Core 11.5.1 pins ~2.12.0",
		"acme/* (all versions): Ours",
	} {
		if !strings.Contains(said, expected) {
			t.Errorf("%q was not said:\n%s", expected, said)
		}
	}
	if strings.Count(said, "Proceeding past") != 1 {
		t.Errorf("said more than once:\n%s", said)
	}
}

// An environment already holding exactly the cockpit's ignores costs no
// container round trip.
func TestIgnoresAlreadyInPlaceAreNotRewritten(t *testing.T) {
	environment := withSiteManifest(t, anEnvironment(t),
		`{"config":{"policy":{"advisories":{"ignore":`+html5Policy+`}}}}`)
	runner := newRunner()
	engine, _ := loggingEngine(runner, html5Ignore)

	engine.applyAdvisoryIgnores(environment.ProjectPath)

	if len(runner.ran) != 0 {
		t.Errorf("ran:\n%s", runner.transcript())
	}
}

// What the environment holds is brought into line: a changed reason is
// rewritten, an entry the cockpit no longer has is removed, and an
// environment with none and a cockpit with none is left alone.
func TestTheEnvironmentFollowsTheCockpit(t *testing.T) {
	held := `{"config":{"policy":{"advisories":{"ignore":` + html5Policy + `}}}}`
	for name, tc := range map[string]struct {
		manifest string
		ignores  []cockpit.AdvisoryIgnore
		want     string
	}{
		"changed reason": {held, []cockpit.AdvisoryIgnore{{Package: "masterminds/html5", Reason: "new"}},
			`policy.advisories.ignore {"masterminds/html5":{"reason":"new"}}`},
		"removed from the cockpit":    {held, nil, "composer config --unset policy.advisories.ignore"},
		"a shape upkeep didn't write": {`{"config":{"policy":{"advisories":{"ignore":["a/b"]}}}}`, nil, "--unset"},
		"no manifest":                 {"", []cockpit.AdvisoryIgnore{html5Ignore}, "--json policy.advisories.ignore"},
		"unreadable manifest":         {"{nope", []cockpit.AdvisoryIgnore{html5Ignore}, "--json policy.advisories.ignore"},
		"policy turned off":           {`{"config":{"policy":false}}`, []cockpit.AdvisoryIgnore{html5Ignore}, "--json"},
	} {
		t.Run(name, func(t *testing.T) {
			environment := anEnvironment(t)
			if tc.manifest != "" {
				environment = withSiteManifest(t, environment, tc.manifest)
			}
			runner := newRunner()
			engine, _ := loggingEngine(runner, tc.ignores...)

			engine.applyAdvisoryIgnores(environment.ProjectPath)

			if !runner.didRun(tc.want) {
				t.Errorf("want %q:\n%s", tc.want, runner.transcript())
			}
		})
	}

	environment := withSiteManifest(t, anEnvironment(t), `{"require":{}}`)
	runner := newRunner()
	engine, logged := loggingEngine(runner)
	engine.applyAdvisoryIgnores(environment.ProjectPath)
	if len(runner.ran) != 0 || len(*logged) != 0 {
		t.Errorf("nothing to apply, yet ran %q and said %q", runner.ran, *logged)
	}
}

// A Composer that will not take the setting is a warning naming the version
// it needs, and the require still runs.
func TestAComposerThatWillNotTakeTheSettingIsAWarning(t *testing.T) {
	environment := withSiteManifest(t, withToolchain(t, anEnvironment(t)), `{"require":{}}`)
	runner := newRunner().fails("policy.advisories.ignore")
	engine, logged := loggingEngine(runner, html5Ignore)

	engine.applyAdvisoryIgnores(environment.ProjectPath)

	if said := strings.Join(*logged, "\n"); !strings.Contains(said, "need Composer 2.11 or later") {
		t.Errorf("no warning:\n%s", said)
	}
}

// Every composer require upkeep runs in an environment is preceded by the
// ignores: the check toolchain, the module's dev dependencies, its runtime
// dependencies, upgrade_status.
func TestTheIgnoresPrecedeEveryRequire(t *testing.T) {
	layout := artifactsFor(t, "11", "11.5.1")
	environment := withSiteManifest(t, anEnvironment(t), `{"require":{}}`)
	moduleComposer := filepath.Join(environment.ProjectPath, moduleDir, "composer.json")
	if err := os.WriteFile(moduleComposer,
		[]byte(`{"require":{"drupal/token":"^1"},"require-dev":{"drupal/ctools":"^4"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := newRunner().answer("upgrade-status:analyze", "No problems found.\n")
	engine := NewDdevContrib(layout, "/projects", runner, nil).WithAdvisoryIgnores([]cockpit.AdvisoryIgnore{html5Ignore})

	if _, err := engine.RunChecks(environment, []check.Type{check.PhpStan, check.Deprecation}); err != nil {
		t.Fatalf("checks: %v", err)
	}
	if err := engine.syncModuleDependencies(environment.ProjectPath, environment.ModuleName); err != nil {
		t.Fatalf("sync: %v", err)
	}

	for _, require := range []string{
		"composer require --dev --with-all-dependencies --no-interaction drupal/core-dev",
		"composer require --dev --with-all-dependencies --no-interaction drupal/ctools",
		"composer require --dev --no-interaction drupal/upgrade_status",
		"composer require drupal/token",
	} {
		at := runner.indexOfCommand(require)
		if at < 0 {
			t.Errorf("%q never ran:\n%s", require, runner.transcript())

			continue
		}
		if at == 0 || !strings.Contains(runner.ran[at-1], "policy.advisories.ignore") &&
			!strings.Contains(strings.Join(runner.ran[:at], "\n"), "policy.advisories.ignore") {
			t.Errorf("%q was not preceded by the ignores:\n%s", require, runner.transcript())
		}
	}
}

// The factory hands the engine the cockpit's ignores, and none when the
// registry cannot be read.
func TestTheFactoryReadsTheCockpitsIgnores(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	where := aCockpitAt(t, filepath.Join(home, "cockpit"))
	if err := os.MkdirAll(where.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	projects := filepath.Join(home, "projects")
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}

	build := func() *DdevContrib {
		t.Helper()
		engine, err := NewDdevContribFactory(nil).Build(where, projects, nil, nil, nil)
		if err != nil {
			t.Fatalf("build: %v", err)
		}

		return engine.(*DdevContrib)
	}

	if ignores := build().advisories; len(ignores) != 0 {
		t.Errorf("no registry, yet %+v", ignores)
	}

	registry := "modules:\nadvisories:\n  ignore:\n    masterminds/html5:\n      constraint: \"<2.13.1\"\n" +
		"      reason: Core 11.5.1 pins ~2.12.0\n"
	if err := os.WriteFile(where.RegistryPath(), []byte(registry), 0o644); err != nil {
		t.Fatal(err)
	}
	if ignores := build().advisories; len(ignores) != 1 || ignores[0] != html5Ignore {
		t.Errorf("got %+v", ignores)
	}
}
