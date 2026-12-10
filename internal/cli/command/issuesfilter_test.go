package command

import (
	"strconv"
	"strings"
	"testing"

	"github.com/owenbush/upkeep/internal/drupal"
	"github.com/owenbush/upkeep/internal/workflow"
)

// aVariedQueue differs on every field a filter reads, one issue per value, so
// each filter keeps a set no other filter would.
func aVariedQueue() []drupal.Issue {
	return []drupal.Issue{
		{
			Nid: 3200001, Title: "Alias generation breaks on long titles",
			Status: drupal.StatusActive, Priority: priorityMajor,
			Version: "2.0.x-dev", Category: "Bug report",
		},
		{
			Nid: 3200002, Title: "Cache aliases per language",
			Status: drupal.StatusNeedsReview, Priority: priorityNormal,
			Version: "2.0.5", Category: "Feature request",
		},
		{
			Nid: 3200003, Title: "Drupal 12 compatibility",
			Status: drupal.StatusRtbc, Priority: priorityCritical,
			Version: "8.x-1.x-dev", Category: "Task",
		},
		{
			Nid: 3200004, Title: "Document the token browser",
			Status: drupal.StatusNeedsWork, Priority: priorityNormal,
			Category: "Task",
		},
	}
}

// listedNids runs issues with the flags and returns which of the varied
// queue's issues the table printed.
func listedNids(t *testing.T, flags ...string) []string {
	t.Helper()

	root := aDashboardCockpit(t)
	server := aQuietGitlab(t)
	args := append([]string{"issues", "pathauto", "--cockpit=" + root}, flags...)

	code, stdout, stderr := runIssuesCommand(t,
		scriptedIssues{issues: aVariedQueue()}, scriptedClients{client: gitlabClientFor(server)}, args...)
	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}

	listed := []string{}
	for _, issue := range aVariedQueue() {
		nid := "#" + strconv.Itoa(issue.Nid)
		for _, line := range strings.Split(stdout, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), nid) {
				listed = append(listed, nid)
			}
		}
	}

	return listed
}

func TestIssuesFiltersEachWayAndInCombination(t *testing.T) {
	cases := map[string]struct {
		flags []string
		want  []string
	}{
		"every word of the search, any case, any order": {
			[]string{"--search=TITLES alias"}, []string{"#3200001"},
		},
		"a search word matching part of a title word": {
			[]string{"--search=alias"}, []string{"#3200001", "#3200002"},
		},
		"a release line, whatever the version field says on it": {
			[]string{"--branch=2.0.x"}, []string{"#3200001", "#3200002"},
		},
		"a branch given in drupal.org's -dev spelling": {
			[]string{"--branch=8.x-1.x-dev"}, []string{"#3200003"},
		},
		"one category": {
			[]string{"--category=task"}, []string{"#3200003", "#3200004"},
		},
		"several priorities, comma-separated": {
			[]string{"--priority=critical,major"}, []string{"#3200001", "#3200003"},
		},
		"several categories, repeated": {
			[]string{"--category=bug", "--category=Feature"}, []string{"#3200001", "#3200002"},
		},
		"filters combine as and": {
			[]string{"--branch=2.0.x", "--priority=normal"}, []string{"#3200002"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := listedNids(t, tc.flags...)
			if strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("%v listed %v, want %v", tc.flags, got, tc.want)
			}
		})
	}
}

// Several statuses are one scan, and each asks for every status wearing that
// label.
func TestIssuesScansSeveralStatuses(t *testing.T) {
	root := aDashboardCockpit(t)
	server := aQuietGitlab(t)
	asked := &recordingIssues{scriptedIssues: scriptedIssues{issues: aQueue()}}

	code, _, stderr := runIssuesCommand(t, asked, scriptedClients{client: gitlabClientFor(server)},
		"issues", "pathauto", "--status=review,RTBC", "--status=review", "--cockpit="+root)

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if len(asked.scanned) != 2 ||
		!containsStatus(asked.scanned, drupal.StatusNeedsReview) || !containsStatus(asked.scanned, drupal.StatusRtbc) {
		t.Errorf("it scanned %v", asked.scanned)
	}
}

// A value nobody recognises is refused before the queue is read, naming the
// values that would work. It used to fall back to every open status, which
// printed the whole queue under a command line saying it had been narrowed.
func TestIssuesRefusesAFilterValueItDoesNotKnow(t *testing.T) {
	cases := map[string]string{
		"--status=needswork": "needs-work",
		"--category=bugs":    "bug, feature",
		"--priority=urgent":  "critical",
	}

	for flag, named := range cases {
		t.Run(flag, func(t *testing.T) {
			root := aDashboardCockpit(t)
			asked := &recordingIssues{scriptedIssues: scriptedIssues{issues: aQueue()}}

			code, stdout, stderr := runIssuesCommand(t, asked, scriptedClients{},
				"issues", "pathauto", flag, "--cockpit="+root)

			if code != workflow.Infrastructure {
				t.Errorf("exit %d, want %d", code, workflow.Infrastructure)
			}
			if asked.scanned != nil {
				t.Errorf("the queue was read: %v", asked.scanned)
			}
			if !strings.Contains(stderr, named) {
				t.Errorf("the refusal does not name %q:\n%s", named, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout: %q", stdout)
			}
		})
	}
}

// An issue with no version is on no stated line, so --branch drops it and
// says how many it dropped.
func TestIssuesSaysWhatBranchCouldNotPlace(t *testing.T) {
	root := aDashboardCockpit(t)
	server := aQuietGitlab(t)

	_, _, stderr := runIssuesCommand(t,
		scriptedIssues{issues: aVariedQueue()}, scriptedClients{client: gitlabClientFor(server)},
		"issues", "pathauto", "--branch=2.0.x", "--cockpit="+root)

	if !strings.Contains(stderr, "1 issue names no version") {
		t.Errorf("stderr:\n%s", stderr)
	}

	_, _, quiet := runIssuesCommand(t,
		scriptedIssues{issues: aVariedQueue()}, scriptedClients{client: gitlabClientFor(server)},
		"issues", "pathauto", "--cockpit="+root)
	if strings.Contains(quiet, "no version") {
		t.Errorf("warned without --branch:\n%s", quiet)
	}
}

// The version is shown, so what --branch matches on is visible.
func TestIssuesShowsEachIssuesVersion(t *testing.T) {
	root := aDashboardCockpit(t)
	server := aQuietGitlab(t)

	_, stdout, _ := runIssuesCommand(t,
		scriptedIssues{issues: aVariedQueue()}, scriptedClients{client: gitlabClientFor(server)},
		"issues", "pathauto", "--cockpit="+root)

	if !strings.Contains(stdout, "VERSION") {
		t.Errorf("no VERSION header:\n%s", stdout)
	}
	if row := rowFor(t, stdout, "#3200003"); !strings.Contains(row, " 8.x-1.x ") {
		t.Errorf("the -dev suffix is not dropped: %q", row)
	}
	if row := rowFor(t, stdout, "#3200002"); !strings.Contains(row, " 2.0.5 ") {
		t.Errorf("version missing: %q", row)
	}
}
