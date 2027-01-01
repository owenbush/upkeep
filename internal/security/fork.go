package security

import (
	"bufio"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Private security forks, and how upkeep recognises it is standing in one.
//
// Security issues for Drupal projects are worked in a private fork per issue,
// in the `security` group on git.drupalcode.org
// (`security/<issue>-<module>-security`; reports themselves are filed in
// `drupal-security/issues`). The Security Team's rule is that nothing from one
// goes public before the coordinated release: no push to the canonical
// project, no public merge request, no discussion outside the issue. And their
// advice for agents is that the agent works on files while a person fetches,
// pushes and comments.
//
// upkeep is built to be driven by an agent, and its outward commands act in
// public under the maintainer's name. So an outward command run from inside a
// private fork's checkout is refused outright, with no --yes: the mistake it
// prevents cannot be taken back. Recognised from the checkout's remotes,
// because a remote is the one thing every such checkout has — whether it was
// cloned from the fork or the fork was added to an existing clone, which the
// Security Team's page describes as the two ways in.

// privateGroups are the GitLab groups whose projects are confidential security
// work. A remote into either means the checkout holds unreleased fixes.
var privateGroups = []string{"security", "drupal-security"}

// gitlabHosts are the hosts a drupal.org remote can name: the web and API host,
// and the SSH host it advertises.
var gitlabHosts = map[string]bool{"git.drupalcode.org": true, "git.drupal.org": true}

// PrivateForkURL reports whether a git remote URL points into one of the
// Security Team's private groups. HTTPS, ssh:// and scp-like SSH forms are all
// read; anything else, or any other host, is not a private fork.
func PrivateForkURL(remote string) bool {
	host, path := splitRemote(strings.TrimSpace(remote))
	if !gitlabHosts[strings.ToLower(host)] {
		return false
	}

	group, _, nested := strings.Cut(strings.Trim(path, "/"), "/")
	if !nested {
		return false
	}
	for _, private := range privateGroups {
		if strings.EqualFold(group, private) {
			return true
		}
	}

	return false
}

// splitRemote separates a remote URL into its host and path.
func splitRemote(remote string) (host, path string) {
	if strings.Contains(remote, "://") {
		parsed, err := url.Parse(remote)
		if err != nil {
			return "", ""
		}

		return parsed.Hostname(), parsed.Path
	}

	// scp-like: [user@]host:path. A colon after a slash is a local path.
	before, after, found := strings.Cut(remote, ":")
	if !found || strings.Contains(before, "/") {
		return "", ""
	}
	if _, hostOnly, hasUser := strings.Cut(before, "@"); hasUser {
		before = hostOnly
	}

	return before, after
}

// PrivateForkRemote finds the git repository containing dir and reports the
// first of its remotes that points into a private security group, as
// "<name> <url>". Empty when dir is in no repository or none of its remotes is
// one.
//
// It reads the repository's config file rather than running git, so it works
// where git is absent and starts no process. Worktrees are followed to the
// repository they belong to, whose config holds the remotes.
func PrivateForkRemote(dir string) string {
	gitDir := findGitDir(dir)
	if gitDir == "" {
		return ""
	}

	for _, config := range configFiles(gitDir) {
		if remote := privateRemoteIn(config); remote != "" {
			return remote
		}
	}

	return ""
}

// findGitDir walks up from dir to the nearest .git, as git itself does, and
// returns the repository directory it names.
func findGitDir(dir string) string {
	// Abs fails only when the working directory itself cannot be read, and
	// then dir is "": the walk below stats ".git" once, reaches "." as its own
	// parent and stops, which is the right answer for a directory that cannot
	// be found.
	dir, _ = filepath.Abs(dir)

	for {
		candidate := filepath.Join(dir, ".git")
		if info, err := os.Stat(candidate); err == nil {
			if info.IsDir() {
				return candidate
			}

			return gitDirFromFile(candidate, dir)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// gitDirFromFile reads a `gitdir: <path>` file, which is what a worktree or a
// submodule has in place of a .git directory.
func gitDirFromFile(file, base string) string {
	raw, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return ""
	}

	target, found := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir:")
	if !found {
		return ""
	}
	target = strings.TrimSpace(target)
	if !filepath.IsAbs(target) {
		target = filepath.Join(base, target)
	}

	return target
}

// configFiles are the config files that can hold the repository's remotes: its
// own, and for a worktree the shared repository's, named by `commondir`.
func configFiles(gitDir string) []string {
	files := []string{filepath.Join(gitDir, "config")}

	raw, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return files
	}
	common := strings.TrimSpace(string(raw))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitDir, common)
	}

	return append(files, filepath.Join(common, "config"))
}

// privateRemoteIn scans one git config file for a remote URL into a private
// security group. It reads `url` and `pushurl` under `[remote "<name>"]`, which
// is all git's own parser would give for a remote.
func privateRemoteIn(config string) string {
	file, err := os.Open(filepath.Clean(config))
	if err != nil {
		return ""
	}
	defer func() { _ = file.Close() }()

	remote := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if strings.HasPrefix(line, "[") {
			remote = remoteSection(line)

			continue
		}
		if remote == "" {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if key != "url" && key != "pushurl" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"`)
		if PrivateForkURL(value) {
			return remote + " " + value
		}
	}

	return ""
}

// remoteSection returns the remote a `[remote "<name>"]` header opens, or empty
// for any other section.
func remoteSection(header string) string {
	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(header, "["), "]"))
	kind, name, found := strings.Cut(inner, " ")
	if !found || !strings.EqualFold(kind, "remote") {
		return ""
	}

	return strings.Trim(strings.TrimSpace(name), `"`)
}
