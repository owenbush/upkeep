package adapter

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/owenbush/upkeep/internal/check"
)

// withDrush locks a Drush version into the environment's project, as
// composer would have after requiring it.
func withDrush(t *testing.T, environment Environment, version string) Environment {
	t.Helper()

	return withProjectFile(t, environment, "composer.lock",
		`{"packages":[],"packages-dev":[{"name":"drush/drush","version":"`+version+`"}]}`)
}

// The lock decides the tool: Drush 15 and later is run as core's dr, anything
// before it as drush — D10 and 11.0–11.4 can only have Drush 13.
func TestTheSiteToolIsReadFromTheLock(t *testing.T) {
	for version, dr := range map[string]bool{
		"15.0.1":   true,
		"v15.1.0":  true,
		"16.0.0":   true,
		"dev-15.x": true,
		"13.8.0":   false,
		"12.5.3":   false,
		"dev-13.x": false,
	} {
		t.Run(version, func(t *testing.T) {
			environment := withDrush(t, anEnvironment(t), version)

			if got := siteCLIFor(environment.ProjectPath).dr; got != dr {
				t.Errorf("dr = %t, want %t", got, dr)
			}
		})
	}
}

// A Drush version that says nothing — a branch alias, or none locked — is
// settled by whether core's dr is there.
func TestAnUnreadableDrushFallsBackToWhetherDrIsThere(t *testing.T) {
	bare := anEnvironment(t)
	if siteCLIFor(bare.ProjectPath).dr {
		t.Error("a project with no lock and no dr was given dr")
	}

	aliased := withDrush(t, anEnvironment(t), "dev-main")
	if siteCLIFor(aliased.ProjectPath).dr {
		t.Error("dev-main with no dr was given dr")
	}
	bin := filepath.Join(aliased.ProjectPath, "vendor", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "dr"), []byte("#!/usr/bin/env php\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !siteCLIFor(aliased.ProjectPath).dr {
		t.Error("dev-main beside core's dr was not given dr")
	}
}

// What each tool is handed: the same command names, except the two places
// they differ — the base URL option, and reading the core version.
func TestEachToolIsHandedItsOwnSpelling(t *testing.T) {
	drush, dr := siteCLI{}, siteCLI{dr: true}

	cases := []struct {
		name      string
		got, want []string
	}{
		{"drush command", drush.command("pm:install", "x", "-y"), []string{"ddev", "drush", "pm:install", "x", "-y"}},
		{"dr command", dr.command("pm:install", "x", "-y"),
			[]string{"ddev", "exec", "--raw", "vendor/bin/dr", "pm:install", "x", "-y"}},
		{"drush login", drush.loginLink("https://x.ddev.site"), []string{"ddev", "drush", "uli", "--uri=https://x.ddev.site"}},
		{"dr login", dr.loginLink("https://x.ddev.site"),
			[]string{"ddev", "exec", "--raw", "vendor/bin/dr", "uli", "--url=https://x.ddev.site"}},
		{"drush version", drush.coreVersion(), []string{"ddev", "drush", "status", "--field=drupal-version"}},
		{"dr version", dr.coreVersion(),
			[]string{"ddev", "exec", "--raw", "vendor/bin/dr", "php:eval", `echo \Drupal::VERSION;`}},
	}
	for _, tc := range cases {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

// On core 11.5+ every call site reaches the site through dr, and none through
// the drush stub that now only fails.
func TestEveryCallSiteUsesDrWhereDrushIsFifteen(t *testing.T) {
	environment := withDrush(t, anEnvironment(t), "15.0.1")
	environment.PrimaryURL = "https://upkeep-pathauto-d11.ddev.site"
	runner := newRunner().
		answer("vendor/bin/dr uli", environment.PrimaryURL+"/user/reset/1/x\n").
		answer("upgrade-status:analyze", "No problems found.\n").
		answer("php:script", configSchemaDone+"\n")
	engine := engineWith(runner)

	served, err := engine.Serve(environment)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	if served.LoginURL != environment.PrimaryURL+"/user/reset/1/x" {
		t.Errorf("login %q", served.LoginURL)
	}
	if _, err := engine.RunChecks(environment, []check.Type{check.ModuleInstall, check.Deprecation}); err != nil {
		t.Fatalf("checks: %v", err)
	}

	for _, expected := range []string{
		"ddev exec --raw vendor/bin/dr pm:install pathauto -y",
		"ddev exec --raw vendor/bin/dr uli --url=" + environment.PrimaryURL,
		"ddev exec --raw vendor/bin/dr php:script " + configSchemaContainerPath,
		"ddev exec --raw vendor/bin/dr pm:install -y upgrade_status",
		"ddev exec --raw vendor/bin/dr upgrade-status:analyze pathauto",
	} {
		if !runner.didRun(expected) {
			t.Errorf("%q did not run:\n%s", expected, runner.transcript())
		}
	}
	if runner.didRun("ddev drush") {
		t.Errorf("the drush stub was called:\n%s", runner.transcript())
	}
}

// A major is read up to the first dot or dash, so a suffix straight after it
// is not read as part of the number, and a version with no number is unknown.
func TestALockedMajorIsReadUpToItsFirstSeparator(t *testing.T) {
	for version, want := range map[string]int{"15.0.1": 15, "15-rc1": 15, "v4.3.0": 4, "dev-13.x": 13} {
		if got, known := lockedMajor(version); !known || got != want {
			t.Errorf("%s: %d (known %t), want %d", version, got, known, want)
		}
	}
	for _, version := range []string{"", "dev-main", "x.y"} {
		if _, known := lockedMajor(version); known {
			t.Errorf("%q read as a major", version)
		}
	}
}
