package command

import (
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/drupalorgcli"
	"github.com/owenbush/upkeep/internal/maintenance"
)

// Version is the application version, stamped at build time.
var Version = "dev"

// Surface is every seam the command tree reaches the world through: the
// engine, the two APIs, the operator's terminal and browser, the disk.
//
// A struct rather than a parameter list. Each command takes only the seams it
// uses — that is what makes them testable — but the *root* takes all of them,
// and as a positional list it had reached the length where adding one meant
// editing a dozen call sites that each said nothing about which argument was
// which. `PatchSurface` is the subset the patch commands share.
type Surface struct {
	Engines    adapter.Factory
	Clients    cli.GitlabClients
	Issues     IssueClients
	Prompts    func(*cobra.Command) cli.Prompt
	Volumes    Volumes
	Sizer      maintenance.Sizer
	Downloader *http.Client
	Browser    cli.Browser
	// DrupalOrg runs drupalorg-cli. Nil gets a runner with no token of its
	// own, which then uses the CLI's fallback (glab's).
	DrupalOrg *drupalorgcli.Runner
	// Releases pushes release tags. Nil refuses at the push, after every
	// check has run.
	Releases ReleasePusher
	// SecurityReleases builds and pushes a security release. Nil refuses
	// security:release before it reads anything.
	SecurityReleases SecurityReleaser
	// Reviews opens a merge request in a review tool. Nil refuses
	// mr:diff --review, which only a build wired to one can do.
	Reviews ReviewOpener
}

// NewRoot assembles the command tree.
//
// Every command that needs an environment is handed the engine factory here
// and never constructs one itself. This function and the factory it is given
// are the only places engine selection happens.
func NewRoot(surface Surface) *cobra.Command {
	engines, clients, issues := surface.Engines, surface.Clients, surface.Issues
	volumes, sizer := surface.Volumes, surface.Sizer

	patchSurface := PatchSurface{
		Engines: engines, Clients: clients, Issues: issues,
		Prompts: surface.Prompts, Downloader: surface.Downloader,
	}

	root := &cobra.Command{
		Use:     "upkeep",
		Short:   "Maintenance orchestrator for contributed Drupal modules",
		Version: Version,
		// Nothing to do with no arguments but show what there is.
		SilenceErrors: true,
		SilenceUsage:  true,
	}

	// `--version` is the *target core selector* on every command that takes
	// it, so the application-level one is removed rather than left to collide.
	// The number is still reachable, as `upkeep version`, because a bug report
	// needs it.
	root.SetVersionTemplate("{{.Version}}\n")
	root.Flags().Bool("version", false, "")
	_ = root.Flags().MarkHidden("version")

	drupalOrg := surface.DrupalOrg
	if drupalOrg == nil {
		drupalOrg = drupalorgcli.New(nil, 0)
	}
	root.AddCommand(NewDrupalorgCommands(engines, drupalOrg)...)

	root.AddCommand(
		NewAPIProbe(clients),
		NewBaseArtifactsBuild(engines),
		NewBaseArtifactsStatus(),
		NewCheck(engines, clients),
		NewMrCheck(engines, clients),
		NewDashboard(clients, issues),
		NewDev(engines),
		NewEnvPath(engines),
		NewExec(engines),
		NewExplain(),
		NewInit(),
		NewIssue(clients, issues, surface.Browser),
		NewIssueCreate(clients, issues, surface.Prompts),
		NewIssues(clients, issues),
		NewMerge(clients, surface.Prompts),
		NewCheckout(surface.Engines, clients),
		NewModules(),
		NewAdvisories(),
		NewAdvisoriesIgnore(),
		NewAdvisoriesUnignore(),
		NewMrComment(clients, surface.Prompts),
		NewMrDiff(clients, surface.Reviews),
		NewMrLogs(clients),
		NewModulesAdd(clients, surface.Prompts),
		NewModulesTrack(),
		NewModulesUntrack(),
		NewNeedsWork(clients, surface.Browser),
		NewNotes(clients),
		NewRelease(clients, issues, surface.Prompts, surface.Releases),
		NewPatchApply(patchSurface),
		NewPatchCheck(patchSurface),
		NewPatchDiff(patchSurface),
		NewPatchPromote(patchSurface),
		NewPatches(clients, issues),
		NewPrune(engines, volumes, sizer),
		NewPublish(engines, clients, issues),
		NewReview(engines, clients),
		NewStart(engines, issues),
		NewSecurityCheck(engines),
		NewSecurityCheckout(engines, surface.Prompts),
		NewSecurityRelease(clients, issues, surface.Prompts, surface.SecurityReleases),
		NewSecurityRemove(engines),
		NewStatus(volumes, sizer),
		NewVersion(),
	)

	// The names the v1.0.0 release candidates shipped (#97). Built fresh from
	// the same constructors, so an alias cannot drift from what it stands for.
	root.AddCommand(
		renamed("start", NewStart(engines, issues)),
		renamed("publish", NewPublish(engines, clients, issues)),
		renamed("notes", NewNotes(clients)),
		renamed("review", NewReview(engines, clients)),
		renamed("checkout", NewCheckout(surface.Engines, clients)),
		renamed("merge", NewMerge(clients, surface.Prompts)),
		renamed("needs-work", NewNeedsWork(clients, surface.Browser)),
		renamed("dev", NewDev(engines)),
		renamed("exec", NewExec(engines)),
		renamed("modules:add", NewModulesAdd(clients, surface.Prompts)),
		renamed("modules:track", NewModulesTrack()),
		renamed("modules:untrack", NewModulesUntrack()),
	)

	// Last, so it reaches every outward command, aliases included.
	guardPrivateForks(root)

	return root
}

// renamed is cmd under the name it had before #97 namespaced the commands:
// hidden from help, completion and the command reference, and saying on
// stderr what it is called now before doing exactly what that does. Stderr,
// so a --json document on stdout stays the only thing there.
//
// Kept until 2.0 because release candidates shipped the old names, and a
// script that worked on rc.7 should be told, not broken.
func renamed(oldName string, cmd *cobra.Command) *cobra.Command {
	newName := cmd.Name()
	cmd.Use = oldName + strings.TrimPrefix(cmd.Use, newName)
	cmd.Hidden = true
	run := cmd.RunE
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cli.Warnf(cmd, "`upkeep %s` is now `upkeep %s`. The old name stops working in 2.0.", oldName, newName)

		return run(cmd, args)
	}

	return cmd
}

// NewVersion prints the application version.
//
// A command rather than a root flag, because `--version` is spoken for: on
// check, review, dev and the rest it selects the target core major, and one
// spelling cannot mean both.
func NewVersion() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the upkeep version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			cmd.Println(Version)
		},
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesNothing,
		Credential: cli.CredentialNone,
	})

	return cmd
}
