package command

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/check"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/report"
	"github.com/owenbush/upkeep/internal/results"
	"github.com/owenbush/upkeep/internal/workflow"
)

// NewCheck builds the check command: the module working copy as it stands.
//
// The same suite mr:check runs, against whatever the working copy is on, and
// caching **nothing**. That asymmetry is the point rather than an oversight.
// A cached verdict is keyed by a subject and a revision — a merge request and
// the SHA of its merge ref, a patch and its source URL — so the dashboard can
// tell a fresh pass from one about work that has since moved. A working copy
// has neither: it is mutable local state with no identity the next command
// could match against, and an entry keyed on a guess would put evidence in
// front of the fast-lane gate that nothing could ever invalidate.
//
// Bare, where mr:check and patch:check are namespaced, because it is the one
// that checks *your* work rather than somebody's contribution (#97). The
// release candidates' forms still work until 2.0: `check <module> <mr>` runs
// mr:check with a warning, and --working-copy is accepted and unneeded.
func NewCheck(engines adapter.Factory, clients cli.GitlabClients) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check <module>",
		Short: "Check the module working copy as it stands, through the full isolated check flow",
		Long: `Runs the full isolated check flow against whatever the module working copy is
on: after upkeep issue:start, or upkeep patch:promote, or your own edits.

  upkeep check pathauto
  upkeep check pathauto --version=11 --json

Needs no merge request and no GitLab token, and caches nothing: a working copy
has no revision the dashboard could match a verdict against. To check somebody's
merge request, use upkeep mr:check; a patch, upkeep patch:check.

Exits 0 all green, 1 a check failed, 2 it could not run at all. Needs base
artifacts for that core: upkeep base-artifacts:build --version=11.`,
		Args: cobra.RangeArgs(1, 2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesEnvironment,
		Credential: cli.CredentialNone,
		JSON:       true,
		Destroys:   "overwrites the database with --fixture",
		Fixture:    true,
	})
	cmd.Flags().Bool("working-copy", false, "Deprecated: checking the working copy is what check does")
	_ = cmd.Flags().MarkHidden("working-copy")
	addCheckFlags(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		if len(args) == 1 {
			return checkWorkingCopy(cmd, engines, args[0])
		}
		if cli.Switched(cmd, "working-copy") {
			return 0, fmt.Errorf(
				"give a merge request IID or --working-copy, not both: !%s names a specific branch to "+
					"fetch, while --working-copy means whatever the working copy already holds",
				args[1],
			)
		}
		cli.Warnf(cmd, "`upkeep check <module> <mr>` is now `upkeep mr:check <module> <mr>`. "+
			"The old form stops working in 2.0.")

		return checkMergeRequest(cmd, engines, clients, args[0], args[1])
	})

	return cmd
}

// NewMrCheck builds mr:check: one merge request through the full isolated
// flow.
//
// The single-merge-request workhorse: resolve the context, ensure the
// (module x core) environment, apply the merge request, optionally load a
// fixture, run the checks, report them, and cache the verdict where the
// dashboard and the fast-lane gate read it.
func NewMrCheck(engines adapter.Factory, clients cli.GitlabClients) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mr:check <module> <mr>",
		Short: "Run one merge request through the full isolated check flow",
		Long: `Runs one merge request through the full isolated flow: provision the
(module x core) environment, apply the MR, run every check, and cache the
result where the dashboard and the fast-lane gate read it.

  upkeep mr:check pathauto 12
  upkeep mr:check pathauto 12 --version=11
  upkeep mr:check pathauto 12 --fixture=sample-content

To check what you are working on yourself, use upkeep check <module>.

Exits 0 all green, 1 a check failed, 2 it could not run at all. Needs base
artifacts for that core: upkeep base-artifacts:build --version=11.`,
		Args: cobra.ExactArgs(2),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesEnvironment,
		Credential: cli.CredentialNone,
		JSON:       true,
		Destroys:   "force-updates the managed mr-<iid> branch, and overwrites the database with --fixture",
		Fixture:    true,
	})
	addCheckFlags(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		return checkMergeRequest(cmd, engines, clients, args[0], args[1])
	})

	return cmd
}

// addCheckFlags is the surface check and mr:check share.
func addCheckFlags(cmd *cobra.Command) {
	cmd.Flags().String("fixture", "",
		"Load this named fixture into the database before running checks")
	addMrSurface(cmd)
	cli.AddModuleCompletion(cmd)
	cli.AddJSON(cmd)
	cli.AddFixtureCompletion(cmd)
}

func checkMergeRequest(
	cmd *cobra.Command, engines adapter.Factory, clients cli.GitlabClients,
	moduleName, rawIID string,
) (int, error) {
	where, context, err := resolveMrContext(cmd, clients, moduleName, rawIID)
	if err != nil {
		return 0, err
	}
	describeContext(cmd, context, cli.Flag(cmd, cli.FlagVersion))

	engine, err := cli.Engine(cmd, engines, where)
	if err != nil {
		return 0, err
	}

	environment, err := ensureEnvironment(cmd, engine, context.Module, context.CoreMajor)
	if err != nil {
		return 0, err
	}

	cli.Progressf(cmd, "Merge request")
	if err := engine.ApplyMr(environment, context.MergeRequest); err != nil {
		return 0, err
	}

	if err := loadFixtureIfAsked(cmd, engine, environment); err != nil {
		return 0, err
	}

	cli.Progressf(cmd, "Checks")
	run, err := engine.RunChecks(environment, nil)
	if err != nil {
		return 0, err
	}

	cacheVerdict(cmd, where, context, run)

	if cli.WantsJSON(cmd) {
		return workflow.ForRun(run), emitCheckJSON(cmd, run, report.Subject{
			Kind:     "merge-request",
			Module:   context.Module.Name,
			Core:     context.CoreMajor,
			IID:      context.MergeRequest.IID,
			Revision: context.MergeRefSHA,
		})
	}

	renderCheckSummary(cmd, run)

	return workflow.ForRun(run), nil
}

// checkWorkingCopy runs the same suite against whatever the working copy is
// on.
//
// Deliberately touches neither GitLab nor drupal.org: the question this
// answers — "is what I have in front of me green?" — is one a maintainer has
// every right to ask offline, and on a branch no remote has heard of.
func checkWorkingCopy(cmd *cobra.Command, engines adapter.Factory, moduleName string) (int, error) {
	where, module, coreMajor, err := resolveSubject(cmd, moduleName)
	if err != nil {
		return 0, err
	}

	engine, err := cli.Engine(cmd, engines, where)
	if err != nil {
		return 0, err
	}

	environment, err := ensureEnvironment(cmd, engine, module, coreMajor)
	if err != nil {
		return 0, err
	}

	branch, err := describeWorkingCopy(cmd, engine, module, coreMajor)
	if err != nil {
		return 0, err
	}

	if err := loadFixtureIfAsked(cmd, engine, environment); err != nil {
		return 0, err
	}

	cli.Progressf(cmd, "Checks")
	run, err := engine.RunChecks(environment, nil)
	if err != nil {
		return 0, err
	}

	if cli.WantsJSON(cmd) {
		return workflow.ForRun(run), emitCheckJSON(cmd, run, report.Subject{
			Kind:   "working-copy",
			Module: module.Name,
			Core:   coreMajor,
			Branch: branch,
		})
	}

	renderCheckSummary(cmd, run)

	on := ""
	if branch != "" {
		on = " on " + branch
	}
	cli.Printf(cmd,
		"Checked the working copy%s. Nothing was cached: a working copy has no revision the "+
			"dashboard could tell fresh from stale.\n", on)

	return workflow.ForRun(run), nil
}

// describeWorkingCopy names the branch under test, and warns about a dirty
// one.
//
// A tree with uncommitted changes is checkable but not *reportable*: the run
// would describe a state that exists only in that moment, and the first thing
// anybody does with a green result is act on it. Saying what is uncommitted
// costs one line and prevents that.
func describeWorkingCopy(
	cmd *cobra.Command, engine adapter.Engine, module cockpit.Module, coreMajor string,
) (string, error) {
	status, found := engine.InspectWorkingCopy(module.Name, coreMajor)
	if !found {
		return "", fmt.Errorf(
			"the working copy for %s on core %s could not be read, so there is nothing to check. "+
				"Start something first: upkeep issue:start %s <issue>",
			module.Name, coreMajor, module.Name,
		)
	}

	return reportWorkingCopy(cmd, status), nil
}

// reportWorkingCopy names the branch a run checks and warns when uncommitted
// changes are part of it, returning the branch ("" when detached).
func reportWorkingCopy(cmd *cobra.Command, status adapter.WorkingCopyStatus) string {
	branch := status.CurrentBranch
	shown := branch
	if shown == "" {
		shown = "(detached HEAD)"
	}
	cli.Progressf(cmd, "Working copy branch: %s", shown)

	if status.IsDirty() {
		cli.Warnf(cmd, "Uncommitted changes are included in this run:")
		for _, reason := range status.Describe() {
			cli.Progressf(cmd, "  - %s", reason)
		}
	}

	return branch
}

// cacheVerdict persists the run where the dashboard's LOCAL column and the
// fast-lane gate read it.
//
// Keyed on the merge, not the branch: that is the tree that was checked, and
// it moves when *either* side does. Keyed on the head SHA alone, the entry
// would still read as current after the target gained a commit — which is the
// same evidence-about-another-tree problem the merge ref exists to solve.
//
// No revision at all means no entry: an entry keyed on a guess is one
// staleness checks could never match, which is worse than no evidence.
func cacheVerdict(
	cmd *cobra.Command, where *cockpit.Cockpit, context workflow.MrContext, run check.RunResult,
) {
	sha := gitlab.MergeRevision(context.MergeRefSHA, context.MergeRequest.HeadSHA)
	if sha == "" {
		cli.Warnf(cmd,
			"The MR has no merge-ref or head SHA; results were NOT cached "+
				"(the dashboard could never tell fresh from stale).")

		return
	}

	key, err := results.MergeRequestKey(context.MergeRequest.IID)
	if err != nil {
		cli.Warnf(cmd, "Results were NOT cached: %s", err)

		return
	}

	if err := results.NewCache(where.ResultsPath()).Store(
		context.Module.Name, key, context.CoreMajor, sha, run, time.Now(),
	); err != nil {
		cli.Warnf(cmd, "Results were NOT cached: %s", err)

		return
	}

	cli.Progressf(cmd, "Results cached: %s/%s/%s/%s/%s.json",
		where.ResultsPath(), context.Module.Name, key.Segment, context.CoreMajor, sha)
}
