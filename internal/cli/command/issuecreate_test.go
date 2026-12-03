package command

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/workflow"
)

// issueGitlab serves helper's project and takes new issues.
type issueGitlab struct {
	server *httptest.Server

	mu      sync.Mutex
	created []string
	status  int
}

func anIssueGitlab(t *testing.T) *issueGitlab {
	t.Helper()

	scene := &issueGitlab{status: http.StatusCreated}
	scene.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/issues"):
			body, _ := io.ReadAll(r.Body)
			scene.mu.Lock()
			scene.created = append(scene.created, string(body))
			scene.mu.Unlock()
			w.WriteHeader(scene.status)
			if scene.status != http.StatusCreated {
				_, _ = w.Write([]byte(`{"message":"403 Forbidden"}`))

				return
			}
			_, _ = w.Write([]byte(`{"iid":3619180,"title":"t","state":"opened",` +
				`"web_url":"https://git.drupalcode.org/project/helper/-/work_items/3619180"}`))
		case strings.Contains(r.URL.EscapedPath(), "nowhere"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"404 Project Not Found"}`))
		case strings.Contains(r.URL.Path, "/projects/"):
			_, _ = w.Write([]byte(`{"id":7,"path":"helper","path_with_namespace":"project/helper",` +
				`"web_url":"https://git.drupalcode.org/project/helper"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(scene.server.Close)

	return scene
}

// readOnlyClients reads and has no credential to write with.
type readOnlyClients struct{ client *gitlab.Client }

func (c readOnlyClients) ReadOnly(gitlab.Report) *gitlab.Client { return c.client }

func (c readOnlyClients) Authenticated(gitlab.Report) (*gitlab.Client, error) {
	return nil, errors.New("no GitLab token is configured")
}

// runIssueCreateCommand runs issue:create with helper on GitLab, pathauto on
// drupal.org, and anything else unknown.
func runIssueCreateCommand(
	t *testing.T, scene *issueGitlab, clients cli.GitlabClients, prompt scriptedPrompt, args ...string,
) (int, string, string) {
	t.Helper()

	at := 0
	prompt.at = &at
	if clients == nil {
		clients = scriptedClients{client: gitlab.NewClient(nil, "a-token", scene.server.URL+"/api/v4", scene.server.URL)}
	}

	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: clients,
		Issues:  scriptedIssues{onGitLab: map[string]bool{"helper": true, "pathauto": false}},
		Prompts: func(*cobra.Command) cli.Prompt { return prompt },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	})

	return invokeWith(t, root, append([]string{"issue:create"}, args...)...)
}

// On GitLab: shown, asked, created, and the URL is the payload.
func TestIssueCreateOpensAGitLabIssue(t *testing.T) {
	scene := anIssueGitlab(t)
	asked := []string{}

	code, stdout, stderr := runIssueCreateCommand(t, scene, nil,
		scriptedPrompt{interactive: true, answers: []string{"yes"}, asked: &asked},
		"helper", "--title", "Add a widget", "--body", "Because dates.", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	if stdout != "https://git.drupalcode.org/project/helper/-/work_items/3619180\n" {
		t.Errorf("stdout %q", stdout)
	}
	if len(scene.created) != 1 || !strings.Contains(scene.created[0], `"title":"Add a widget"`) ||
		!strings.Contains(scene.created[0], `"description":"Because dates."`) {
		t.Errorf("created %v", scene.created)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], "Create this issue on project/helper?") {
		t.Errorf("asked %v", asked)
	}
	for _, expected := range []string{"Title: Add a widget", "    Because dates.", "Created #3619180."} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
}

// The default answer creates nothing; so does a dry run, which needs nobody
// there and no token.
func TestIssueCreateCreatesNothingUnlessAnswered(t *testing.T) {
	scene := anIssueGitlab(t)

	code, stdout, stderr := runIssueCreateCommand(t, scene, nil,
		scriptedPrompt{interactive: true, answers: []string{""}},
		"helper", "--title", "x", "--cockpit="+aDashboardCockpit(t))
	if code != workflow.OK || stdout != "" || !strings.Contains(stderr, "Nothing was created.") {
		t.Errorf("declined: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = runIssueCreateCommand(t, scene, readOnlyClients{client: gitlab.NewClient(
		nil, "", scene.server.URL+"/api/v4", scene.server.URL)}, scriptedPrompt{},
		"helper", "--title", "x", "--dry-run", "--cockpit="+aDashboardCockpit(t))
	if code != workflow.OK || stdout != "" || !strings.Contains(stderr, "Body:  (none)") ||
		!strings.Contains(stderr, "nothing was created") {
		t.Errorf("dry run: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	if len(scene.created) != 0 {
		t.Errorf("created %v", scene.created)
	}
}

// Nobody to confirm is refused before the credential is asked for, and no
// credential is refused before anything is created.
func TestIssueCreateRefusesWithNobodyThereOrNoToken(t *testing.T) {
	scene := anIssueGitlab(t)
	reading := readOnlyClients{client: gitlab.NewClient(nil, "", scene.server.URL+"/api/v4", scene.server.URL)}

	code, _, stderr := runIssueCreateCommand(t, scene, reading, scriptedPrompt{},
		"helper", "--title", "x", "--cockpit="+aDashboardCockpit(t))
	if code != workflow.Infrastructure || !strings.Contains(stderr, "no terminal here to confirm at") ||
		strings.Contains(stderr, "token") {
		t.Errorf("no terminal: exit %d, stderr %q", code, stderr)
	}

	code, _, stderr = runIssueCreateCommand(t, scene, reading, scriptedPrompt{},
		"helper", "--title", "x", "--yes", "--cockpit="+aDashboardCockpit(t))
	if code != workflow.Infrastructure || !strings.Contains(stderr, "no GitLab token") {
		t.Errorf("no token: exit %d, stderr %q", code, stderr)
	}

	if len(scene.created) != 0 {
		t.Errorf("created %v", scene.created)
	}
}

func TestIssueCreateReportsARefusal(t *testing.T) {
	scene := anIssueGitlab(t)
	scene.status = http.StatusForbidden

	code, stdout, stderr := runIssueCreateCommand(t, scene, nil, scriptedPrompt{},
		"helper", "--title", "x", "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.Infrastructure || stdout != "" || !strings.Contains(stderr, "creating the issue failed") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// On drupal.org nothing can be created: the link is the payload, the text is
// there to paste, nothing is gated — no terminal, no --yes — and nothing is
// written.
func TestIssueCreateOnDrupalOrgNamesTheProjectsForm(t *testing.T) {
	scene := anIssueGitlab(t)
	clients := scriptedClients{client: gitlab.NewClient(nil, "a-token", scene.server.URL+"/api/v4", scene.server.URL)}
	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: clients,
		Issues:  scriptedIssues{onGitLab: map[string]bool{"helper": false}},
		Prompts: noPrompts, Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	})

	code, stdout, stderr := invokeWith(t, root, "issue:create", "helper",
		"--title", "Alias cache", "--body", "Steps.", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || stdout != "https://www.drupal.org/node/add/project-issue/helper\n" {
		t.Errorf("exit %d, stdout %q", code, stdout)
	}
	for _, expected := range []string{"keeps its issues on drupal.org", "Title:\nAlias cache", "Issue summary:\nSteps."} {
		if !strings.Contains(stderr, expected) {
			t.Errorf("stderr is missing %q:\n%s", expected, stderr)
		}
	}
	if strings.Contains(stderr, "Warning") || len(scene.created) != 0 {
		t.Errorf("stderr %q, created %v", stderr, scene.created)
	}
}

// Not knowing where the issues are is said, never guessed silently.
func TestIssueCreateSaysWhenItCannotTellWhereIssuesAre(t *testing.T) {
	scene := anIssueGitlab(t)
	root := NewRoot(Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: gitlab.NewClient(nil, "", scene.server.URL+"/api/v4", scene.server.URL)},
		Issues:  scriptedIssues{},
		Prompts: noPrompts, Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	})

	code, stdout, stderr := invokeWith(t, root, "issue:create", "helper", "--title", "x",
		"--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || !strings.Contains(stdout, "project-issue/helper") ||
		!strings.Contains(stderr, "could not read where helper keeps its issues") ||
		!strings.Contains(stderr, "https://git.drupalcode.org/project/helper/-/issues/new") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestIssueCreateRefusesABadRequest(t *testing.T) {
	scene := anIssueGitlab(t)
	empty := filepath.Join(t.TempDir(), "empty.md")
	if err := os.WriteFile(empty, []byte("  \n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for name, scenario := range map[string]struct {
		args    []string
		expects string
	}{
		"no title":        {[]string{"helper"}, "needs a title"},
		"two bodies":      {[]string{"helper", "--title", "x", "--body", "a", "--body-file", empty}, "pass one"},
		"unreadable file": {[]string{"helper", "--title", "x", "--body-file", "/nonexistent/x.md"}, "could not read"},
		"empty file":      {[]string{"helper", "--title", "x", "--body-file", empty}, "is empty"},
		"no such project": {[]string{"nowhere/x", "--title", "x"}, "project lookup failed"},
	} {
		code, stdout, stderr := runIssueCreateCommand(t, scene, nil, scriptedPrompt{},
			append(scenario.args, "--yes", "--cockpit="+aDashboardCockpit(t))...)
		if code != workflow.Infrastructure || stdout != "" || !strings.Contains(stderr, scenario.expects) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, stdout, stderr)
		}
	}
	if len(scene.created) != 0 {
		t.Errorf("created %v", scene.created)
	}
}

// A body read from a file is sent as written, trimmed.
func TestIssueCreateReadsTheBodyFromAFile(t *testing.T) {
	scene := anIssueGitlab(t)
	file := filepath.Join(t.TempDir(), "issue.md")
	if err := os.WriteFile(file, []byte("\n## Problem\n\nIt breaks.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runIssueCreateCommand(t, scene, nil, scriptedPrompt{},
		"helper", "--title", "x", "--body-file", file, "--yes", "--cockpit="+aDashboardCockpit(t))

	if code != workflow.OK || len(scene.created) != 1 ||
		!strings.Contains(scene.created[0], `"description":"## Problem\n\nIt breaks."`) {
		t.Errorf("exit %d, created %v, stderr %q", code, scene.created, stderr)
	}
}
