# Command reference

<!-- GENERATED FILE. Run `go run ./cmd/docgen` to regenerate; do not edit by hand. -->

Every command upkeep ships, generated from the CLI itself so it cannot drift from what
the binary actually does. `go run ./cmd/docgen --check` fails the build when this file
and the commands disagree.

Conventions worth knowing before the list:

- **`--version` is always the target Drupal core major**, never an application version.
  The application-level `-V` is deliberately removed; `upkeep version` prints it.
- **Exit codes are a contract**: `0` the command did what was asked, `1` the work it
  supervised failed, `2` upkeep could not do the job.
- **Reading needs no credential.** A token is required only to merge, comment or publish.

| Command | What it does |
| --- | --- |
| [`advisories`](#upkeep-advisories) | List the packages whose security advisories environments proceed past |
| [`advisories:ignore`](#upkeep-advisoriesignore) | Let environments install a package despite its security advisories |
| [`advisories:unignore`](#upkeep-advisoriesunignore) | Stop letting environments install a package despite its security advisories |
| [`base-artifacts:build`](#upkeep-base-artifactsbuild) | Build the canonical per-core base artifacts: resolved base tree and clean-install DB dump |
| [`base-artifacts:status`](#upkeep-base-artifactsstatus) | List which core versions have base artifacts, with build dates and sizes |
| [`check`](#upkeep-check) | Check the module working copy as it stands, through the full isolated check flow |
| [`dashboard`](#upkeep-dashboard) | Per-module overview of everything open; name a module for its rows |
| [`env:dev`](#upkeep-envdev) | Prepare an environment for active development |
| [`env:exec`](#upkeep-envexec) | Run a command in a module's environment directory |
| [`env:path`](#upkeep-envpath) | Print the absolute path of a module's environment directory |
| [`explain`](#upkeep-explain) | Explain a term from upkeep's output |
| [`init`](#upkeep-init) | Scaffold a new cockpit |
| [`issue`](#upkeep-issue) | Show an issue — its description and comments — by number or by merge request |
| [`issue:assign`](#upkeep-issueassign) | Assign users to an issue (default: you) |
| [`issue:create`](#upkeep-issuecreate) | Open an issue: created on GitLab, or a ready-to-paste link for drupal.org |
| [`issue:fork`](#upkeep-issuefork) | Create the issue fork for an issue (posts /do:fork) |
| [`issue:fork-checkout`](#upkeep-issuefork-checkout) | Check out an issue fork's branch in the module working copy |
| [`issue:get-access`](#upkeep-issueget-access) | Request push access to an issue fork (posts /do:get-access) |
| [`issue:label`](#upkeep-issuelabel) | Add labels to an issue |
| [`issue:publish`](#upkeep-issuepublish) | Push an issue's work branch and open a merge request for it |
| [`issue:reassign`](#upkeep-issuereassign) | Replace an issue's assignees |
| [`issue:relabel`](#upkeep-issuerelabel) | Replace an issue's labels |
| [`issue:setup-remote`](#upkeep-issuesetup-remote) | Add an issue fork's git remote to the module working copy |
| [`issue:start`](#upkeep-issuestart) | Start (or resume) work on a drupal.org issue |
| [`issue:unassign`](#upkeep-issueunassign) | Unassign users from an issue (default: you) |
| [`issue:unlabel`](#upkeep-issueunlabel) | Remove labels from an issue |
| [`issues`](#upkeep-issues) | List a module's open drupal.org issues and what has been contributed to each |
| [`module:add`](#upkeep-moduleadd) | Register maintained modules from your git.drupalcode.org project memberships |
| [`module:cores`](#upkeep-modulecores) | Show or change which Drupal core majors a registered module is checked against |
| [`module:remove`](#upkeep-moduleremove) | Remove a module from the cockpit registry, so the survey commands stop covering it |
| [`modules`](#upkeep-modules) | List the modules registered in the cockpit module registry |
| [`mr:check`](#upkeep-mrcheck) | Run one merge request through the full isolated check flow |
| [`mr:checkout`](#upkeep-mrcheckout) | Check out a merge request's own branch to work on it, with the remote to push back |
| [`mr:comment`](#upkeep-mrcomment) | Post a review as inline comments on a merge request |
| [`mr:diff`](#upkeep-mrdiff) | Print a merge request's changes as a unified diff |
| [`mr:logs`](#upkeep-mrlogs) | Print the logs of a merge request's failed CI jobs |
| [`mr:merge`](#upkeep-mrmerge) | Fast-lane merge: prompt per READY-AUTO merge request |
| [`mr:needs-work`](#upkeep-mrneeds-work) | Post local check results as a comment on the merge request |
| [`mr:review`](#upkeep-mrreview) | Apply a merge request to a running site and print its browsable URL |
| [`patch:apply`](#upkeep-patchapply) | Download a patch from a drupal.org issue and apply it in the module environment |
| [`patch:check`](#upkeep-patchcheck) | Run one drupal.org patch through the full isolated check flow |
| [`patch:diff`](#upkeep-patchdiff) | Print a drupal.org issue's patch |
| [`patch:promote`](#upkeep-patchpromote) | Apply a drupal.org patch onto an issue work branch, credited to its author |
| [`patches`](#upkeep-patches) | Show drupal.org issues carrying patch files, and how they relate to merge requests |
| [`prune`](#upkeep-prune) | Reclaim disposable state; dry-run unless --yes |
| [`release`](#upkeep-release) | Tag a release on drupal.org: check the version, push the tag, print the notes |
| [`release:notes`](#upkeep-releasenotes) | Draft paste-ready release notes: merged MRs since the branch's last tag |
| [`security:check`](#upkeep-securitycheck) | Run the checks in the security checkout you are standing in |
| [`security:checkout`](#upkeep-securitycheckout) | Clone a private security fork into an environment of its own |
| [`security:release`](#upkeep-securityrelease) | Release the fix in the security checkout you are standing in |
| [`security:remove`](#upkeep-securityremove) | Remove every security checkout of a fork |
| [`status`](#upkeep-status) | Report cockpit state; --disk itemizes real measured disk usage |
| [`version`](#upkeep-version) | Print the upkeep version |

## What each one does to you

The question the list above cannot answer: whether running it writes anything,
whether it can lose work, and whether it needs a credential. Each command declares
this for itself and this table is generated from those declarations, so it cannot
disagree with the binary.

A blank **Can lose** means nothing is lost by running it, which is most of the
surface. `--fixture` **overwrites the environment's database** wherever it is offered.
`--json` emits one JSON document on stdout instead of a table, for the commands a
program reads.

| Command | Changes | Needs a token | `--json` | `--fixture` | Can lose |
| --- | --- | --- | --- | --- | --- |
| [`advisories`](#upkeep-advisories) | nothing | – | – | – | – |
| [`advisories:ignore`](#upkeep-advisoriesignore) | the cockpit | – | – | – | – |
| [`advisories:unignore`](#upkeep-advisoriesunignore) | the cockpit | – | – | – | – |
| [`base-artifacts:build`](#upkeep-base-artifactsbuild) | the cockpit | – | – | – | replaces that core's existing artifact set, with --force |
| [`base-artifacts:status`](#upkeep-base-artifactsstatus) | nothing | – | – | – | – |
| [`check`](#upkeep-check) | an environment | – | yes | yes | overwrites the database with --fixture |
| [`dashboard`](#upkeep-dashboard) | the cockpit | – | yes | – | – |
| [`env:dev`](#upkeep-envdev) | an environment | – | – | – | – |
| [`env:exec`](#upkeep-envexec) | an environment | – | – | – | can do anything the command you hand it does |
| [`env:path`](#upkeep-envpath) | nothing | – | – | – | – |
| [`explain`](#upkeep-explain) | nothing | – | – | – | – |
| [`init`](#upkeep-init) | the cockpit | – | – | – | – |
| [`issue`](#upkeep-issue) | nothing | – | yes | – | – |
| [`issue:assign`](#upkeep-issueassign) | drupal.org | **yes** | – | – | – |
| [`issue:create`](#upkeep-issuecreate) | drupal.org | **yes** | – | – | – |
| [`issue:fork`](#upkeep-issuefork) | drupal.org | **yes** | – | – | – |
| [`issue:fork-checkout`](#upkeep-issuefork-checkout) | your working copy | – | – | – | – |
| [`issue:get-access`](#upkeep-issueget-access) | drupal.org | **yes** | – | – | – |
| [`issue:label`](#upkeep-issuelabel) | drupal.org | **yes** | – | – | – |
| [`issue:publish`](#upkeep-issuepublish) | drupal.org | **yes** | yes | – | – |
| [`issue:reassign`](#upkeep-issuereassign) | drupal.org | **yes** | – | – | replaces the issue's current assignees |
| [`issue:relabel`](#upkeep-issuerelabel) | drupal.org | **yes** | – | – | replaces the issue's current labels |
| [`issue:setup-remote`](#upkeep-issuesetup-remote) | your working copy | – | – | – | – |
| [`issue:start`](#upkeep-issuestart) | your working copy | – | – | – | – |
| [`issue:unassign`](#upkeep-issueunassign) | drupal.org | **yes** | – | – | – |
| [`issue:unlabel`](#upkeep-issueunlabel) | drupal.org | **yes** | – | – | – |
| [`issues`](#upkeep-issues) | nothing | – | yes | – | – |
| [`module:add`](#upkeep-moduleadd) | the cockpit | **yes** | – | – | – |
| [`module:cores`](#upkeep-modulecores) | the cockpit | – | – | – | – |
| [`module:remove`](#upkeep-moduleremove) | the cockpit | – | – | – | removes the module's entry, and its core list is recorded nowhere else |
| [`modules`](#upkeep-modules) | nothing | – | – | – | – |
| [`mr:check`](#upkeep-mrcheck) | an environment | – | yes | yes | force-updates the managed mr-<iid> branch, and overwrites the database with --fixture |
| [`mr:checkout`](#upkeep-mrcheckout) | your working copy | – | – | – | – |
| [`mr:comment`](#upkeep-mrcomment) | drupal.org | **yes** | – | – | – |
| [`mr:diff`](#upkeep-mrdiff) | nothing | – | – | – | – |
| [`mr:logs`](#upkeep-mrlogs) | nothing | – | – | – | – |
| [`mr:merge`](#upkeep-mrmerge) | drupal.org | **yes** | – | – | merges the merge request, which nothing here can undo |
| [`mr:needs-work`](#upkeep-mrneeds-work) | drupal.org | **yes** | – | – | – |
| [`mr:review`](#upkeep-mrreview) | an environment | – | yes | yes | force-updates the managed mr-<iid> branch, and overwrites the database with --fixture |
| [`patch:apply`](#upkeep-patchapply) | an environment | – | – | – | force-updates the managed patch-<nid> branch |
| [`patch:check`](#upkeep-patchcheck) | an environment | – | yes | yes | force-updates the managed patch-<nid> branch, and overwrites the database with --fixture |
| [`patch:diff`](#upkeep-patchdiff) | nothing | – | – | – | – |
| [`patch:promote`](#upkeep-patchpromote) | your working copy | – | yes | – | – |
| [`patches`](#upkeep-patches) | nothing | – | yes | – | – |
| [`prune`](#upkeep-prune) | the cockpit | – | – | – | deletes environments, cached results and fixture snapshots, with --yes |
| [`release`](#upkeep-release) | drupal.org | – | – | – | – |
| [`release:notes`](#upkeep-releasenotes) | nothing | – | – | – | – |
| [`security:check`](#upkeep-securitycheck) | an environment | – | – | – | – |
| [`security:checkout`](#upkeep-securitycheckout) | an environment | – | – | – | – |
| [`security:release`](#upkeep-securityrelease) | drupal.org | – | – | – | – |
| [`security:remove`](#upkeep-securityremove) | an environment | – | – | – | deletes the fork's security checkouts, refusing any that hold local work |
| [`status`](#upkeep-status) | nothing | – | yes | – | – |
| [`version`](#upkeep-version) | nothing | – | – | – | – |


## `upkeep advisories`

Lists the packages whose security advisories this cockpit's environments proceed
past, with the versions each covers and why.

  upkeep advisories

Set one with upkeep advisories:ignore, remove one with upkeep advisories:unignore.

```
upkeep advisories [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep advisories:ignore`

Lets this cockpit's environments install a package's versions that have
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
Composer 2.11 or later in the container.

```
upkeep advisories:ignore <package> [flags]
```

Changes **the cockpit**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--constraint=CONSTRAINT` | Only these versions, e.g. "<2.13.1"; every version when omitted |
| `--reason=REASON` | Why it is safe to proceed past this package's advisories (required) |

## `upkeep advisories:unignore`

Removes a package's advisory ignore, so environments refuse its versions with
security advisories again, as Composer does.

  upkeep advisories:unignore masterminds/html5

Each environment drops it the next time upkeep runs composer there.

```
upkeep advisories:unignore <package> [flags]
```

Changes **the cockpit**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep base-artifacts:build`

Builds the artifact set every environment for a core is seeded from.

  upkeep base-artifacts:build --version=11
  upkeep base-artifacts:build --version=12 --stability=alpha
  upkeep base-artifacts:build --version=11 --force

A rebuild is staged beside the live set and swapped in at the end, so a
build that fails costs the attempt and leaves the existing set untouched.

```
upkeep base-artifacts:build [flags]
```

Changes **the cockpit**. Careful: it replaces that core's existing artifact set, with --force.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--drush=DRUSH` | Composer constraint for drush/drush, for a core whose dependencies no released version satisfies yet (e.g. "^15@dev"). Recorded in the artifact meta and reused by every environment seeded from this set |
| `--force` | Deliberately rebuild over an existing artifact set |
| `--scratch-dir=SCRATCH-DIR` | Directory for the throwaway site-install project (must be a path your container runtime mounts, e.g. under your home directory) Default: `~/.upkeep/scratch`. |
| `--stability=STABILITY` | Lowest release stability to accept (dev, alpha, beta, RC, stable). Needed while a core major is still in alpha or beta, which is when compatibility work happens |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Drupal core major version to build artifacts for (e.g. 11) |

## `upkeep base-artifacts:status`

List which core versions have base artifacts, with build dates and sizes

```
upkeep base-artifacts:status [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep check`

Runs the full isolated check flow against whatever the module working copy is
on: after upkeep issue:start, or upkeep patch:promote, or your own edits.

  upkeep check pathauto
  upkeep check pathauto --version=11 --json

Needs no merge request and no GitLab token, and caches nothing: a working copy
has no revision the dashboard could match a verdict against. To check somebody's
merge request, use upkeep mr:check; a patch, upkeep patch:check.

Exits 0 all green, 1 a check failed, 2 it could not run at all. Needs base
artifacts for that core: upkeep base-artifacts:build --version=11.

```
upkeep check <module> [flags]
```

Changes **an environment**; `--json` for one JSON document on stdout. Careful: it overwrites the database with --fixture.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--fixture=FIXTURE` | Load this named fixture into the database before running checks |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep dashboard`

Where to start. With no arguments it summarises every watched module — how
many merge requests and patch issues are open, how many are ready, and how many
have never been checked.

Name a module to see its individual rows. Each row carries a NEXT column with
the command to run for it.

  upkeep dashboard                    every module, one line each
  upkeep dashboard pathauto           that module's rows, with what to do about each
  upkeep dashboard pathauto --refresh re-fetch first (goes to the network)
  upkeep dashboard --all              every row of every module
  upkeep dashboard pathauto -v        the gate's own reason tokens

Cached by default, so repeat runs are instant.
upkeep explain <term> defines any column or status.

```
upkeep dashboard [module] [flags]
```

Changes **the cockpit**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--all` | Every row of every module, rather than the per-module overview |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--no-patches` | Omit patch rows: only merge requests, as the dashboard showed before patch contributions were included |
| `--refresh=REFRESH` | Re-fetch remote data: --refresh for all modules, --refresh=<module> for one |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Only show rows targeting this core major version (e.g. 11) |

## `upkeep env:dev`

Prepare an environment for active development: provision it if needed, optionally check out a branch, and print where it is.

```
upkeep env:dev <module> [flags]
```

Changes **an environment**.

**Options**

| Option | What it does |
| --- | --- |
| `--branch=BRANCH` | Branch to check out in the module working copy |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep env:exec`

Run a command in a module's environment directory.

Exit codes follow the CLI-wide contract rather than the child's raw code: 0 the command succeeded, 1 it exited non-zero, 2 upkeep could not run it — an unresolvable module, an untracked core, no provisioned environment, or a child that never started.

stdout belongs to the wrapped command; upkeep's own words go to stderr.

```
upkeep env:exec <module> -- <command>... [flags]
```

Changes **an environment**. Careful: it can do anything the command you hand it does.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep env:path`

Print the absolute path of a module's environment directory.

stdout carries the path and nothing else, so `cd $(upkeep env:path pathauto)` works.

```
upkeep env:path <module> [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep explain`

Explain a term from upkeep's output. Run it bare to list every term.

Matches on the term and on its meaning, so a half-remembered word still finds it.

```
upkeep explain [term]
```

Changes **nothing**.

## `upkeep init`

Scaffold a new cockpit: module registry, base-artifacts/, fixtures/, and projects/ directories.

```
upkeep init [dir]
```

Changes **the cockpit**.

## `upkeep issue`

Shows an issue's details, its description and its comments, from whichever
queue the project uses (drupal.org, or GitLab for a project that has moved).

  upkeep issue pathauto 3223746            an issue by its number; opens nothing
  upkeep issue pathauto 3223746 --json
  upkeep issue pathauto --mr 9             the issue merge request !9 names; opens it

Reached from a merge request it also opens the issue page in your browser,
which is where a status is changed (--no-open to skip that). By number it
only reads, so it works before anyone has opened a merge request.

```
upkeep issue <module> [<issue>] [flags]
```

Changes **nothing**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--mr=MR` | Show the issue this merge request names, instead of one by its number |
| `--no-open` | Do not open the drupal.org issue in the browser |

## `upkeep issue:assign`

Assign users to an issue (default: you), through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:assign <module> <issue> [users...] [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:create`

Opens an issue for a module, wherever the project keeps its issues.

  upkeep issue:create helper --title "Add a date-only widget" --body-file issue.md
  upkeep issue:create pathauto --title "Alias cache is not cleared" --body "Steps: ..."

For a project whose issues are on GitLab the issue is created, after showing
what will be created and asking; with no terminal to ask at it refuses unless
--yes is passed. --dry-run shows it and creates nothing. Needs a GitLab token.

For a project still on drupal.org's issue queue nothing can be created —
drupal.org's API is read-only — so it prints the create-issue link on stdout
and the title and body to paste, and needs no token.

stdout is the issue's URL, or the link to create it.

```
upkeep issue:create <module> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--body=BODY` | The issue's description |
| `--body-file=BODY-FILE` | Read the issue's description from this file instead |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--dry-run` | Show what would be created, and create nothing |
| `--title=TITLE` | The issue's title (required) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — creating an issue is deliberate |

## `upkeep issue:fork`

Create the issue fork for an issue (posts /do:fork), through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:fork <module> <issue> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:fork-checkout`

Check out an issue fork's branch in the module working copy, through drupalorg-cli's issue:checkout.

Runs inside the module working copy of an existing environment — the directory `upkeep env:path` names, plus /module. It does not provision one.

```
upkeep issue:fork-checkout <module> <issue> [branch] [flags]
```

Changes **your working copy**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep issue:get-access`

Request push access to an issue fork (posts /do:get-access), through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:get-access <module> <issue> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:label`

Add labels to an issue, through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:label <module> <issue> <labels...> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:publish`

Pushes the work branch for an issue and opens its merge request — after which
it is an ordinary MR that dashboard, check and merge already handle.

  upkeep issue:publish pathauto 3223746
  upkeep issue:publish pathauto 3223746 --draft

Opens merge requests; never merges one. Re-running after more commits updates
the existing MR rather than opening a second.

This writes to drupal.org under your name, so with no terminal to confirm at it
refuses unless --yes is passed.

```
upkeep issue:publish <module> <issue> [flags]
```

Changes **drupal.org**; needs a GitLab token; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--branch=BRANCH` | Publish this branch instead of deriving it |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--description=DESCRIPTION` | Merge request body, after the issue reference (default: a one-line note) |
| `--description-file=DESCRIPTION-FILE` | Read the merge request body from this file instead |
| `--draft` | Open it as a draft |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--no-footer` | Leave the body empty rather than adding upkeep's own note |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--target=TARGET` | Branch to merge into (default: the base the work branch was started from) |
| `--title=TITLE` | Merge request title (default: from the issue) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — opening a merge request is deliberate |

## `upkeep issue:reassign`

Replace an issue's assignees, through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:reassign <module> <issue> <users...> [flags]
```

Changes **drupal.org**; needs a GitLab token. Careful: it replaces the issue's current assignees.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:relabel`

Replace an issue's labels, through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:relabel <module> <issue> <labels...> [flags]
```

Changes **drupal.org**; needs a GitLab token. Careful: it replaces the issue's current labels.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:setup-remote`

Add an issue fork's git remote to the module working copy, through drupalorg-cli's issue:setup-remote.

Runs inside the module working copy of an existing environment — the directory `upkeep env:path` names, plus /module. It does not provision one.

```
upkeep issue:setup-remote <module> <issue> [flags]
```

Changes **your working copy**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep issue:start`

Begins work on an issue nobody has contributed to yet: provisions the
environment and opens a branch named to drupal.org's issue-fork convention, so
the merge request that follows is linked to the issue.

  cd $(upkeep issue:start pathauto 3223746)
  upkeep issue:start pathauto 3223746 --version=11

Resumes rather than restarts: an existing branch is checked out as it stands,
and nothing here ever resets or discards.
When the work is ready: upkeep issue:publish <module> <issue>.

```
upkeep issue:start <module> <issue> [flags]
```

Changes **your working copy**.

**Options**

| Option | What it does |
| --- | --- |
| `--base=BASE` | Branch to start from (default: whatever the module working copy is currently on) |
| `--branch=BRANCH` | Name the branch yourself instead of deriving it from the issue title |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--no-update` | Do not fetch the base branch first; check against the working copy's base as it stands |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep issue:unassign`

Unassign users from an issue (default: you), through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:unassign <module> <issue> [users...] [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issue:unlabel`

Remove labels from an issue, through drupalorg-cli.

The issue is passed qualified by the module's project, so it cannot land on another project's issue of the same number. This posts on drupal.org under your name, so it needs a terminal to confirm at, or --yes.

```
upkeep issue:unlabel <module> <issue> <labels...> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting this under your name is deliberate |

## `upkeep issues`

Every open issue on a module, whether or not anyone has contributed to it —
the difference from dashboard and patches, which both start from a
contribution.

  upkeep issues pathauto                         every open issue
  upkeep issues pathauto --unclaimed             only what nobody has started
  upkeep issues pathauto --status=review,rtbc    waiting on a maintainer
  upkeep issues pathauto --search="alias cache"  titles containing both words
  upkeep issues pathauto --branch=8.x-1.x        filed against that line
  upkeep issues pathauto --category=bug --priority=critical,major

Filters combine: an issue is listed only when it passes every one given.

The merge-request column is filled from the dashboard cache, so run
upkeep dashboard --refresh=<module> if it is empty.
To begin work on one: upkeep issue:start <module> <issue>.

```
upkeep issues <module> [flags]
```

Changes **nothing**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--branch=BRANCH` | Only issues filed against this release line, e.g. 2.0.x or 8.x-1.x |
| `--category=CATEGORY` | Only these categories: bug, feature, plan, support, task (comma-separated or repeated) Default: `[]`. |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--priority=PRIORITY` | Only these priorities: critical, major, normal, minor (comma-separated or repeated) Default: `[]`. |
| `--search=SEARCH` | Only issues whose title contains every one of these words (case-insensitive) |
| `--status=STATUS` | Only these statuses: active, postponed, review, needs-work, RTBC, to-port (comma-separated or repeated; default: every open status) Default: `[]`. |
| `--unclaimed` | Only issues nobody has contributed to yet — the work that has not started |

## `upkeep module:add`

Lists the projects you are a member of on git.drupalcode.org and registers
the ones you choose, so the survey commands cover them.

  upkeep module:add                    pick from your memberships
  upkeep module:add token pathauto     register these without prompting
  upkeep module:add --core-versions=10,11

Reads GitLab and writes registry.yml, and nothing else.

```
upkeep module:add [module...] [flags]
```

Changes **the cockpit**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--core-versions=CORE-VERSIONS` | Comma-separated core majors the new entries track (e.g. "10,11") Default: `11`. |

## `upkeep module:cores`

Changes the core_versions of a module already in the registry, so the cores a
module is checked against are a command rather than a file edit.

  upkeep module:cores jumplinks           what it tracks today
  upkeep module:cores jumplinks 12        track core 12 as well
  upkeep module:cores jumplinks --remove=10
  upkeep module:cores jumplinks --set=12,11

Cores named as arguments are appended, so the first entry — the core a command
targets when --version is omitted — does not move unless you say so. --set
replaces the whole list in the order you give it, which is how that default
changes.

Writes registry.yml, and nothing else. Use `upkeep module:add` to register a
module that has no entry yet.

```
upkeep module:cores <module> [core...] [flags]
```

Changes **the cockpit**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--remove=REMOVE` | Comma-separated core majors to stop tracking (e.g. "10") |
| `--set=SET` | Comma-separated core majors to track, replacing the list; the first is the default (e.g. "12,11") |

## `upkeep module:remove`

Removes a module's registry entry, so the survey commands stop covering it.

  upkeep module:remove jumplinks

Nothing on disk is removed and nothing stops working: the registry is a
watchlist, not a gate, so `check`, `mr:check`, `mr:review`, `env:dev` and the rest still take the
module by name. What changes is that `dashboard`, `patches`, `modules`,
`status` and `prune` no longer iterate it.

To reclaim its environments and cached results, run `upkeep prune`. To change
which cores it tracks rather than stop watching it, run `upkeep module:cores`.

```
upkeep module:remove <module> [flags]
```

Changes **the cockpit**. Careful: it removes the module's entry, and its core list is recorded nowhere else.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep modules`

List the modules registered in the cockpit module registry

```
upkeep modules [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep mr:check`

Runs one merge request through the full isolated flow: provision the
(module x core) environment, apply the MR, run every check, and cache the
result where the dashboard and the fast-lane gate read it.

  upkeep mr:check pathauto 12
  upkeep mr:check pathauto 12 --version=11
  upkeep mr:check pathauto 12 --fixture=sample-content

To check what you are working on yourself, use upkeep check <module>.

Exits 0 all green, 1 a check failed, 2 it could not run at all. Needs base
artifacts for that core: upkeep base-artifacts:build --version=11.

```
upkeep mr:check <module> <mr> [flags]
```

Changes **an environment**; `--json` for one JSON document on stdout. Careful: it force-updates the managed mr-<iid> branch, and overwrites the database with --fixture.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--fixture=FIXTURE` | Load this named fixture into the database before running checks |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep mr:checkout`

Puts the module working copy on a merge request's source branch — the branch a
push can go back to — and adds the remote it came from.

  upkeep mr:checkout jumplinks 1
  upkeep mr:checkout jumplinks 1 --version=12

Unlike `mr:check` and `mr:review`, which fetch the merge ref onto a disposable
branch to produce a verdict, this is for changing the contribution: commit here
and `upkeep issue:publish` updates the merge request that is already open on it.

It does not require the code to declare the target core. Taking over a merge
request to *add* that support is the usual reason to run this.

Nothing is reset: an existing local branch is resumed exactly as it stands.

```
upkeep mr:checkout <module> <iid> [flags]
```

Changes **your working copy**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep mr:comment`

Posts the comments in a self-review review file as inline comments on a merge
request, each on the line it is about. A suggestion becomes one GitLab can
apply. Shows every comment and asks before posting anything.

  upkeep mr:diff pathauto 191 --review     write the review
  upkeep mr:comment pathauto 191 --dry-run  see exactly what would be posted
  upkeep mr:comment pathauto 191            post it

The review is the one mr:diff --review saved for that merge request, at
<cockpit>/reviews/<module>/mr-<mr>.xml. --from posts one saved elsewhere.

Refuses when the review was of an older version of the merge request, since
its line numbers would point at the wrong lines. What posted is recorded
beside the review file, so running it again after a failure posts only what
did not.

```
upkeep mr:comment <module> <mr> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--dry-run` | Show every comment as it would be posted, and post nothing |
| `--from=FROM` | Post this review file instead (default: the one mr:diff --review saved for this merge request) |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting the comments is deliberate |

## `upkeep mr:diff`

Prints a merge request's changes as GitLab shows them: the contributor's
branch against where it was cut. Needs no token and no environment.

  upkeep mr:diff pathauto 191
  upkeep mr:diff pathauto 191 | delta

stdout is the diff and nothing else, so it pipes into any diff viewer.
This is the change as written; mr:check tests it merged into the current
target, which can differ when the target has moved on.

With --review it opens the merge request in self-review instead, where you
write comments on its lines, and saves them for mr:comment to post:

  upkeep mr:diff pathauto 191 --review
  upkeep mr:comment pathauto 191 --from <the file it names>

Running --review again on the same merge request continues that review.

```
upkeep mr:diff <module> <mr> [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--output=OUTPUT` | With --review, where to save the review (default: <cockpit>/reviews/<module>/mr-<mr>.xml) |
| `--review` | Open the merge request in self-review to write comments on its lines, for mr:comment to post |

## `upkeep mr:logs`

Prints the end of each failed job's log from a merge request's latest pipeline,
including jobs that are allowed to fail.

  upkeep mr:logs content_sync 22

Reads the pipeline where it ran — the issue fork, for a merge request from
one — and needs no token.

```
upkeep mr:logs <module> <mr> [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |

## `upkeep mr:merge`

Walks the current READY-AUTO rows one at a time, asking for an explicit
approval per merge request.

  upkeep mr:merge --fast-lane

Only bot compatibility MRs with green CI and green local checks are ever
offered. There is no batch mode and no unattended flag, by Drupal Association
policy — see the README's policy stance.

```
upkeep mr:merge --fast-lane [flags]
```

Changes **drupal.org**; needs a GitLab token. Careful: it merges the merge request, which nothing here can undo.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--fast-lane` | Required: run the fast-lane loop (the only mode; named explicitly because it performs merges) |

## `upkeep mr:needs-work`

Posts the cached check results for a merge request as a comment, then opens
its drupal.org issue so the status can be set to Needs work.

  upkeep mr:check pathauto 42        record the results
  upkeep mr:needs-work pathauto 42   publish them

Posts what was recorded; it never runs the checks itself. --dry-run prints
the comment without posting it.

```
upkeep mr:needs-work <module> <mr> [flags]
```

Changes **drupal.org**; needs a GitLab token.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--dry-run` | Print the comment without posting it |
| `--no-open` | Do not open the drupal.org issue in the browser |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — posting the comment is deliberate |

## `upkeep mr:review`

Apply a merge request to a running site and print its browsable URL.

Runs no checks — this is for looking at the change in a browser. Use `upkeep check` for a verdict.

```
upkeep mr:review <module> <mr> [flags]
```

Changes **an environment**; `--json` for one JSON document on stdout. Careful: it force-updates the managed mr-<iid> branch, and overwrites the database with --fixture.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--fixture=FIXTURE` | Load this named fixture into the database before serving the site |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep patch:apply`

Download a patch from a drupal.org issue and apply it in the module environment.

`patch:check` is the same resolution and apply followed by the full suite.

stdout carries the environment path and nothing else, so it composes:
  cd $(upkeep patch:apply widget 3597808)

```
upkeep patch:apply <module> <issue> [flags]
```

Changes **an environment**. Careful: it force-updates the managed patch-<nid> branch.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--file=FILE` | Apply this exact attachment by filename instead of choosing (e.g. 3597808-9-d11.patch) |
| `--latest` | Take the newest patch without asking, even when the issue carries several |
| `--no-update` | Do not fetch the base branch first; check against the working copy's base as it stands |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--url=URL` | Fetch the patch from this URL instead of the issue's attachments (a fork, a re-roll posted elsewhere) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep patch:check`

The patch-side counterpart of check: downloads a patch from a drupal.org
issue, applies it onto a branch off the base, and runs the full suite.

  upkeep patch:check pathauto 3597857
  upkeep patch:check pathauto 3597857 --latest   take the newest patch without asking
  upkeep patch:check pathauto 3597857 --file=NAME

With several patches on the issue and no terminal to ask at, the newest is
taken, and said so.

Exits 0 all green, 1 a check failed, 2 it could not run at all — which
includes a patch that does not apply, because no verdict on the contribution
was produced.

```
upkeep patch:check <module> <issue> [flags]
```

Changes **an environment**; `--json` for one JSON document on stdout. Careful: it force-updates the managed patch-<nid> branch, and overwrites the database with --fixture.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--file=FILE` | Apply this exact attachment by filename instead of choosing (e.g. 3597808-9-d11.patch) |
| `--fixture=FIXTURE` | Load this named fixture into the database before running checks |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--latest` | Take the newest patch without asking, even when the issue carries several |
| `--no-update` | Do not fetch the base branch first; check against the working copy's base as it stands |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--url=URL` | Fetch the patch from this URL instead of the issue's attachments (a fork, a re-roll posted elsewhere) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep patch:diff`

Prints a patch from a drupal.org issue, choosing among several the way
patch:apply does. Needs no token and no environment.

  upkeep patch:diff pathauto 3628857
  upkeep patch:diff pathauto 3628857 --latest | delta

stdout is the patch and nothing else.

```
upkeep patch:diff <module> <issue> [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--file=FILE` | Print this exact attachment by filename instead of choosing (e.g. 3597808-9-d11.patch) |
| `--latest` | Take the newest patch without asking, even when the issue carries several |
| `--url=URL` | Fetch the patch from this URL instead of the issue's attachments |

## `upkeep patch:promote`

Converts a patch contribution into a branch you can open a merge request from.

  upkeep patch:promote pathauto 3597857
  upkeep patch:promote pathauto 3597857 --latest
  upkeep patch:promote pathauto 3597857 --file=NAME
  upkeep patch:promote pathauto 3597857 --partial

The commit credits whoever posted the patch, by name, in the message —
promoting moves somebody else's work into history, and the commit is the
durable record of whose it is. Nothing is pushed: run upkeep issue:publish
afterwards, which is the step that puts it on drupal.org.

Afterwards, upkeep check <module> runs the suite against the
branch it made, and upkeep env:dev <module> prints the site URL. A patch that only
applied with reduced context is a weaker guarantee than a merge request
implies, so checking before you publish is worth the minutes.

--partial is for a patch that will not apply at all. Every hunk that still fits
lands on the branch and the rest is left as <file>.rej beside the file it could
not change, which is where a re-roll starts. Nothing is committed — the commit
carries the patch author's name, and half their patch is not what they wrote —
so resolve the rejects, delete the .rej files, commit, and publish. It exits 1,
because the patch did not apply.

```
upkeep patch:promote <module> <issue> [flags]
```

Changes **your working copy**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--branch=BRANCH` | Work branch to promote onto (default: the drupal.org <nid>-<slug> convention) |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--file=FILE` | Apply this exact attachment by filename instead of choosing (e.g. 3597808-9-d11.patch) |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--latest` | Take the newest patch without asking, even when the issue carries several |
| `--no-update` | Do not fetch the base branch first; check against the working copy's base as it stands |
| `--partial` | When the patch will not apply, keep the hunks that still fit and leave the rest as .rej files to resolve by hand — the start of a re-roll rather than a refusal |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--url=URL` | Fetch the patch from this URL instead of the issue's attachments (a fork, a re-roll posted elsewhere) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep patches`

Issues carrying patch files, and how each relates to a merge request — the
contributions the MR-centric dashboard cannot see.

  upkeep patches                  every registered module
  upkeep patches --module=pathauto
  upkeep patches --without-mr     only what no branch carries

To check one: upkeep patch:check <module> <issue>. An MR shown as "empty"
carries no commits, so any patch beside it is the only work there is —
see upkeep explain "empty MR".

```
upkeep patches [flags]
```

Changes **nothing**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--module=MODULE` | Only scan this module (default: all registered modules) |
| `--without-mr` | Only issues no merge request carries — omit those where a patch sits alongside a real MR |

## `upkeep prune`

Reclaim disposable state (environment trees, engine projects, materialized
snapshots). Dry-run by default: without --yes the command only lists deletion
candidates with their reclaimable sizes.

Protected regardless of any flag combination:

  * base artifacts (<cockpit>/base-artifacts/) — canonical, expensive to rebuild
  * committed fixture dumps (module tests/fixtures/*.sql.gz, <cockpit>/fixtures/*.sql.gz)
  * keep-marked items: touch <project>/.keep to keep a whole environment, or
    <artifact>.keep (e.g. materialized/<name>.sql.keep) to keep one snapshot.

Environments are always disposed through the engine adapter (containers and
named volumes released with the tree); pruned state regenerates on demand.

```
upkeep prune --trees|--snapshots|--projects|--all [flags]
```

Changes **the cockpit**. Careful: it deletes environments, cached results and fixture snapshots, with --yes.

**Options**

| Option | What it does |
| --- | --- |
| `--all` | Prune everything disposable: trees, volumes, and snapshots |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--keep-latest=KEEP-LATEST` | Snapshots: keep this many newest snapshots per project regardless of age Default: `0`. |
| `--older-than=OLDER-THAN` | Only prune items unused for at least this long (e.g. 30d, 12h); items of unknown age are then excluded |
| `--projects` | Prune whole engine projects: trees plus their named volumes, via the adapter teardown |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--snapshots` | Prune materialized fixture snapshots (their committed .sql.gz dumps can rebuild them at any time) |
| `--trees` | Prune disposable environment trees (disposed via the adapter teardown, which also releases the engine project) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--yes` / `-y` | Actually delete. Without this flag the command is a dry run and deletes NOTHING |

## `upkeep release`

Tags a release of a module on git.drupalcode.org, after checking it against
drupal.org's rules, and prints the link for creating the release node with the
release notes ready to paste.

  upkeep release liquid_voting 2.1.3
  upkeep release liquid_voting 2.2.0 --ref=2.1.x
  upkeep release liquid_voting 2.1.3 --dry-run

The version must be newer than the latest release on its line, and is tagged
on that line's branch — X.Y.Z on X.Y.x (or X.x), 8.x-1.5 on 8.x-1.x — at the
branch's tip. When the branch does not exist yet, --ref names the commit to
create it from, and the branch and tag are pushed together.

Shows the tag, commit, branch and draft notes first. The notes go to stdout as
HTML for the release node's body (as notes --format=html writes them);
everything else goes to stderr. Pushes over SSH, as publish does, and needs no
token and no environment.

This writes to drupal.org under your name, so it asks before pushing, and with
no terminal to ask at it refuses unless --yes is passed. --dry-run checks and
shows everything and pushes nothing.

```
upkeep release <module> <version> [flags]
```

Changes **drupal.org**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--dry-run` | Check and show everything, and push nothing |
| `--ref=REF` | Commit, tag or branch to create the release branch from, when it does not exist yet |
| `--yes` / `-y` | Go ahead without a terminal to confirm at — pushing a release tag is deliberate |

## `upkeep release:notes`

Drafts release notes for a module — every merge request merged into a
release branch since the last tag on that branch, on stdout ready to paste into
a release.

  upkeep release:notes pathauto
  upkeep release:notes liquid_voting --branch=2.0.x
  upkeep release:notes liquid_voting --format=html
  upkeep release:notes project/conditions_helper > notes.md

--format=html is the body of a drupal.org release node: h3, ul, li and a only,
the tags drupal.org's release text format keeps, with titles and names escaped.
It leaves out the heading — drupal.org shows the project, version and date —
and says the range it covers on stderr instead.

What is new is decided by git history: a merge request is listed when the
commit it landed as is in <last tag>..<branch>. Without --branch the newest
release branch (2.1.x over 2.0.x, 2.x over 8.x-1.x) is used, falling back to
the project's default branch; the heading names the branch either way.

Drafts; it never tags (upkeep release does that). The module is resolved
through the cockpit registry when there is one, and taken as a project path
when there is not.

```
upkeep release:notes <module> [flags]
```

Changes **nothing**.

**Options**

| Option | What it does |
| --- | --- |
| `--branch=BRANCH` | Release branch to draft for (default: the newest release branch, else the default branch) |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--format=FORMAT` | Output format: markdown or html (drupal.org's release node) Default: `markdown`. |

## `upkeep security:check`

Runs the full check suite against the security checkout holding the current
directory, as upkeep check does for an ordinary working copy.

  cd "$(upkeep security:checkout <fork-url>)"
  upkeep security:check

Needs no token and reaches nothing private: the environment is already there.
Caches nothing, so no result about unreleased code can reach the dashboard or the
fast-lane gate. It never rebuilds a stale checkout, because that clones the fork
again and needs a person to type the token; it names the command that does.

Exits 0 all green, 1 a check failed, 2 it could not run at all.

```
upkeep security:check [flags]
```

Changes **an environment**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |

## `upkeep security:checkout`

Clones a private security fork into an environment of its own, for testing a fix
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
upkeep status and prune do not list it; remove it with upkeep security:remove.

```
upkeep security:checkout <fork-url> [flags]
```

Changes **an environment**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |
| `--version=VERSION` | Target core major version; must be one the module tracks. Defaults to the first core version listed for it. |

## `upkeep security:release`

Applies the fix in the security checkout holding the current directory to the
public project's release branch, as one commit with a generic message, and
pushes that commit and its tag together.

  cd <the security checkout>
  upkeep security:release 2.0.5
  upkeep security:release 2.0.5 --dry-run

Run it only once the Security Team has given the go-ahead. The fix is the
checkout's last commit: everything it has that the release branch does not,
squashed, so the fork's own history and commit messages stay private. Commit
the fix first, and push it to the fork so the commit released is the commit
reviewed; upkeep warns when the checkout's branch is ahead of the fork.

Needs no token: the fix comes from the checkout on this machine, the release
branch is cloned anonymously, and the push is over SSH, as release does. The
version follows release's rules, and the line's branch must already exist.

Warns, without refusing, outside the usual window (a Tuesday after 17:00 UTC)
and when the fix includes test files, which the Security Team asks to be
committed after the advisory. Shows the commit before pushing and asks; needs a
person at a terminal, and has no --yes. --dry-run builds and shows the commit,
and pushes nothing. Ends with the link for creating the release on drupal.org,
where "Security update" must be ticked.

```
upkeep security:release <version> [flags]
```

Changes **drupal.org**.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--dry-run` | Build and show the commit, and push nothing |
| `--message=MESSAGE` | The commit message; keep it generic, it is public before the advisory is Default: `Security fix`. |

## `upkeep security:remove`

Removes the environments security:checkout made for a fork, on every core.

  upkeep security:remove <fork-url>

Refuses one whose working copy holds work that exists nowhere else (uncommitted
changes, unpushed commits, a local branch), as any teardown does, and says how
to clear it. Prune never removes these, because it cannot tell them apart from
the module's ordinary environments without naming the module.

```
upkeep security:remove <fork-url> [flags]
```

Changes **an environment**. Careful: it deletes the fork's security checkouts, refusing any that hold local work.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |
| `--verbose` / `-v` | Show every line of the engine's own output rather than the latest |

## `upkeep status`

Report cockpit state.

--disk itemizes real measured disk usage per module, core version and category: project trees, materialized snapshots, engine volumes, base artifacts and fixture dumps, with totals.

```
upkeep status [flags]
```

Changes **nothing**; `--json` for one JSON document on stdout.

**Options**

| Option | What it does |
| --- | --- |
| `--cockpit=COCKPIT` | Path to the cockpit directory (defaults to $UPKEEP_COCKPIT, then the nearest directory at or above the current one holding a registry) |
| `--disk` | Itemize disk usage (project trees, materialized snapshots, engine volumes, base artifacts, fixture dumps) with totals |
| `--json` | Emit the result as a single JSON document on stdout instead of a table |
| `--projects-root=PROJECTS-ROOT` | Directory holding the engine environments (defaults to $UPKEEP_PROJECTS_ROOT, then <cockpit>/projects/ if it exists, then ~/.upkeep/projects) |

## `upkeep version`

Print the upkeep version

```
upkeep version
```

Changes **nothing**.
