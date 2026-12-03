// Package release holds drupal.org's rules for a release tag: which versions
// are well formed, which branch a version must be tagged on, and whether a
// version is newer than what its release line already has.
//
// Rules only. Reading the project and pushing are the command's job, so every
// answer here is a pure function of names.
package release

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// Version is a drupal.org release version, in either of its two schemes.
type Version struct {
	// Name is the version as given, which is also the tag.
	Name string

	// legacy is the 8.x-1.5 scheme, where core is the 8 and the version's
	// own numbers are major.minor; otherwise it is semantic, 2.1.3.
	legacy bool
	core   int

	major, minor, patch int

	// preRank orders the pre-release kinds below a stable release: unstable,
	// alpha, beta, rc, then stable. preNumber is the number after the kind.
	preRank, preNumber int
}

var (
	semantic = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(?:-(alpha|beta|rc)(\d+))?$`)
	legacy   = regexp.MustCompile(`^(\d+)\.x-(\d+)\.(\d+)(?:-(unstable|alpha|beta|rc)(\d+))?$`)
)

// preRanks orders the pre-release kinds; stable is above all of them.
var preRanks = map[string]int{"unstable": 0, "alpha": 1, "beta": 2, "rc": 3}

const stableRank = 4

// Parse reads a version, or says why it is not one drupal.org will take.
func Parse(name string) (Version, error) {
	if parts := semantic.FindStringSubmatch(name); parts != nil {
		version := Version{Name: name, major: atoi(parts[1]), minor: atoi(parts[2]), patch: atoi(parts[3])}
		version.preRank, version.preNumber = pre(parts[4], parts[5])

		return version, nil
	}
	if parts := legacy.FindStringSubmatch(name); parts != nil {
		version := Version{Name: name, legacy: true, core: atoi(parts[1]), major: atoi(parts[2]), minor: atoi(parts[3])}
		version.preRank, version.preNumber = pre(parts[4], parts[5])

		return version, nil
	}

	return Version{}, fmt.Errorf(
		"%q is not a drupal.org release version: expected X.Y.Z (2.1.3, 2.1.0-beta1) "+
			"or, on a legacy branch, 8.x-1.5", name)
}

// pre is a pre-release suffix's rank and number; an empty kind is stable.
func pre(kind, number string) (int, int) {
	if kind == "" {
		return stableRank, 0
	}

	return preRanks[kind], atoi(number)
}

// atoi is only ever handed digits the expressions above matched.
func atoi(digits string) int {
	n, _ := strconv.Atoi(digits)

	return n
}

// Branches is where this version may be tagged, most specific first: 2.1.3
// on 2.1.x or 2.x, 8.x-1.5 on 8.x-1.x. The first is the one to create when
// none of them exists.
func (v Version) Branches() []string {
	if v.legacy {
		return []string{fmt.Sprintf("%d.x-%d.x", v.core, v.major)}
	}

	return []string{fmt.Sprintf("%d.%d.x", v.major, v.minor), fmt.Sprintf("%d.x", v.major)}
}

// Branch is the branch this version goes on, given the project's branches,
// and whether that branch already exists.
func (v Version) Branch(existing []string) (string, bool) {
	candidates := v.Branches()
	for _, candidate := range candidates {
		if slices.Contains(existing, candidate) {
			return candidate, true
		}
	}

	return candidates[0], false
}

// sameLine reports whether two versions are releases of one line: the same
// minor for a semantic version, the same core and major for a legacy one.
// A backport to 2.0.x after 2.1.2 is ordinary, so only a version's own line
// decides whether it is newer.
func (v Version) sameLine(other Version) bool {
	if v.legacy != other.legacy {
		return false
	}
	if v.legacy {
		return v.core == other.core && v.major == other.major
	}

	return v.major == other.major && v.minor == other.minor
}

func (v Version) key() []int {
	if v.legacy {
		return []int{v.minor, v.preRank, v.preNumber}
	}

	return []int{v.patch, v.preRank, v.preNumber}
}

// After reports whether v is a later release than other.
func (v Version) After(other Version) bool { return slices.Compare(v.key(), other.key()) > 0 }

// Check refuses a version that is already tagged, or that is not newer than
// the newest release on its own line. tags is every tag the project has;
// names that are not release versions are ignored.
func (v Version) Check(tags []string) error {
	var newest Version
	found := false

	for _, tag := range tags {
		if tag == v.Name {
			return fmt.Errorf("tag %s already exists", v.Name)
		}
		existing, err := Parse(tag)
		if err != nil || !v.sameLine(existing) {
			continue
		}
		if !found || existing.After(newest) {
			newest, found = existing, true
		}
	}

	if found && !v.After(newest) {
		return fmt.Errorf("%s is not newer than %s, the latest release on its line", v.Name, newest.Name)
	}

	return nil
}
