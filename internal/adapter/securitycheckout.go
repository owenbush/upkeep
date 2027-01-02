package adapter

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/naming"
	"github.com/owenbush/upkeep/internal/security"
)

// Security checkouts: an environment whose module working copy is a clone of
// a private security fork rather than of the public project.
//
// Three things differ from an ordinary environment, and each is the point:
//
//   - **The name says nothing.** upkeepsec-<key>-d<major>, where the key is a
//     hash of the fork's path. Engine project names are listed by tools
//     upkeep does not control, and by upkeep's own status, to anybody —
//     including an agent working on something unrelated — and a name carrying
//     the module would say which module has an unreleased security issue.
//     It also does not match the inventory's upkeep-<module>-d<major> shape,
//     so status and prune never see it: prune tears an environment down by
//     (module, core), which for one of these would name the *public*
//     environment. RemoveSecurityEnvs is the way to remove one.
//   - **A person types the token.** The clone runs at the terminal with
//     credential.helper emptied, both for the clone and in the new
//     repository's own config, so git asks and nothing stores the answer —
//     the Security Team's advice, and upkeep's rule that it never hands git
//     a credential.
//   - **The public project is a remote that cannot be pushed to.** `public`
//     fetches anonymously, for comparing with what is released, and its push
//     URL is `no-push`, so nothing pushed from here reaches it by mistake.

// securityProjectPrefix begins every security checkout's project name.
const securityProjectPrefix = "upkeepsec-"

// securityProjectName is the whole shape, for recognising one from a path.
var securityProjectName = regexp.MustCompile(`^upkeepsec-[0-9a-f]{12}-d[0-9]+$`)

// PublicRemote is the security checkout's remote for the public project.
const PublicRemote = "public"

// NoPushURL is the public remote's push URL: not a URL, so a push fails.
const NoPushURL = "no-push"

// ErrNotInSecurityCheckout is what ReuseSecurityEnv says when the directory
// is not inside a security checkout.
var ErrNotInSecurityCheckout = errors.New("not inside a security checkout")

// SecurityProjectName is the engine project name for a fork on a core.
func SecurityProjectName(fork security.Fork, coreMajor string) (string, error) {
	if !naming.IsCoreMajor(coreMajor) {
		return "", fmt.Errorf("core version must be a whole major version number, got %q", coreMajor)
	}

	return securityProjectPrefix + fork.Key() + "-d" + coreMajor, nil
}

// WorkingCopyPath is where the module's git working copy is inside an
// environment: the directory a person edits in.
func (e Environment) WorkingCopyPath() string { return moduleWorkingCopy(e.ProjectPath) }

// EnsureSecurityEnv provisions the security checkout for a fork on a core, or
// reuses it. Provisioning asks the person at the terminal for the token.
func (d *DdevContrib) EnsureSecurityEnv(
	module cockpit.Module, fork security.Fork, coreMajor string,
) (Environment, error) {
	if module.Name != fork.Module {
		return Environment{}, fmt.Errorf(
			"the fork is for module %q, not %q", fork.Module, module.Name,
		)
	}
	projectName, err := SecurityProjectName(fork, coreMajor)
	if err != nil {
		return Environment{}, err
	}

	return d.ensure(module, coreMajor, projectName, d.cloneFork(module, fork))
}

// cloneFork clones the private fork with the person at the terminal typing
// the token, then adds the public project as a remote nothing can push to.
func (d *DdevContrib) cloneFork(module cockpit.Module, fork security.Fork) cloneWorkingCopy {
	return func(dest string) error {
		d.log("git asks for your username and a password now. At the password prompt, paste " +
			"a token that reaches this fork only, not your account password; it is not stored.")

		// -c before clone empties the helpers for the clone itself; -c after
		// it writes the same into the new repository, so a later fetch or
		// push there asks again rather than storing the token.
		code, err := d.interactive([]string{
			"git", "-c", "credential.helper=", "clone", "-c", "credential.helper=",
			fork.CloneURL(), dest,
		}, "", d.stdin, d.stderr, d.stderr)
		if err != nil || code == nil || *code != 0 {
			return errors.New(
				"cloning the fork failed; git's message is above. The token needs read access " +
					"to this fork (in GitLab, Code: Download), and your account needs access to the " +
					"issue",
			)
		}

		if _, err := d.git(dest, "remote", "add", PublicRemote, HTTPSURL(module.Project)); err != nil {
			return err
		}
		_, err = d.git(dest, "remote", "set-url", "--push", PublicRemote, NoPushURL)

		return err
	}
}

// ReuseSecurityEnv is the security checkout holding dir, started and ready to
// check. It never provisions: that needs a person at a terminal to type the
// token, so a stale one is a refusal naming the command that rebuilds it.
func (d *DdevContrib) ReuseSecurityEnv(dir string) (Environment, error) {
	projectName, inside := d.securityProjectHolding(dir)
	if !inside {
		return Environment{}, ErrNotInSecurityCheckout
	}
	projectPath := d.projectPath(projectName)

	contents, err := os.ReadFile(EnvMetaPath(projectPath))
	if err != nil {
		return Environment{}, fmt.Errorf(
			"this security checkout did not finish provisioning. Run upkeep security:checkout " +
				"again, at a terminal",
		)
	}
	meta, err := EnvMetaFromYAML(string(contents))
	if err != nil {
		return Environment{}, fmt.Errorf("this security checkout's %s is unreadable: %w", EnvMetaFilename, err)
	}

	artifactMeta, err := d.requireArtifactMeta(meta.CoreMajor)
	if err != nil {
		return Environment{}, err
	}
	module := cockpit.Module{Name: meta.ModuleName}
	if reasons := d.staleReasons(module, meta.CoreMajor, artifactMeta, projectName, projectPath); len(reasons) > 0 {
		return Environment{}, fmt.Errorf(
			"this security checkout needs rebuilding:\n  - %s\n\nRebuilding clones the fork again, "+
				"which needs you at a terminal to type the token: run upkeep security:checkout with "+
				"the fork's URL and --version=%s. It refuses to rebuild over local work",
			strings.Join(reasons, "\n  - "), meta.CoreMajor,
		)
	}

	return d.reuse(module, meta.CoreMajor, projectName, projectPath)
}

// securityProjectHolding is the security checkout's project name when dir is
// inside one under the projects root.
func (d *DdevContrib) securityProjectHolding(dir string) (string, bool) {
	root := canonicalOr(strings.TrimRight(d.projectsRoot, "/"))
	rel, err := filepath.Rel(root, canonicalOr(dir))
	if err != nil {
		return "", false
	}

	// The root itself (".") and anywhere outside it ("..") fail the match.
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")

	return first, securityProjectName.MatchString(first)
}

// canonicalOr resolves symlinks, or gives the path back as it was: a projects
// root reached through a symlink must still contain the directory it holds.
func canonicalOr(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return filepath.Clean(path)
}

// InspectEnvironment reads the git state of an environment's working copy.
func (d *DdevContrib) InspectEnvironment(environment Environment) WorkingCopyStatus {
	return InspectWorkingCopy(moduleWorkingCopy(environment.ProjectPath), d.runner)
}

// RemoveSecurityEnvs tears down every security checkout of a fork, on every
// core, and returns the project names it removed. Each refuses, as any
// teardown does, when its working copy holds work that exists nowhere else.
func (d *DdevContrib) RemoveSecurityEnvs(fork security.Fork) ([]string, error) {
	entries, err := os.ReadDir(d.projectsRoot)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	prefix := securityProjectPrefix + fork.Key() + "-d"
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) && securityProjectName.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	var removed []string
	for _, name := range names {
		if err := d.teardownGuarded(name); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}

	return removed, nil
}
