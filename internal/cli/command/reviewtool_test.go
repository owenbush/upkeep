package command

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/workflow"
)

// fakeReviews records the review it was asked to open, and saves the file
// when told to, as finishing a review in the tool would.
type fakeReviews struct {
	asked *adapter.ReviewRequest
	save  bool
	err   error
}

func (f *fakeReviews) Open(request adapter.ReviewRequest) error {
	f.asked = &request
	if f.err != nil {
		return f.err
	}
	if f.save {
		if err := os.MkdirAll(filepath.Dir(request.Output), 0o700); err != nil {
			return err
		}

		return os.WriteFile(request.Output, []byte("<review/>"), 0o600)
	}

	return nil
}

func runReviewInTool(t *testing.T, scene *commentGitlab, reviews ReviewOpener, root string, args ...string) (int, string, string) {
	t.Helper()

	surface := Surface{
		Engines: &fakeFactory{engine: &fakeEngine{}},
		Clients: scriptedClients{client: gitlab.NewClient(nil, "", scene.server.URL+"/api/v4", scene.server.URL)},
		Issues:  scriptedIssues{},
		Prompts: func(*cobra.Command) cli.Prompt { return scriptedPrompt{} },
		Volumes: noVolumes{}, Sizer: noSizer, Browser: cli.NoBrowser{},
	}
	if reviews != nil {
		surface.Reviews = reviews
	}

	// A test naming its own cockpit gets that one, rather than having it
	// overridden by the one appended here.
	for _, arg := range args {
		if strings.HasPrefix(arg, "--cockpit") {
			return invokeWith(t, NewRoot(surface), append([]string{"mr:diff"}, args...)...)
		}
	}

	return invokeWith(t, NewRoot(surface), append([]string{"mr:diff"}, append(args, "--cockpit="+root)...)...)
}

// The merge request is opened at its exact diff_refs, the review lands under
// the cockpit, and the next commands are named with its path.
func TestMrDiffReviewOpensTheMergeRequestInTheTool(t *testing.T) {
	scene := aCommentGitlab(t)
	root := aDashboardCockpit(t)
	reviews := &fakeReviews{save: true}

	code, stdout, stderr := runReviewInTool(t, scene, reviews, root, "sdc_showcase", "5", "--review")

	if code != workflow.OK {
		t.Fatalf("exit %d (%s)", code, stderr)
	}
	asked := reviews.asked
	if asked == nil {
		t.Fatal("nothing was opened")
	}
	resolved, _ := filepath.EvalSymlinks(root)
	wantOutput := filepath.Join(resolved, "reviews", "sdc_showcase", "mr-5.xml")
	if asked.FetchURL != "https://git.drupalcode.org/project/sdc_showcase.git" || asked.IID != 5 ||
		asked.BaseSHA != "396ef72865bf" || asked.HeadSHA != commentHead ||
		asked.Repository != filepath.Join(resolved, "cache", "review", "sdc_showcase") || asked.Output != wantOutput {
		t.Errorf("asked %+v", asked)
	}
	if stdout != wantOutput+"\n" {
		t.Errorf("stdout %q", stdout)
	}
	// Saved where mr:comment looks by itself, so the commands need no --from.
	if !strings.Contains(stderr, "  upkeep mr:comment sdc_showcase 5 --dry-run\n") ||
		strings.Contains(stderr, "--from") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

// --output puts it elsewhere; an abandoned review saves nothing and says so.
func TestMrDiffReviewElsewhereOrAbandoned(t *testing.T) {
	scene := aCommentGitlab(t)
	output := filepath.Join(t.TempDir(), "mine.xml")
	reviews := &fakeReviews{}

	code, stdout, stderr := runReviewInTool(t, scene, reviews, aDashboardCockpit(t),
		"sdc_showcase", "5", "--review", "--output", output)

	if code != workflow.OK || stdout != "" || reviews.asked.Output != output ||
		!strings.Contains(stderr, "No review was saved") {
		t.Errorf("exit %d, stdout %q, asked %+v:\n%s", code, stdout, reviews.asked, stderr)
	}
}

// A review saved somewhere else names itself in the commands.
func TestMrDiffReviewSavedElsewhereIsNamed(t *testing.T) {
	scene := aCommentGitlab(t)
	output := filepath.Join(t.TempDir(), "mine.xml")

	code, stdout, stderr := runReviewInTool(t, scene, &fakeReviews{save: true}, aDashboardCockpit(t),
		"sdc_showcase", "5", "--review", "--output", output)

	if code != workflow.OK || stdout != output+"\n" ||
		!strings.Contains(stderr, "upkeep mr:comment sdc_showcase 5 --from "+output+" --dry-run") {
		t.Errorf("exit %d, stdout %q:\n%s", code, stdout, stderr)
	}
}

// Each refusal is exit 2 and opens nothing.
func TestMrDiffReviewRefusals(t *testing.T) {
	cases := map[string]struct {
		reviews ReviewOpener
		setup   func(*commentGitlab)
		args    []string
		says    string
	}{
		"--output without --review":   {&fakeReviews{}, nil, []string{"sdc_showcase", "5", "--output", "x.xml"}, "goes with --review"},
		"a build with no review tool": {nil, nil, []string{"sdc_showcase", "5", "--review"}, "cannot open a review tool"},
		"not a module name":           {&fakeReviews{}, nil, []string{"Not-A-Module", "5", "--review"}, "machine name"},
		"no cockpit to keep it in":    {&fakeReviews{}, nil, []string{"sdc_showcase", "5", "--review", "--cockpit="}, "empty --cockpit"},
		"not a merge request":         {&fakeReviews{}, nil, []string{"sdc_showcase", "!0", "--review"}, "positive integer"},
		"a project GitLab lacks":      {&fakeReviews{}, nil, []string{"nowhere", "5", "--review"}, "could not be read"},
		"a merge request it lacks":    {&fakeReviews{}, nil, []string{"sdc_showcase", "6", "--review"}, "MR !6"},
		"no diff refs": {&fakeReviews{}, func(s *commentGitlab) { s.noRefs = true },
			[]string{"sdc_showcase", "5", "--review"}, "which commits"},
		"the tool failing": {&fakeReviews{err: errors.New("self-review is not installed")}, nil,
			[]string{"sdc_showcase", "5", "--review"}, "not installed"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			scene := aCommentGitlab(t)
			if tc.setup != nil {
				tc.setup(scene)
			}

			code, stdout, stderr := runReviewInTool(t, scene, tc.reviews, aDashboardCockpit(t), tc.args...)

			if code != workflow.Infrastructure || stdout != "" || !strings.Contains(stderr, tc.says) {
				t.Errorf("exit %d, stdout %q:\n%s", code, stdout, stderr)
			}
			if opener, ok := tc.reviews.(*fakeReviews); ok && name != "the tool failing" && opener.asked != nil {
				t.Errorf("opened %+v", opener.asked)
			}
		})
	}
}
