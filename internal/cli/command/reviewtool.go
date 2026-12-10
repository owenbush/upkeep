package command

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/workflow"
)

// ReviewOpener opens a merge request in a review tool and returns when the
// review is finished.
type ReviewOpener interface {
	Open(request adapter.ReviewRequest) error
}

// defaultReviewPath is where a merge request's review is kept: written there
// by mr:diff --review and read from there by mr:comment, so neither needs
// telling. Keyed by the project's machine name, which is what the module
// argument resolves to whether or not it is registered.
func defaultReviewPath(where *cockpit.Cockpit, projectPath string, iid int) string {
	return filepath.Join(where.ReviewsPath(), path.Base(projectPath), fmt.Sprintf("mr-%d.xml", iid))
}

// runMrReviewInTool is mr:diff --review: the merge request opened in
// self-review, the comments saved where mr:comment will read them.
//
// The review is of the merge request's exact diff_refs, so the file records
// which version it was of, and mr:comment refuses it once the merge request
// has moved on.
func runMrReviewInTool(
	cmd *cobra.Command, clients cli.GitlabClients, reviews ReviewOpener, moduleName, rawIID string,
) (int, error) {
	if reviews == nil {
		return 0, fmt.Errorf("this build of upkeep cannot open a review tool")
	}
	where, err := cli.Cockpit(cmd)
	if err != nil {
		return 0, err
	}
	projectPath, err := resolveProjectPath(cmd, moduleName)
	if err != nil {
		return 0, err
	}
	iid, err := cli.MrIID(rawIID)
	if err != nil {
		return 0, err
	}

	client := cli.ReadingClient(cmd, clients)
	project, failure := client.Project(projectPath)
	if failure != nil {
		return 0, fmt.Errorf("%s could not be read: %s", projectPath, failure.Message)
	}
	mergeRequest, failure := client.MergeRequest(*project, iid)
	if failure != nil {
		return 0, fmt.Errorf("MR !%d of %s could not be read: %s", iid, projectPath, failure.Message)
	}
	if mergeRequest.DiffBaseSHA == "" || mergeRequest.DiffHeadSHA == "" {
		return 0, fmt.Errorf("GitLab did not say which commits MR !%d's diff is between", iid)
	}

	name := path.Base(project.PathWithNamespace)
	output := cli.Flag(cmd, "output")
	if output == "" {
		output = defaultReviewPath(where, projectPath, iid)
	}

	cli.Progressf(cmd, "Opening MR !%d (%s) in self-review. Finish the review there to save it.",
		iid, shortSHA(mergeRequest.DiffHeadSHA))
	if err := reviews.Open(adapter.ReviewRequest{
		FetchURL:   adapter.HTTPSURL(project.PathWithNamespace),
		Repository: filepath.Join(where.ReviewCachePath(), name),
		IID:        iid,
		BaseSHA:    mergeRequest.DiffBaseSHA,
		HeadSHA:    mergeRequest.DiffHeadSHA,
		Output:     output,
	}); err != nil {
		return 0, err
	}

	if _, err := os.Stat(output); err != nil {
		cli.Progressf(cmd, "No review was saved: self-review writes the file when the review is finished.")

		return workflow.OK, nil
	}

	// The --from is only named when the review is somewhere mr:comment would
	// not look by itself.
	from := ""
	if output != defaultReviewPath(where, projectPath, iid) {
		from = " --from " + output
	}
	cli.Progressf(cmd, "Review saved. See what would be posted, then post it:\n"+
		"  upkeep mr:comment %s %d%s --dry-run\n"+
		"  upkeep mr:comment %s %d%s", moduleName, iid, from, moduleName, iid, from)
	cli.Println(cmd, output)

	return workflow.OK, nil
}
