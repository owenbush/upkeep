package security

import (
	"regexp"
	"strings"
	"testing"
)

// Stand-in forks only: no real fork has these numbers.

// The fork's page, its clone URL, and any page inside it all name the fork.
func TestAForkIsReadFromAnyURLInsideIt(t *testing.T) {
	want := Fork{Path: "security/1234567-path_auto-security", Issue: "1234567", Module: "path_auto"}

	for _, raw := range []string{
		"https://git.drupalcode.org/security/1234567-path_auto-security",
		"https://git.drupalcode.org/security/1234567-path_auto-security/",
		"https://git.drupalcode.org/security/1234567-path_auto-security.git",
		"https://git.drupalcode.org/security/1234567-path_auto-security/-/work_items/1",
		"https://git.drupalcode.org/security/1234567-path_auto-security/-/merge_requests/2/diffs",
		"https://git.drupalcode.org/security/1234567-path_auto-security/-",
		"  HTTPS://Git.DrupalCode.org/security/1234567-path_auto-security  ",
	} {
		got, err := ParseFork(raw)
		if err != nil || got != want {
			t.Errorf("%q: got %+v, err %v", raw, got, err)
		}
	}
}

// Anything else is refused, with a refusal that repeats none of it.
func TestWhatIsNotAFork(t *testing.T) {
	for raw, because := range map[string]string{
		"":                                   "not a private security fork",
		"security/1234567-pathauto-security": "not a private security fork",
		"http://git.drupalcode.org/security/1234567-pathauto-security":           "not a private security fork",
		"https://gitlab.com/security/1234567-pathauto-security":                  "not a private security fork",
		"https://me@git.drupalcode.org/security/1234567-pathauto-security":       "not a private security fork",
		"https://git.drupalcode.org/project/pathauto":                            "not a private security fork",
		"https://git.drupalcode.org/security":                                    "not a private security fork",
		"https://git.drupalcode.org/security/1234567-pathauto-security/extra":    "not a private security fork",
		"https://git.drupalcode.org/security/pathauto-security":                  "not a private security fork",
		"https://git.drupalcode.org/security/1234567-pathauto":                   "not a private security fork",
		"https://git.drupalcode.org/security/1234567-Pathauto-security":          "not a private security fork",
		"https://git.drupalcode.org/Security/1234567-pathauto-security":          "not a private security fork",
		"https://git.drupalcode.org/security/1234567-9lives-security":            "not a private security fork",
		"https://git.drupalcode.org/%zz":                                         "not a private security fork",
		"https://git.drupalcode.org/drupal-security/issues/-/work_items/1234567": "issue tracker",
		"ssh://git@git.drupal.org/security/1234567-pathauto-security.git":        "not SSH",
		"git@git.drupal.org:security/1234567-pathauto-security.git":              "not SSH",
	} {
		_, err := ParseFork(raw)
		if err == nil || !strings.Contains(err.Error(), because) {
			t.Errorf("%q: err %v, want %q", raw, err, because)
			continue
		}
		if strings.Contains(err.Error(), "1234567") {
			t.Errorf("%q: the refusal repeats the issue: %v", raw, err)
		}
	}
}

// The clone URL is HTTPS to the web host.
func TestAForksCloneURL(t *testing.T) {
	fork := Fork{Path: "security/1234567-pathauto-security"}

	if got := fork.CloneURL(); got != "https://git.drupalcode.org/security/1234567-pathauto-security.git" {
		t.Errorf("clone URL %q", got)
	}
}

// The key is stable, twelve hex digits, different per fork, and says nothing.
func TestAForksKeySaysNothing(t *testing.T) {
	one := Fork{Path: "security/1234567-pathauto-security"}
	two := Fork{Path: "security/1234568-pathauto-security"}

	if one.Key() != one.Key() || one.Key() == two.Key() {
		t.Errorf("keys %q %q", one.Key(), two.Key())
	}
	if !regexp.MustCompile(`^[0-9a-f]{12}$`).MatchString(one.Key()) {
		t.Errorf("key %q", one.Key())
	}
	// The SHA-256 of the path, so it can be recomputed by hand.
	if one.Key() != "67dfef38b18e" {
		t.Errorf("key %q is not the first twelve hex digits of the path's SHA-256", one.Key())
	}
}
