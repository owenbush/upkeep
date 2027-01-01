package security

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// ForkHost is where a private security fork is cloned from: the web host,
// over HTTPS. Never the SSH host, because an SSH key reaches every project its
// owner can see, while the token typed for an HTTPS clone can be scoped to
// this one fork — which is the Security Team's advice.
const ForkHost = "git.drupalcode.org"

// forkGroup is the group the Security Team's automation creates forks in.
// `drupal-security` is where reports are filed, and is not a fork.
const forkGroup = "security"

// forkProject is the shape of a fork's project name:
// <issue>-<module>-security, the module part being a Drupal machine name
// (the rule internal/naming holds everywhere else).
var forkProject = regexp.MustCompile(`^([0-9]+)-([a-z][a-z0-9_]*)-security$`)

// Fork is one private security fork, read from the URL somebody pasted.
//
// Everything in it is confidential until the coordinated release: which
// module has a security issue, and the issue's number. It is kept on this
// machine, and Key is what names things that other tools list.
type Fork struct {
	// Path is the project path, security/<issue>-<module>-security.
	Path string
	// Issue is the issue number in the fork's name.
	Issue string
	// Module is the module's machine name, read from the fork's name.
	Module string
}

// errNotAFork is the one refusal for a URL that is not a fork's. It repeats
// none of what it was given, because the URL names the module and the issue.
var errNotAFork = errors.New(
	"that is not a private security fork's URL: expected " +
		"https://" + ForkHost + "/" + forkGroup + "/<issue>-<module>-security " +
		"(the fork's page, its clone URL, or a page inside it)",
)

// ParseFork reads a fork from a URL: the fork's page, its HTTPS clone URL, or
// any page inside it — the issue itself is work item 1 in the fork, so the
// URL in somebody's browser is usually .../-/work_items/1.
//
// Only HTTPS to the web host. An SSH URL is refused with the reason, because
// cloning over SSH is exactly what the Security Team advises against, and the
// issue tracker (drupal-security/issues) is refused because it is not a fork.
func ParseFork(raw string) (Fork, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" {
		if strings.Contains(raw, "@") {
			return Fork{}, errSSH
		}

		return Fork{}, errNotAFork
	}
	if strings.EqualFold(parsed.Scheme, "ssh") {
		return Fork{}, errSSH
	}
	if !strings.EqualFold(parsed.Scheme, "https") || !strings.EqualFold(parsed.Hostname(), ForkHost) ||
		parsed.User != nil {
		return Fork{}, errNotAFork
	}

	path := strings.Trim(parsed.Path, "/")
	path, _, _ = strings.Cut(path, "/-/")
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/-"), ".git")

	// No project, or a deeper path, fails the project pattern below.
	group, project, _ := strings.Cut(path, "/")
	if strings.EqualFold(group, "drupal-security") {
		return Fork{}, errTracker
	}
	if group != forkGroup {
		return Fork{}, errNotAFork
	}

	match := forkProject.FindStringSubmatch(project)
	if match == nil {
		return Fork{}, errNotAFork
	}

	return Fork{Path: forkGroup + "/" + project, Issue: match[1], Module: match[2]}, nil
}

var (
	errSSH = errors.New(
		"clone a private security fork over HTTPS, not SSH: an SSH key reaches every project " +
			"you can see, while the token git asks for over HTTPS can be limited to this one fork. " +
			"Give the fork's https://" + ForkHost + "/" + forkGroup + "/... URL",
	)
	errTracker = errors.New(
		"that is the Security Team's issue tracker, not a fork. Give the URL of the issue's " +
			"private fork, https://" + ForkHost + "/" + forkGroup + "/<issue>-<module>-security, " +
			"which the issue links to",
	)
)

// CloneURL is the fork's HTTPS clone URL.
func (f Fork) CloneURL() string { return "https://" + ForkHost + "/" + f.Path + ".git" }

// Key names the fork without saying what it is: the first twelve hex digits
// of the SHA-256 of its path. Environment names are listed by tools upkeep
// does not control, and an agent working on something else entirely can read
// them, so a name carrying the module would say which module has an
// unreleased security issue.
func (f Fork) Key() string {
	sum := sha256.Sum256([]byte(f.Path))

	return hex.EncodeToString(sum[:])[:12]
}
