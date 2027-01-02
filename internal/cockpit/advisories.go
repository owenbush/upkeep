package cockpit

import (
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Security advisories a cockpit's environments proceed past, per package
// (#110).
//
// Composer 2.11 refuses, during an update or require, any package version
// with a published security advisory. That is right for a site and wrong for
// a disposable test environment held to a pin it cannot change: core 11.5.1's
// core-recommended pins masterminds/html5 ~2.12.0, every 2.12 release has
// advisories, and so no check toolchain could be installed for that core until
// core moves the pin. What to proceed past, and why, is the maintainer's call,
// so it is a setting rather than a rule in the code: a package, an optional
// version constraint limiting it to the affected versions, and a reason, which
// is required so no entry exists without one.
//
// It lives in registry.yml beside the modules, because the cockpit is where a
// person's setup is and the registry is the file upkeep already edits safely.
// The adapter applies it to each environment's composer.json, never to the
// base artifact tree, which stays as composer resolved it.

// AdvisoryIgnore is one package whose security advisories environments may
// proceed past.
type AdvisoryIgnore struct {
	// Package is a composer package name, optionally with * wildcards, as
	// Composer's policy.advisories.ignore takes it.
	Package string
	// Constraint limits the ignore to these versions; empty is all of them.
	Constraint string
	// Reason is why, in the maintainer's words. Required.
	Reason string
}

// advisoryPackage is a composer package name, vendor/name, lowercase, where
// either half may use * as a wildcard — what Composer's ignore accepts and
// nothing that could carry anything else into a composer.json.
var advisoryPackage = regexp.MustCompile(`^[a-z0-9*]([_.*-]?[a-z0-9*]+)*/[a-z0-9*]([_.*-]?[a-z0-9*]+)*$`)

// CheckAdvisoryIgnore says what is wrong with an entry, or nil. The loader
// and the command that writes one ask the same question.
func CheckAdvisoryIgnore(ignore AdvisoryIgnore) error {
	if !advisoryPackage.MatchString(ignore.Package) {
		return fmt.Errorf("%q is not a composer package name (vendor/name, lowercase; * allowed as a wildcard)",
			ignore.Package)
	}
	if strings.TrimSpace(ignore.Reason) == "" {
		return fmt.Errorf("the advisory ignore for %s has no reason; say why it is safe to proceed past", ignore.Package)
	}
	if ignore.Constraint != strings.TrimSpace(ignore.Constraint) {
		return fmt.Errorf("the constraint for %s has surrounding spaces", ignore.Package)
	}

	return nil
}

// advisoryEntry is one ignore's on-disk shape, in the order it is written.
type advisoryEntry struct {
	Constraint string `yaml:"constraint,omitempty"`
	Reason     string `yaml:"reason"`
}

// readAdvisories reads the top-level `advisories` key: absent or empty is no
// ignores; anything else must be a mapping with an `ignore` mapping of
// package to {constraint, reason}. Order is the file's.
func readAdvisories(path string, node yaml.Node) ([]AdvisoryIgnore, error) {
	if node.Kind == 0 || node.Tag == "!!null" {
		return nil, nil
	}
	shape := fmt.Errorf("the \"advisories\" key in %q must be a mapping with an \"ignore\" mapping of "+
		"package name to {constraint, reason}", path)
	if node.Kind != yaml.MappingNode {
		return nil, shape
	}

	// Decoding a mapping into a struct holding one yaml.Node cannot fail: the
	// node takes whatever is there, and its shape is checked next.
	var section struct {
		Ignore yaml.Node `yaml:"ignore"`
	}
	_ = node.Decode(&section)
	if section.Ignore.Kind == 0 || section.Ignore.Tag == "!!null" {
		return nil, nil
	}
	if section.Ignore.Kind != yaml.MappingNode {
		return nil, shape
	}

	ignores := []AdvisoryIgnore{}
	seen := map[string]bool{}
	for i := 0; i+1 < len(section.Ignore.Content); i += 2 {
		name, value := section.Ignore.Content[i].Value, section.Ignore.Content[i+1]
		var entry advisoryEntry
		if value.Kind != yaml.MappingNode || value.Decode(&entry) != nil {
			return nil, fmt.Errorf("the advisory ignore for %q in %q must be a mapping with a \"reason\" "+
				"and, optionally, a \"constraint\"", name, path)
		}
		ignore := AdvisoryIgnore{Package: name, Constraint: entry.Constraint, Reason: entry.Reason}
		if err := CheckAdvisoryIgnore(ignore); err != nil {
			return nil, fmt.Errorf("%s, in %q", err.Error(), path)
		}
		if seen[name] {
			return nil, fmt.Errorf("the advisory ignore for %q is listed twice in %q", name, path)
		}
		seen[name] = true
		ignores = append(ignores, ignore)
	}

	return ignores, nil
}

// advisoriesNode renders the ignores for publishing, or nil when there are
// none, so a registry that never had any is not given an empty section.
func advisoriesNode(ignores []AdvisoryIgnore) *yaml.Node {
	if len(ignores) == 0 {
		return nil
	}

	entries := &yaml.Node{Kind: yaml.MappingNode}
	for _, ignore := range ignores {
		value := &yaml.Node{}
		// Encoding a struct of strings cannot fail; an error would be a future
		// field change, and is kept visible rather than dropped.
		if err := value.Encode(advisoryEntry{Constraint: ignore.Constraint, Reason: ignore.Reason}); err != nil {
			value = &yaml.Node{Kind: yaml.ScalarNode, Value: err.Error()}
		}
		entries.Content = append(entries.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: ignore.Package}, value)
	}

	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Value: "ignore"}, entries,
	}}
}
