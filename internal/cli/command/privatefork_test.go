package command

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/workflow"
)

const forkURL = "https://git.drupalcode.org/security/3555555-mymodule-security.git"

// inCheckout makes the commands under test run from a checkout whose remote is
// remoteURL, and puts the working directory back afterwards.
func inCheckout(t *testing.T, remoteURL string) {
	t.Helper()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[remote \"origin\"]\n\turl = " + remoteURL + "\n"
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	previous := workingDirectory
	workingDirectory = func() (string, error) { return dir, nil }
	t.Cleanup(func() { workingDirectory = previous })
}

// allCommands is the whole tree, hidden aliases included: an old name is as
// able to act in public as the new one.
func allCommands(root *cobra.Command) []*cobra.Command {
	var all []*cobra.Command
	for _, cmd := range root.Commands() {
		all = append(all, cmd)
		all = append(all, allCommands(cmd)...)
	}

	return all
}

// Pinned by name, so a new outward command is a decision someone sees here
// rather than something the predicate happens to catch or miss.
func TestTheGuardCoversExactlyTheOutwardCommands(t *testing.T) {
	var guarded []string
	for _, cmd := range allCommands(NewRootFor(noVolumes{}, noSizer)) {
		if outward(cmd) {
			guarded = append(guarded, cmd.Name())
		}
	}
	sort.Strings(guarded)

	want := []string{"issue:create", "issue:publish", "mr:comment", "mr:merge", "mr:needs-work",
		"release", "merge", "needs-work", "publish"}
	for _, action := range drupalorgActions {
		if action.posts {
			want = append(want, action.name)
		}
	}
	sort.Strings(want)

	if strings.Join(guarded, " ") != strings.Join(want, " ") {
		t.Errorf("guarded:\n  %v\nwant:\n  %v", guarded, want)
	}
}

func TestEveryOutwardCommandRefusesInAPrivateFork(t *testing.T) {
	inCheckout(t, forkURL)

	checked := 0
	for _, cmd := range allCommands(NewRootFor(noVolumes{}, noSizer)) {
		if !outward(cmd) {
			continue
		}
		checked++

		var stderr bytes.Buffer
		cmd.SetErr(&stderr)
		cmd.SetOut(&bytes.Buffer{})

		// Called directly, past argument validation, because the refusal
		// must come before the command does anything with what it was given.
		err := cmd.RunE(cmd, []string{"mymodule", "1"})

		var exit cli.Exit
		if !errors.As(err, &exit) || exit.Code != workflow.Infrastructure {
			t.Errorf("%s: got %v, want exit %d", cmd.Name(), err, workflow.Infrastructure)
		}
		if !strings.Contains(stderr.String(), "private security fork") ||
			!strings.Contains(stderr.String(), "`upkeep "+cmd.Name()+"`") {
			t.Errorf("%s did not say why: %q", cmd.Name(), stderr.String())
		}
		// And what can be run here instead.
		if !strings.Contains(stderr.String(), "upkeep security:check") ||
			!strings.Contains(stderr.String(), "upkeep security:release, which the maintainer runs") {
			t.Errorf("%s did not name security:check and security:release: %q", cmd.Name(), stderr.String())
		}
		// The URL names the module and the issue; only the remote's name is said.
		if strings.Contains(stderr.String(), "3555555") || strings.Contains(stderr.String(), "mymodule-security") {
			t.Errorf("%s printed the fork's address: %q", cmd.Name(), stderr.String())
		}
	}
	if checked < 9 {
		t.Fatalf("only %d outward commands were checked", checked)
	}
}

// Through the whole tree, as somebody would run it, and with --yes, which must
// not get past this refusal.
func TestNoFlagGetsPastTheRefusal(t *testing.T) {
	inCheckout(t, forkURL)

	root := NewRootFor(noVolumes{}, noSizer)
	root.SetArgs([]string{"mr:comment", "mymodule", "5", "--yes"})
	var stderr bytes.Buffer
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&stderr)

	if code := cli.Execute(root, &stderr); code != workflow.Infrastructure {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "private security fork") {
		t.Errorf("got %q", stderr.String())
	}
}

// Reading is what an agent in a security checkout should be able to do.
func TestALocalCommandStillRunsInAPrivateFork(t *testing.T) {
	inCheckout(t, forkURL)

	root := NewRootFor(noVolumes{}, noSizer)
	root.SetArgs([]string{"version"})
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)

	if code := cli.Execute(root, &stderr); code != workflow.OK {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestAPublicCheckoutIsNotRefused(t *testing.T) {
	inCheckout(t, "https://git.drupalcode.org/project/mymodule.git")

	cmd := &cobra.Command{Use: "mr:merge"}
	if err := privateForkRefusal(cmd); err != nil {
		t.Errorf("refused in a public checkout: %v", err)
	}
}

func TestAnUnreadableWorkingDirectoryIsNotARefusal(t *testing.T) {
	previous := workingDirectory
	workingDirectory = func() (string, error) { return "", errors.New("gone") }
	t.Cleanup(func() { workingDirectory = previous })

	if err := privateForkRefusal(&cobra.Command{Use: "mr:merge"}); err != nil {
		t.Errorf("got %v", err)
	}
}

// Outside a security checkout the wrapped command is the command: it reaches
// its own first check, which here is the argument it was given.
func TestTheGuardPassesThroughOutsideAPrivateFork(t *testing.T) {
	inCheckout(t, "https://git.drupalcode.org/project/mymodule.git")

	root := NewRootFor(noVolumes{}, noSizer)
	root.SetArgs([]string{"mr:comment", "mymodule", "not-a-number"})
	var stderr bytes.Buffer
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&stderr)

	_ = cli.Execute(root, &stderr)
	if strings.Contains(stderr.String(), "private security fork") {
		t.Errorf("refused outside a security checkout: %q", stderr.String())
	}
	if stderr.Len() == 0 {
		t.Error("the command itself did not run")
	}
}
