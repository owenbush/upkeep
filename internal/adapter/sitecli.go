package adapter

import (
	"path/filepath"
	"strconv"
	"strings"
)

// Two command-line tools reach a Drupal site, and which one an environment
// has is decided by its core (#108).
//
// Drush 15 replaced its own entrypoint with Drupal core's `dr`:
// vendor/bin/drush is now a stub that prints "call dr" and exits 1, and the
// commands upkeep uses are run by `dr` instead. Drush 15 conflicts with core
// below 11.5, so an unconstrained require still installs Drush 13 on core 10
// and 11.0–11.4 — where `drush` is the only tool — and Drush 15 from 11.5 on.
// Core 10 is end of life and still in use, so both are driven, and the lock
// says which: it is what composer actually installed, and reading it costs a
// file read rather than a container round trip.
//
// `dr` is run as `ddev exec --raw vendor/bin/dr`, not `ddev dr`: ddev only
// gained that command in 1.25.3 and upkeep supports 1.24.10, and --raw hands
// the arguments over without the shell `ddev exec` otherwise re-parses them
// with, which would strip the backslash out of php:eval's code.

// drFromDrushMajor is the first Drush release whose entrypoint is `dr`.
const drFromDrushMajor = 15

// siteCLI is the tool that reaches the site in one environment.
type siteCLI struct {
	// dr is set when the environment's Drush is 15 or later.
	dr bool
}

// siteCLIFor reads which tool the project at projectPath has from its lock.
// A Drush version that cannot be read — a branch alias such as dev-main, or
// no Drush at all — falls back to whether core's `dr` is there: it is what an
// unconstrained require of today's Drush needs, and absent on core 10.
func siteCLIFor(projectPath string) siteCLI {
	if major, known := lockedMajor(lockedVersions(projectPath)[DrushPackage]); known {
		return siteCLI{dr: major >= drFromDrushMajor}
	}

	return siteCLI{dr: isRegularFile(filepath.Join(projectPath, "vendor", "bin", "dr"))}
}

// command is args run by the tool, in the project's web container.
func (c siteCLI) command(args ...string) []string {
	tool := []string{"ddev", "drush"}
	if c.dr {
		tool = []string{"ddev", "exec", "--raw", "vendor/bin/dr"}
	}

	return append(tool, args...)
}

// loginLink mints a one-time login link for the site at url. Drush spells the
// base URL --uri; `dr` spells it --url.
func (c siteCLI) loginLink(url string) []string {
	if c.dr {
		return c.command("uli", "--url="+url)
	}

	return c.command("uli", "--uri="+url)
}

// coreVersion prints the running site's Drupal version, bootstrapping it.
// `dr`'s status command has no --field, so it asks Drupal directly.
func (c siteCLI) coreVersion() []string {
	if c.dr {
		return c.command("php:eval", `echo \Drupal::VERSION;`)
	}

	return c.command("status", "--field=drupal-version")
}

// lockedMajor is the major version of a composer.lock version string —
// 15.0.1, v4.3.0, dev-13.x — and whether one could be read at all.
func lockedMajor(version string) (int, bool) {
	digits := strings.TrimPrefix(strings.TrimPrefix(version, "dev-"), "v")
	if end := strings.IndexAny(digits, ".-"); end >= 0 {
		digits = digits[:end]
	}
	major, err := strconv.Atoi(digits)

	return major, err == nil
}
