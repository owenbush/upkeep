// Command upkeep is the maintenance orchestrator's entry point, and the
// composition root.
//
// This file and internal/adapter are the only places that name a concrete
// engine. Commands receive an adapter.Factory and never choose, name, or
// construct an engine themselves — which is what makes the boundary check
// meaningful rather than merely satisfied.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/owenbush/upkeep/internal/adapter"
	"github.com/owenbush/upkeep/internal/cli"
	"github.com/owenbush/upkeep/internal/cli/command"
	"github.com/owenbush/upkeep/internal/drupalorgcli"
	"github.com/owenbush/upkeep/internal/gitlab"
	"github.com/owenbush/upkeep/internal/maintenance"
	"github.com/owenbush/upkeep/internal/proc"
	"github.com/owenbush/upkeep/internal/security"
)

// patchDownloadTimeout bounds fetching one patch file. Generous, because
// drupal.org's file host is slow with a cold cache and a patch is a single
// small file — but bounded, because a hung download is indistinguishable from
// a slow one otherwise.
const patchDownloadTimeout = 2 * time.Minute

func main() {
	redactor := security.RedactorFromEnvironment()

	// One runner for the read-only probes the reporting commands make. Their
	// output is never shown — a `du` measurement is a number in a table — but
	// it still goes through the package that strips the credential, because
	// "every child" is the rule and an exception is how a rule stops holding.
	quiet := proc.New(nil, nil, redactor)
	releases := adapter.NewReleasePusher(quiet)

	warn := func(note string) { fmt.Fprintln(os.Stderr, "Warning: "+note) }
	clients := cli.NewResolvedClients(warn)

	os.Exit(cli.Execute(command.NewRoot(command.Surface{
		Engines: adapter.NewDdevContribFactory(redactor),
		Clients: clients,
		// Issues are read from drupal.org or from GitLab depending on where
		// the project keeps them, which is the project's property and not the
		// tool's. The GitLab half reads through the same client source every
		// other command uses, so a token is resolved in one place.
		Issues:     command.NewIssueQueues(clients.ReadOnly),
		Prompts:    func(cmd *cobra.Command) cli.Prompt { return cli.NewTerminalPrompt(cmd) },
		Volumes:    adapter.NewVolumeProbe(quiet),
		Sizer:      maintenance.DiskSizer(quiet),
		Downloader: &http.Client{Timeout: patchDownloadTimeout},
		Browser:    cli.SystemBrowser{},
		// drupalorg-cli is handed upkeep's own token, resolved the same way.
		DrupalOrg: drupalorgcli.New(gitlab.NewTokenResolver("", "", warn), 0),
		// git's own output is not relayed: the push's outcome is reported by
		// the command, and a refusal carries git's words in its message.
		Releases:         releases,
		SecurityReleases: releases,
		// self-review talks to the terminal directly: it is interactive, and
		// prints the address of its page when it runs without a display. Its
		// output goes to stderr, so stdout stays the review file's path.
		Reviews: adapter.NewSelfReview(quiet, os.Stdin, os.Stderr, os.Stderr),
	}), os.Stderr))
}
