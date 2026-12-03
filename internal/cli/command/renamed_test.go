package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/owenbush/upkeep/internal/workflow"
)

// The names the v1.0.0 release candidates shipped, and what each is now (#97).
var renamedCommands = map[string]string{
	"start":      "issue:start",
	"publish":    "issue:publish",
	"notes":      "release:notes",
	"review":     "mr:review",
	"checkout":   "mr:checkout",
	"merge":      "mr:merge",
	"needs-work": "mr:needs-work",
	"dev":        "env:dev",
	"exec":       "env:exec",
	// Plural lists, singular namespaces: modules lists, module:* acts.
	"modules:add":     "module:add",
	"modules:track":   "module:cores",
	"modules:untrack": "module:remove",
}

// Each old name is still a command, hidden, and the same command as the new
// one: the same flags, so a gate (--yes) or a refusal (merge has none) cannot
// differ between the two spellings.
func TestEveryOldNameIsAHiddenCopyOfTheNewOne(t *testing.T) {
	byName := map[string]*cobra.Command{}
	for _, command := range NewRootFor(noVolumes{}, noSizer).Commands() {
		byName[command.Name()] = command
	}

	for oldName, newName := range renamedCommands {
		old, current := byName[oldName], byName[newName]
		if old == nil || current == nil {
			t.Errorf("%s -> %s: missing (%v, %v)", oldName, newName, old != nil, current != nil)

			continue
		}
		if !old.Hidden || current.Hidden {
			t.Errorf("%s hidden=%t, %s hidden=%t", oldName, old.Hidden, newName, current.Hidden)
		}
		if flagNames(old) != flagNames(current) {
			t.Errorf("%s and %s have different flags:\n  %s\n  %s",
				oldName, newName, flagNames(old), flagNames(current))
		}
		if !strings.HasPrefix(old.Use, oldName+" ") && old.Use != oldName {
			t.Errorf("%s's usage line is %q", oldName, old.Use)
		}
	}
}

// Running an old name says the new one, on stderr, before doing anything —
// here, before refusing a cockpit that is not one.
func TestAnOldNameSaysTheNewOneOnStderr(t *testing.T) {
	notACockpit := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notACockpit, []byte("x"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	for oldName, newName := range renamedCommands {
		args := []string{oldName, "pathauto", "1", "--cockpit=" + notACockpit}
		switch oldName {
		case "merge":
			args = []string{oldName, "--fast-lane", "--cockpit=" + notACockpit}
		case "notes", "dev", "modules:untrack", "modules:track":
			args = []string{oldName, "pathauto", "--cockpit=" + notACockpit}
		case "modules:add":
			args = []string{oldName, "--cockpit=" + notACockpit}
		case "exec":
			args = []string{oldName, "pathauto", "--cockpit=" + notACockpit, "--", "true"}
		}

		code, stdout, stderr := invoke(t, args...)

		want := "`upkeep " + oldName + "` is now `upkeep " + newName + "`"
		if !strings.Contains(stderr, want) {
			t.Errorf("%s: stderr does not say %q: %q", oldName, want, stderr)
		}
		if strings.Contains(stdout, "is now") {
			t.Errorf("%s: the warning reached stdout: %q", oldName, stdout)
		}
		if code == workflow.OK {
			t.Errorf("%s: a cockpit that is not one was accepted", oldName)
		}
	}
}

// The command reference and help list the new names only.
func TestHelpListsOnlyTheNewNames(t *testing.T) {
	_, stdout, _ := invoke(t, "--help")

	for oldName, newName := range renamedCommands {
		if !strings.Contains(stdout, "\n  "+newName+" ") {
			t.Errorf("help does not list %s", newName)
		}
		if strings.Contains(stdout, "\n  "+oldName+" ") {
			t.Errorf("help still lists %s", oldName)
		}
	}
	if strings.Contains(stdout, "api:probe") {
		t.Error("help lists api:probe, which is hidden")
	}
}

func flagNames(cmd *cobra.Command) string {
	names := []string{}
	cmd.Flags().VisitAll(func(flag *pflag.Flag) { names = append(names, flag.Name) })

	return strings.Join(names, ",")
}
