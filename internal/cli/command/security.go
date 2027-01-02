package command

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/security"
	"github.com/owenbush/upkeep/internal/workflow"
)

// The security:* commands: the local half of working a private security
// issue (#106). A fork is cloned into an environment of its own with a person
// typing the token, checked there, and removed afterwards. Nothing here reads
// or writes an issue, pushes, or touches the public project: those stay in the
// browser and in the person's own git, where the token is one they typed.

// NewSecurityCheckout builds security:checkout.
func NewSecurityCheckout(engines adapter.Factory, prompts func(*cobra.Command) cli.Prompt) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security:checkout <fork-url>",
		Short: "Clone a private security fork into an environment of its own",
		Long: `Clones a private security fork into an environment of its own, for testing a fix
before the coordinated release.

  upkeep security:checkout https://git.drupalcode.org/security/<issue>-<module>-security
  upkeep security:checkout <fork-url> --version=10

Takes the fork's page, its clone URL, or any page inside it (the issue is work
item 1 in the fork). git asks for your username and a password during the clone:
at the password prompt, paste a fine-grained token for that fork alone, not your
account password. upkeep does not read it, and git is told
not to store it, both for the clone and in the checkout.

Needs a person at a terminal, and has no --yes: the token is typed, never
read from upkeep's own token file or the environment. The public project is added
as a remote named "public" whose push URL is "no-push".

stdout is the working copy's path alone, so cd "$(upkeep security:checkout ...)"
works. Then edit there and run upkeep security:check. Push to the fork yourself;
git asks for the token again.

The environment's name is a hash and says nothing about the module or the issue.
upkeep status and prune do not list it; remove it with upkeep security:remove.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesEnvironment,
		Credential: cli.CredentialNone,
	})
	cli.AddTargetCore(cmd)
	cli.AddCockpit(cmd)
	cli.AddProjectsRoot(cmd)
	cli.AddVerbose(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		fork, err := security.ParseFork(args[0])
		if err != nil {
			return 0, err
		}
		if !prompts(cmd).Interactive() {
			return 0, errors.New(
				"security:checkout needs a person at a terminal, and has no --yes: git asks for the " +
					"token during the clone, and the token is typed rather than read from anywhere an " +
					"agent or a script could reach it. Run it yourself, in your own terminal",
			)
		}

		where, module, coreMajor, err := resolveSubject(cmd, fork.Module)
		if err != nil {
			return 0, err
		}
		engine, err := cli.Engine(cmd, engines, where)
		if err != nil {
			return 0, err
		}

		cli.Progressf(cmd, "Security checkout")
		environment, err := engine.EnsureSecurityEnv(module, fork, coreMajor)
		if err != nil {
			return 0, err
		}

		cli.Println(cmd, environment.WorkingCopyPath())
		cli.Warnf(cmd, "This is a private security fork. From inside it, upkeep refuses every "+
			"command that acts in public. Check a change with: upkeep security:check (run from "+
			"inside the working copy). Push to the fork yourself; git asks for the token again. "+
			"The %q remote is the public project, and cannot be pushed to.", adapter.PublicRemote)

		return workflow.OK, nil
	})

	return cmd
}

// NewSecurityCheck builds security:check.
func NewSecurityCheck(engines adapter.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security:check",
		Short: "Run the checks in the security checkout you are standing in",
		Long: `Runs the full check suite against the security checkout holding the current
directory, as upkeep check does for an ordinary working copy.

  cd "$(upkeep security:checkout <fork-url>)"
  upkeep security:check

Needs no token and reaches nothing private: the environment is already there.
Caches nothing, so no result about unreleased code can reach the dashboard or the
fast-lane gate. It never rebuilds a stale checkout, because that clones the fork
again and needs a person to type the token; it names the command that does.

Exits 0 all green, 1 a check failed, 2 it could not run at all.`,
		Args: cobra.NoArgs,
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesEnvironment,
		Credential: cli.CredentialNone,
	})
	cli.AddCockpit(cmd)
	cli.AddProjectsRoot(cmd)
	cli.AddVerbose(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, _ []string) (int, error) {
		where, err := cli.Cockpit(cmd)
		if err != nil {
			return 0, err
		}
		if err := cli.AssertProjectsRoot(cmd, where); err != nil {
			return 0, err
		}
		engine, err := cli.Engine(cmd, engines, where)
		if err != nil {
			return 0, err
		}
		dir, err := workingDirectory()
		if err != nil {
			return 0, err
		}

		cli.Progressf(cmd, "Environment")
		environment, err := engine.ReuseSecurityEnv(dir)
		if errors.Is(err, adapter.ErrNotInSecurityCheckout) {
			return 0, errors.New(
				"security:check runs in the security checkout you are standing in, and this " +
					"directory is not inside one. cd into the path upkeep security:checkout printed",
			)
		}
		if err != nil {
			return 0, err
		}

		branch := reportWorkingCopy(cmd, engine.InspectEnvironment(environment))

		cli.Progressf(cmd, "Checks")
		run, err := engine.RunChecks(environment, nil)
		if err != nil {
			return 0, err
		}
		renderCheckSummary(cmd, run)

		on := ""
		if branch != "" {
			on = " on " + branch
		}
		cli.Printf(cmd, "Checked the security checkout%s on core %s. Nothing was cached.\n",
			on, environment.CoreMajor)

		return workflow.ForRun(run), nil
	})

	return cmd
}

// NewSecurityRemove builds security:remove.
func NewSecurityRemove(engines adapter.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "security:remove <fork-url>",
		Short: "Remove every security checkout of a fork",
		Long: `Removes the environments security:checkout made for a fork, on every core.

  upkeep security:remove <fork-url>

Refuses one whose working copy holds work that exists nowhere else (uncommitted
changes, unpushed commits, a local branch), as any teardown does, and says how
to clear it. Prune never removes these, because it cannot tell them apart from
the module's ordinary environments without naming the module.`,
		Args: cobra.ExactArgs(1),
	}
	cli.Describe(cmd, cli.Traits{
		Changes:    cli.ChangesEnvironment,
		Credential: cli.CredentialNone,
		Destroys:   "deletes the fork's security checkouts, refusing any that hold local work",
	})
	cli.AddCockpit(cmd)
	cli.AddProjectsRoot(cmd)
	cli.AddVerbose(cmd)

	cmd.RunE = cli.Run(func(cmd *cobra.Command, args []string) (int, error) {
		fork, err := security.ParseFork(args[0])
		if err != nil {
			return 0, err
		}
		where, err := cli.Cockpit(cmd)
		if err != nil {
			return 0, err
		}
		if err := cli.AssertProjectsRoot(cmd, where); err != nil {
			return 0, err
		}
		engine, err := cli.Engine(cmd, engines, where)
		if err != nil {
			return 0, err
		}

		removed, err := engine.RemoveSecurityEnvs(fork)
		for _, name := range removed {
			cli.Printf(cmd, "Removed %s.\n", name)
		}
		if err != nil {
			return 0, err
		}
		if len(removed) == 0 {
			cli.Println(cmd, "No security checkout of that fork here; nothing to remove.")
		}

		return workflow.OK, nil
	})

	return cmd
}
