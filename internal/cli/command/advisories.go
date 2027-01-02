package command

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cockpit"
	"github.com/owenbush/upkeep/internal/workflow"
)

// The advisories commands manage which packages' security advisories a
// cockpit's environments proceed past (#110; cockpit/advisories.go says why).
// They edit registry.yml, so nobody is sent to it with an editor, and they
// write without asking, like module:cores: the file is the person's own, and
// every environment says what it is applying each time it applies it.

// NewAdvisories builds the advisories list command.
func NewAdvisories() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "advisories",
		Short: "List the packages whose security advisories environments proceed past",
		Long: `Lists the packages whose security advisories this cockpit's environments proceed
past, with the versions each covers and why.

  upkeep advisories

Set one with upkeep advisories:ignore, remove one with upkeep advisories:unignore.`,
		Args: cobra.NoArgs,
	}
	cli.Describe(cmd, cli.Traits{Changes: cli.ChangesNothing, Credential: cli.CredentialNone})
	cli.AddCockpit(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, _ []string) (int, error) {
		registry, err := cockpitRegistry(cmd)
		if err != nil {
			return 0, err
		}

		ignores := registry.AdvisoryIgnores()
		if len(ignores) == 0 {
			cli.Println(cmd, "No security advisories are ignored: environments refuse every package "+
				"version with one, as Composer does.")

			return workflow.OK, nil
		}
		for _, ignore := range ignores {
			cli.Printf(cmd, "%s (%s): %s\n", ignore.Package, advisoryVersions(ignore), ignore.Reason)
		}

		return workflow.OK, nil
	})

	return cmd
}

// NewAdvisoriesIgnore builds advisories:ignore.
func NewAdvisoriesIgnore() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "advisories:ignore <package>",
		Short: "Let environments install a package despite its security advisories",
		Long: `Lets this cockpit's environments install a package's versions that have
published security advisories, which Composer otherwise refuses.

  upkeep advisories:ignore masterminds/html5 --constraint="<2.13.1" \
    --reason="Core 11.5.1 pins ~2.12.0; drop once core moves the pin"

For a pin you cannot change, such as a Drupal core release requiring a version
with an advisory, so the check toolchain can still be installed. --reason is
required. --constraint limits it to the affected versions, so it stops applying
once a fixed version is allowed; without it, every version is covered. Setting
a package again replaces its entry.

Applied to each environment's composer.json before upkeep runs composer there,
and never to the base artifacts. Every run that applies it says so. Needs
Composer 2.11 or later in the container.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{Changes: cli.ChangesCockpit, Credential: cli.CredentialNone})
	cli.AddCockpit(cmd)
	cmd.Flags().String("reason", "", "Why it is safe to proceed past this package's advisories (required)")
	cmd.Flags().String("constraint", "", "Only these versions, e.g. \"<2.13.1\"; every version when omitted")

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		where, err := cli.Cockpit(cmd)
		if err != nil {
			return 0, err
		}
		ignore := cockpit.AdvisoryIgnore{
			Package:    args[0],
			Constraint: strings.TrimSpace(cli.Flag(cmd, "constraint")),
			Reason:     strings.TrimSpace(cli.Flag(cmd, "reason")),
		}
		if ignore.Reason == "" {
			return 0, fmt.Errorf("--reason is required: say why it is safe to proceed past %s's advisories",
				ignore.Package)
		}

		replaced, err := cockpit.NewEditor(where.RegistryPath()).SetAdvisoryIgnore(ignore)
		if err != nil {
			return 0, err
		}

		verb := "Environments will proceed past"
		if replaced {
			verb = "Replaced: environments will proceed past"
		}
		cli.Progressf(cmd, "%s security advisories for %s (%s). It applies the next time upkeep runs "+
			"composer in an environment. Remove it with: upkeep advisories:unignore %s",
			verb, ignore.Package, advisoryVersions(ignore), ignore.Package)

		return workflow.OK, nil
	})

	return cmd
}

// NewAdvisoriesUnignore builds advisories:unignore.
func NewAdvisoriesUnignore() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "advisories:unignore <package>",
		Short: "Stop letting environments install a package despite its security advisories",
		Long: `Removes a package's advisory ignore, so environments refuse its versions with
security advisories again, as Composer does.

  upkeep advisories:unignore masterminds/html5

Each environment drops it the next time upkeep runs composer there.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{Changes: cli.ChangesCockpit, Credential: cli.CredentialNone})
	cli.AddCockpit(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		where, err := cli.Cockpit(cmd)
		if err != nil {
			return 0, err
		}

		removed, err := cockpit.NewEditor(where.RegistryPath()).RemoveAdvisoryIgnore(args[0])
		if err != nil {
			return 0, err
		}

		// The reason is the one thing here nobody can look up again.
		putBack := fmt.Sprintf("upkeep advisories:ignore %s --reason=%q", removed.Package, removed.Reason)
		if removed.Constraint != "" {
			putBack += fmt.Sprintf(" --constraint=%q", removed.Constraint)
		}
		cli.Progressf(cmd, "Environments will refuse %s's versions with security advisories again, "+
			"from the next time upkeep runs composer in one. Put it back with: %s", removed.Package, putBack)

		return workflow.OK, nil
	})

	return cmd
}

// cockpitRegistry is the resolved cockpit's registry.
func cockpitRegistry(cmd *cobra.Command) (*cockpit.Registry, error) {
	where, err := cli.Cockpit(cmd)
	if err != nil {
		return nil, err
	}

	return cockpit.RegistryFromFile(where.RegistryPath())
}

// advisoryVersions is the versions an ignore covers, for saying.
func advisoryVersions(ignore cockpit.AdvisoryIgnore) string {
	if ignore.Constraint == "" {
		return "all versions"
	}

	return ignore.Constraint
}
