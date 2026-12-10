package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/workflow"
)

const mrDiffBody = "diff --git a/src/A.php b/src/A.php\n--- a/src/A.php\n+++ b/src/A.php\n" +
	"@@ -1,2 +1,2 @@\n context\n-old\n+new\n"

// The diff is stdout and nothing else — byte for byte what GitLab sent, so it
// pipes into a viewer unchanged. A test's stdout is not a terminal, so no
// colour may appear.
func TestMrDiffPrintsGitlabsDiffAlone(t *testing.T) {
	code, stdout, stderr := runMrLogsAgainst(t, map[string]string{
		"/api/v4/projects/project%2Fpathauto":             mrLogsProject,
		"/api/v4/projects/11/merge_requests/12/raw_diffs": mrDiffBody,
	}, "mr:diff", "pathauto", "12")

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if stdout != mrDiffBody {
		t.Errorf("stdout %q", stdout)
	}
}

// No changes is said on stderr, not left as silence that reads like a fault.
func TestMrDiffSaysWhenThereAreNoChanges(t *testing.T) {
	code, stdout, stderr := runMrLogsAgainst(t, map[string]string{
		"/api/v4/projects/project%2Fpathauto":             mrLogsProject,
		"/api/v4/projects/11/merge_requests/12/raw_diffs": "",
	}, "mr:diff", "pathauto", "12")

	if code != workflow.OK || stdout != "" || !strings.Contains(stderr, "MR !12 has no changes") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// A diff that cannot be read is exit 2 naming the merge request, never an
// empty diff.
func TestMrDiffReportsAnUnreadableDiff(t *testing.T) {
	code, _, stderr := runMrLogsAgainst(t, map[string]string{
		"/api/v4/projects/project%2Fpathauto": mrLogsProject,
	}, "mr:diff", "pathauto", "12")

	if code != workflow.Infrastructure || !strings.Contains(stderr, "the diff of MR !12") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
}

// The MR number rule applies before anything is read.
func TestMrDiffRefusesANonNumber(t *testing.T) {
	code, _, _ := runMrLogsAgainst(t, map[string]string{}, "mr:diff", "pathauto", "!0")
	if code != workflow.Infrastructure {
		t.Errorf("exit %d", code)
	}
}

// patch:diff prints the chosen patch as downloaded, and needs no environment.
func TestPatchDiffPrintsTheChosenPatch(t *testing.T) {
	root := anEnvironmentCockpit(t)
	host, fetches := aPatchHost(t, aPatchDiff)
	issues := scriptedIssues{issues: []drupal.Issue{anIssueWith(host.URL, "fix-1.patch", "fix-2.patch")}}
	engine := aPatchingEngine()

	code, stdout, stderr := runPatchCommand(t, engine, issues, scriptedPrompt{},
		"patch:diff", "pathauto", "3597857", "--file=fix-1.patch", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if stdout != aPatchDiff {
		t.Errorf("stdout %q", stdout)
	}
	if *fetches != 1 {
		t.Errorf("fetched %d times", *fetches)
	}
	if len(engine.applied) != 0 {
		t.Errorf("it applied the patch: %+v", engine.applied)
	}
	if !strings.Contains(stderr, "fix-1.patch") {
		t.Errorf("stderr does not name the patch: %q", stderr)
	}
}

// The patch surface's refusals carry over: an unmatched --file is refused.
func TestPatchDiffRefusesAnUnknownFile(t *testing.T) {
	root := anEnvironmentCockpit(t)
	host, fetches := aPatchHost(t, aPatchDiff)
	issues := scriptedIssues{issues: []drupal.Issue{anIssueWith(host.URL, "fix-1.patch")}}

	code, _, _ := runPatchCommand(t, aPatchingEngine(), issues, scriptedPrompt{},
		"patch:diff", "pathauto", "3597857", "--file=nope.patch", "--cockpit="+root)

	if code != workflow.Infrastructure || *fetches != 0 {
		t.Errorf("exit %d, fetches %d", code, *fetches)
	}
}

// On a terminal, lines are coloured by prefix and the newline stays outside
// the colour; context lines are left alone.
func TestDiffLinesAreColouredByPrefix(t *testing.T) {
	palette := cli.NewPalette(true)
	cases := map[string]string{
		"+new\n":                 "\x1b[32m+new\x1b[0m\n",
		"-old\n":                 "\x1b[31m-old\x1b[0m\n",
		"@@ -1 +1 @@\n":          "\x1b[36m@@ -1 +1 @@\x1b[0m\n",
		"+++ b/x\n":              "\x1b[90m+++ b/x\x1b[0m\n",
		"--- a/x\n":              "\x1b[90m--- a/x\x1b[0m\n",
		"diff --git a/x b/x\n":   "\x1b[90mdiff --git a/x b/x\x1b[0m\n",
		"index 1..2 100644\n":    "\x1b[90mindex 1..2 100644\x1b[0m\n",
		" context\n":             " context\n",
		"+no newline at the end": "\x1b[32m+no newline at the end\x1b[0m",
	}
	for line, want := range cases {
		if got := paintDiffLine(palette, line); got != want {
			t.Errorf("%q painted as %q, want %q", line, got, want)
		}
	}
}

// Every refusal before the diff is read is exit 2 with nothing on stdout: a
// bad module name, an unreadable project.
func TestMrDiffRefusesBeforeReading(t *testing.T) {
	cases := map[string][]string{
		"not a module name":    {"mr:diff", "Not-A-Module", "12"},
		"an unreadable module": {"mr:diff", "pathauto", "12"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, stdout, _ := runMrLogsAgainst(t, map[string]string{}, args...)
			if code != workflow.Infrastructure || stdout != "" {
				t.Errorf("exit %d, stdout %q", code, stdout)
			}
		})
	}
}

// patch:diff's refusals: no cockpit registry to read, a module name that
// cannot be one, an issue that cannot be read, a patch that will not
// download, and an empty patch said on stderr.
func TestPatchDiffRefusals(t *testing.T) {
	host, _ := aPatchHost(t, aPatchDiff)
	empty, _ := aPatchHost(t, "")
	withPatch := scriptedIssues{issues: []drupal.Issue{anIssueWith(host.URL, "fix-1.patch")}}
	withEmpty := scriptedIssues{issues: []drupal.Issue{anIssueWith(empty.URL, "fix-1.patch")}}

	cases := map[string]struct {
		issues  IssueClients
		args    []string
		cockpit string
	}{
		"an unreadable registry":     {withPatch, []string{"pathauto", "3597857"}, "broken"},
		"not a module name":          {withPatch, []string{"Not-A-Module", "3597857"}, ""},
		"an unreadable issue":        {noIssues{}, []string{"pathauto", "3597857"}, ""},
		"not an issue number":        {withPatch, []string{"pathauto", "x"}, ""},
		"a patch that is not a diff": {withEmpty, []string{"pathauto", "3597857"}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			root := anEnvironmentCockpit(t)
			if tc.cockpit == "broken" {
				if err := os.WriteFile(filepath.Join(root, "registry.yml"), []byte("modules: [\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			args := append(append([]string{"patch:diff"}, tc.args...), "--cockpit="+root)
			code, stdout, _ := runPatchCommand(t, aPatchingEngine(), tc.issues, scriptedPrompt{}, args...)
			if code != workflow.Infrastructure || stdout != "" {
				t.Errorf("exit %d, stdout %q", code, stdout)
			}
		})
	}
}

// A diff without a trailing newline still ends the output on one, so a
// shell prompt does not land on its last line.
func TestADiffWithoutATrailingNewlineIsEnded(t *testing.T) {
	code, stdout, _ := runMrLogsAgainst(t, map[string]string{
		"/api/v4/projects/project%2Fpathauto":             mrLogsProject,
		"/api/v4/projects/11/merge_requests/12/raw_diffs": "+new",
	}, "mr:diff", "pathauto", "12")

	if code != workflow.OK || stdout != "+new\n" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
}
