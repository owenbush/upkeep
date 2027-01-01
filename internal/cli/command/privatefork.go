package command

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/security"
)

// No outward command runs from inside a private security fork (#106).
//
// Security issues are worked in a private fork per issue, and nothing from one
// goes public before the coordinated release. The Security Team's advice for
// agents is to start them from inside that checkout, working on files, while a
// person fetches, pushes and comments. upkeep is built to be driven by agents
// and its outward commands act in public under the maintainer's name, so an
// agent following that advice and reaching for a familiar upkeep command is
// the case this is for.
//
// **A refusal with no --yes.** The write gate lets a person authorise a public
// action in advance; here the action itself is what must not happen, and there
// is nothing to authorise. Somebody who genuinely means it for other work runs
// it from outside the checkout. Dry runs are refused too: they read and print
// public state for a public action, which is never the job in a security
// checkout, and one rule is easier to trust than a rule with exceptions.
//
// It is a guardrail, not the security boundary: it reads the directory the
// command runs in, and the real protection is that the token reaching the fork
// is not one upkeep or an agent holds.

// workingDirectory is where the command runs; a variable so a test can stand
// in a checkout without changing the process's directory.
var workingDirectory = os.Getwd

// outward reports whether cmd acts in public: every command behind the write
// gate, plus mr:merge, which refuses without a terminal and has no --yes.
// prune's --yes is for deleting local files, not for writing outward.
func outward(cmd *cobra.Command) bool {
	switch cmd.Name() {
	case "prune":
		return false
	case "mr:merge", "merge":
		return true
	}

	return cmd.Flags().Lookup("yes") != nil
}

// guardPrivateForks wraps every outward command in the tree so it refuses when
// run from inside a private security fork's checkout.
func guardPrivateForks(root *cobra.Command) {
	for _, cmd := range root.Commands() {
		guardPrivateForks(cmd)
		if !outward(cmd) || cmd.RunE == nil {
			continue
		}

		run := cmd.RunE
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if err := privateForkRefusal(cmd); err != nil {
				return cli.Run(func(*cobra.Command, []string) (int, error) {
					return 0, err
				})(cmd, args)
			}

			return run(cmd, args)
		}
	}
}

// privateForkRefusal is the refusal for cmd when the working directory is in a
// private security fork's checkout, or nil. An unreadable working directory is
// not a reason to refuse: the command's own checks report that better.
func privateForkRefusal(cmd *cobra.Command) error {
	dir, err := workingDirectory()
	if err != nil {
		return nil
	}

	remote := security.PrivateForkRemote(dir)
	if remote == "" {
		return nil
	}

	// The remote's name only. Its URL names the module and the issue, and this
	// message may be read by an agent whose output leaves the machine.
	name, _, _ := strings.Cut(remote, " ")

	return fmt.Errorf(
		"`upkeep %s` acts in public, and this directory is a checkout of a private security "+
			"fork (remote %q is in the Security Team's private group). Nothing from a security "+
			"issue goes public before the coordinated release, so upkeep will not run it here. "+
			"For other work, run it from outside this checkout; for the fix itself, follow the "+
			"instructions in the security issue. To test a change here, run upkeep security:check; "+
			"it needs no token and caches nothing. The release is upkeep security:release, which "+
			"the maintainer runs in their own terminal once the Security Team gives the go-ahead",
		cmd.Name(), name)
}
