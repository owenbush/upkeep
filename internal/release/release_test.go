package release

import (
	"strings"
	"testing"
)

func mustParse(t *testing.T, name string) Version {
	t.Helper()

	version, err := Parse(name)
	if err != nil {
		t.Fatalf("Parse(%q): %v", name, err)
	}

	return version
}

// Both schemes drupal.org takes, with and without a pre-release suffix, and
// nothing else.
func TestParseTakesDrupalOrgVersionsOnly(t *testing.T) {
	for _, good := range []string{"2.1.3", "2.1.0-beta1", "10.0.0-rc12", "8.x-1.5", "7.x-2.0-unstable3", "8.x-1.0-alpha1"} {
		if _, err := Parse(good); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}
	for _, bad := range []string{"", "2.1", "v2.1.3", "2.1.3-dev", "2.1.x", "8.x-1.x", "2.1.3-beta", "2.1.0-unstable1", "8.x-1"} {
		_, err := Parse(bad)
		if err == nil {
			t.Errorf("%q accepted", bad)

			continue
		}
		if !strings.Contains(err.Error(), "X.Y.Z") {
			t.Errorf("%q: the refusal does not say what is expected: %v", bad, err)
		}
	}
}

// drupal.org's rule: a release is tagged on its own line's branch.
func TestAVersionNamesTheBranchesItMayBeTaggedOn(t *testing.T) {
	for name, want := range map[string]string{
		"2.1.3":       "2.1.x,2.x",
		"2.1.0-beta1": "2.1.x,2.x",
		"8.x-1.5":     "8.x-1.x",
	} {
		if got := strings.Join(mustParse(t, name).Branches(), ","); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
	}
}

func TestTheBranchIsTheMostSpecificThatExists(t *testing.T) {
	version := mustParse(t, "2.1.3")

	for name, scene := range map[string]struct {
		existing []string
		want     string
		exists   bool
	}{
		"both exist":         {[]string{"2.x", "2.1.x"}, "2.1.x", true},
		"only the major":     {[]string{"main", "2.x"}, "2.x", true},
		"neither: create it": {[]string{"main", "2.0.x"}, "2.1.x", false},
	} {
		branch, exists := version.Branch(scene.existing)
		if branch != scene.want || exists != scene.exists {
			t.Errorf("%s: got %s (%v), want %s (%v)", name, branch, exists, scene.want, scene.exists)
		}
	}
}

// Newer within the line: pre-releases below the release, and in order among
// themselves.
func TestReleasesOrderWithinALine(t *testing.T) {
	ordered := []string{"2.1.0-alpha1", "2.1.0-alpha2", "2.1.0-beta1", "2.1.0-rc1", "2.1.0", "2.1.1", "2.1.10"}
	for i := 1; i < len(ordered); i++ {
		later, earlier := mustParse(t, ordered[i]), mustParse(t, ordered[i-1])
		if !later.After(earlier) || earlier.After(later) {
			t.Errorf("%s should come after %s", ordered[i], ordered[i-1])
		}
	}

	legacyOrdered := []string{"8.x-1.0-unstable1", "8.x-1.0-alpha1", "8.x-1.0", "8.x-1.1"}
	for i := 1; i < len(legacyOrdered); i++ {
		if !mustParse(t, legacyOrdered[i]).After(mustParse(t, legacyOrdered[i-1])) {
			t.Errorf("%s should come after %s", legacyOrdered[i], legacyOrdered[i-1])
		}
	}
}

func TestCheckRefusesAnExistingOrOlderVersion(t *testing.T) {
	// liquid_voting's tags, plus one that is no release at all.
	tags := []string{"2.1.2", "2.1.1", "2.1.0", "2.0.1", "2.0.0", "1.0.0", "not-a-release"}

	for version, refusal := range map[string]string{
		"2.1.3":       "",
		"2.2.0":       "",
		"2.0.2":       "", // a backport is newer on its own line
		"3.0.0-beta1": "",
		"2.1.2":       "already exists",
		"2.1.1":       "already exists",
		"2.0.0-rc1":   "not newer than 2.0.1",
		"2.1.2-rc1":   "not newer than 2.1.2",
	} {
		err := mustParse(t, version).Check(tags)
		switch {
		case refusal == "" && err != nil:
			t.Errorf("%s refused: %v", version, err)
		case refusal != "" && (err == nil || !strings.Contains(err.Error(), refusal)):
			t.Errorf("%s: got %v, want %q", version, err, refusal)
		}
	}
}

// A legacy line is its own: 8.x-1.x and 8.x-2.x, and 7.x-1.x, do not compare.
func TestLegacyLinesAreTheirOwn(t *testing.T) {
	tags := []string{"8.x-1.9", "7.x-1.9", "8.x-2.0", "1.0.0"}

	if err := mustParse(t, "8.x-1.10").Check(tags); err != nil {
		t.Errorf("refused: %v", err)
	}
	if err := mustParse(t, "8.x-2.0-rc1").Check(tags); err == nil {
		t.Error("an older pre-release was accepted")
	}
	if err := mustParse(t, "1.0.1").Check(tags); err != nil {
		t.Errorf("a semantic version compared against legacy tags: %v", err)
	}
}
