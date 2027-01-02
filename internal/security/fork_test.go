package security

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAPrivateForkIsRecognisedInEveryURLForm(t *testing.T) {
	for _, remote := range []string{
		"https://git.drupalcode.org/security/3555555-mymodule-security.git",
		"https://git.drupalcode.org/security/3555555-mymodule-security",
		"https://GIT.drupalcode.org/Security/3555555-mymodule-security.git",
		"https://oauth2:token@git.drupalcode.org/security/x-security.git",
		"git@git.drupal.org:security/3555555-mymodule-security.git",
		"git.drupal.org:security/x-security.git",
		"ssh://git@git.drupal.org/security/3555555-mymodule-security.git",
		"ssh://git@git.drupal.org:22/security/x-security.git",
		"https://git.drupalcode.org/drupal-security/issues.git",
		"  https://git.drupalcode.org/security/x-security.git  ",
	} {
		if !PrivateForkURL(remote) {
			t.Errorf("%q was not recognised as a private fork", remote)
		}
	}
}

func TestOtherRemotesAreNotPrivateForks(t *testing.T) {
	for _, remote := range []string{
		"https://git.drupalcode.org/project/pathauto.git",
		"git@git.drupal.org:project/pathauto.git",
		"https://git.drupalcode.org/issue/pathauto-3223746.git",
		// A project merely named after the group, in another namespace.
		"https://git.drupalcode.org/project/security.git",
		// The group itself, with no project under it.
		"https://git.drupalcode.org/security",
		"https://git.drupalcode.org/security/",
		// The right path on another host.
		"https://github.com/security/x-security.git",
		"https://gitlab.com/security/x-security.git",
		"git@github.com:security/x-security.git",
		// Local paths, including one with a colon after a slash.
		"/srv/git/security/x-security.git",
		"./security/x:y",
		// A slash before the colon makes it a local path, whatever follows the @.
		"backup/me@git.drupal.org:security/x-security.git",
		"file:///srv/security/x.git",
		"",
		"https://%zz",
	} {
		if PrivateForkURL(remote) {
			t.Errorf("%q was read as a private fork", remote)
		}
	}
}

// writeRepo makes dir look like a git checkout with the given config.
func writeRepo(t *testing.T, dir, config string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
}

const publicConfig = `[core]
	repositoryformatversion = 0
[remote "origin"]
	url = https://git.drupalcode.org/project/mymodule.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[branch "1.x"]
	remote = origin
`

func TestACheckoutOfAPrivateForkIsFoundFromASubdirectory(t *testing.T) {
	root := t.TempDir()
	writeRepo(t, root, `[remote "origin"]
	url = https://git.drupalcode.org/security/3555555-mymodule-security.git
`)
	sub := filepath.Join(root, "src", "Form")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	got := PrivateForkRemote(sub)
	if got != "origin https://git.drupalcode.org/security/3555555-mymodule-security.git" {
		t.Errorf("got %q", got)
	}
}

// The Security Team's page describes adding the fork to an existing clone as
// well as cloning it, so the fork is often not origin.
func TestAForkAddedBesideThePublicRemoteIsFound(t *testing.T) {
	root := t.TempDir()
	writeRepo(t, root, publicConfig+`[remote "sec"]
	fetch = +refs/heads/*:refs/remotes/sec/*
	URL = "git@git.drupal.org:security/3555555-mymodule-security.git"
`)

	if got := PrivateForkRemote(root); got != "sec git@git.drupal.org:security/3555555-mymodule-security.git" {
		t.Errorf("got %q", got)
	}
}

func TestAPushURLIntoAPrivateForkCounts(t *testing.T) {
	root := t.TempDir()
	writeRepo(t, root, `[remote "origin"]
	url = https://git.drupalcode.org/project/mymodule.git
	pushurl = https://git.drupalcode.org/security/x-security.git
`)

	if PrivateForkRemote(root) == "" {
		t.Error("a push URL into a private fork was missed")
	}
}

func TestAPublicCheckoutIsNotAPrivateFork(t *testing.T) {
	root := t.TempDir()
	// A private-fork URL outside any remote section is not a remote.
	writeRepo(t, root, publicConfig+`[url "https://git.drupalcode.org/security/"]
	insteadOf = sec:
[remote ""]
	url = https://git.drupalcode.org/security/x-security.git
[remote]
	url = https://git.drupalcode.org/security/x-security.git
[remote "notes"]
	url
`)

	if got := PrivateForkRemote(root); got != "" {
		t.Errorf("a public checkout was read as a private fork: %q", got)
	}
}

func TestOutsideAnyRepositoryThereIsNoPrivateFork(t *testing.T) {
	if got := PrivateForkRemote(t.TempDir()); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestAnUnreadableConfigIsNoPrivateFork(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	if got := PrivateForkRemote(root); got != "" {
		t.Errorf("got %q", got)
	}
}

// A worktree has a .git file naming its directory inside the main repository,
// and the remotes are in the main repository's config.
func TestAWorktreeOfAPrivateForkIsFound(t *testing.T) {
	main := t.TempDir()
	writeRepo(t, main, `[remote "origin"]
	url = https://git.drupalcode.org/security/x-security.git
`)
	worktreeDir := filepath.Join(main, ".git", "worktrees", "fix")
	if err := os.MkdirAll(worktreeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktreeDir, "commondir"), []byte("../..\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	checkout := t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, ".git"),
		[]byte("gitdir: "+worktreeDir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if PrivateForkRemote(checkout) == "" {
		t.Error("a worktree of a private fork was missed")
	}
}

func TestARelativeGitdirFileIsFollowed(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	writeRepo(t, real, `[remote "origin"]
	url = https://git.drupalcode.org/security/x-security.git
`)
	checkout := filepath.Join(root, "checkout")
	if err := os.MkdirAll(checkout, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, ".git"), []byte("gitdir: ../real/.git"), 0o600); err != nil {
		t.Fatal(err)
	}
	// An absolute commondir is read as it stands.
	if err := os.WriteFile(filepath.Join(real, ".git", "commondir"),
		[]byte(filepath.Join(real, ".git")), 0o600); err != nil {
		t.Fatal(err)
	}

	if PrivateForkRemote(checkout) == "" {
		t.Error("a relative gitdir file was not followed")
	}
}

func TestAMalformedGitFileIsNoRepository(t *testing.T) {
	checkout := t.TempDir()
	if err := os.WriteFile(filepath.Join(checkout, ".git"), []byte("not a gitdir line"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := PrivateForkRemote(checkout); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestAnUnreadableGitFileIsNoRepository(t *testing.T) {
	checkout := t.TempDir()
	// A directory where the gitdir file would be: Stat says it is there,
	// reading it as a file fails.
	if err := os.MkdirAll(filepath.Join(checkout, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := gitDirFromFile(filepath.Join(checkout, ".git"), checkout); got != "" {
		t.Errorf("got %q", got)
	}
}
