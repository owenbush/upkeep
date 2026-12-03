package gitlab

import (
	"strings"
	"testing"
)

// A ref resolves to the full SHA, addressed as one escaped path segment so a
// branch name with a slash is not read as a path.
func TestCommitSHAResolvesARef(t *testing.T) {
	client, transport := clientWith("", ok(`{"id":"5eddb0a80c762e51c0f31610a0e9b251e1a2418c"}`))

	sha, failure := client.CommitSHA(pathauto(t), "feature/x")
	if failure != nil || sha != "5eddb0a80c762e51c0f31610a0e9b251e1a2418c" {
		t.Errorf("got %q (%v)", sha, failure)
	}
	if url := transport.urls()[0]; !strings.HasSuffix(url, "/projects/11/repository/commits/feature%2Fx") {
		t.Errorf("requested %q", url)
	}
}

func TestCommitSHARefusesWhatIsNotACommit(t *testing.T) {
	for name, body := range map[string]reply{
		"missing":     {status: 404, body: `{"message":"404 Commit Not Found"}`},
		"a list":      ok(`[]`),
		"with no SHA": ok(`{"title":"x"}`),
	} {
		client, _ := clientWith("", body)
		if _, failure := client.CommitSHA(pathauto(t), "2.0.x"); failure == nil {
			t.Errorf("%s: answered", name)
		}
	}
}

// The latest pipeline on a commit, addressed to the project it ran in — the
// project itself when GitLab does not say.
func TestCommitPipelineIsTheLatestOnTheCommit(t *testing.T) {
	client, transport := clientWith("",
		ok(`[{"id":9,"status":"success","sha":"abc"}]`),
		ok(`[{"id":10,"status":"failed","project_id":250962}]`),
		ok(`[]`),
	)

	pipeline, failure := client.CommitPipeline(pathauto(t), "abc")
	if failure != nil || pipeline == nil || pipeline.ID != 9 || pipeline.ProjectID != 11 {
		t.Fatalf("got %+v (%v)", pipeline, failure)
	}
	url := transport.urls()[0]
	if !strings.Contains(url, "/projects/11/pipelines?") || !strings.Contains(url, "sha=abc") {
		t.Errorf("requested %q", url)
	}

	pipeline, _ = client.CommitPipeline(pathauto(t), "def")
	if pipeline == nil || pipeline.ProjectID != 250962 {
		t.Errorf("got %+v", pipeline)
	}

	if pipeline, failure := client.CommitPipeline(pathauto(t), "ghi"); pipeline != nil || failure != nil {
		t.Errorf("no pipeline read as %+v (%v)", pipeline, failure)
	}
}

func TestAFailedPipelineReadIsTheFailure(t *testing.T) {
	client, _ := clientWith("", reply{status: 500, body: `{"message":"500"}`})

	if _, failure := client.CommitPipeline(pathauto(t), "abc"); failure == nil {
		t.Error("a failed read answered")
	}
}
