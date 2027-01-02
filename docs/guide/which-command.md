# Which command do I want?

Every command, organised by what you are trying to do rather than by name.

The [command reference](../commands.md) lists every command, every flag and
what each one changes. This page is the other question: *given where I am, what
do I run?* Each answer links to the guide that covers it properly.

## Start here, always

```bash
upkeep dashboard
```

Everything open across every module you watch, one line each. Name a module —
`upkeep dashboard pathauto` — and every row carries a plain-English status
**and the command to run next**. If you remember nothing else on this page,
remember that the dashboard tells you what to type.

## By what you are trying to do

### Find out what needs attention

| You want | Run |
| --- | --- |
| The overview across every watched module | `upkeep dashboard` |
| One module's rows in detail | `upkeep dashboard <module>` |
| Every open issue, including ones nobody has touched | `upkeep issues <module>` |
| Only issues nobody has contributed to | `upkeep issues <module> --unclaimed` |
| Issues on one release line, or matching some words | `upkeep issues <module> --branch=2.0.x --search="…"` |
| What one issue asks for, and every comment on it | `upkeep issue <module> <nid>` |
| Issues carrying patch files rather than merge requests | `upkeep patches [<module>]` |
| What a word in the output means | `upkeep explain <term>` |

[The dashboard →](./dashboard.md) · [Work on an issue →](./issue-loop.md) ·
[Patch contributions →](./patches.md)

### Judge somebody else's contribution

| You want | Run |
| --- | --- |
| A verdict on a merge request | `upkeep mr:check <module> <iid>` |
| To read its changes | `upkeep mr:diff <module> <iid>` |
| To write a review on its lines | `upkeep mr:diff <module> <iid> --review` |
| To post your review as inline comments | `upkeep mr:comment <module> <iid>` |
| The logs of its failed CI jobs | `upkeep mr:logs <module> <iid>` |
| A verdict on a specific core version | `upkeep mr:check <module> <iid> --version=12` |
| To look at it in a browser, with a login | `upkeep mr:review <module> <iid>` |
| A verdict on a patch posted to an issue | `upkeep patch:check <module> <nid>` |
| To read a patch posted to an issue | `upkeep patch:diff <module> <nid>` |
| To merge the ones that cleared every gate | `upkeep mr:merge --fast-lane` |
| To tell a contributor it needs work | `upkeep mr:needs-work <module> <iid>` |

`mr:check` runs the suite; `mr:diff` shows the code; `mr:review` runs nothing and hands
you a URL. Green checks, reading the change and looking at the thing are different
acts, and you usually want all three.

[Running checks →](./checks.md) · [Review a merge request →](./reviewing-an-mr.md) · [Review and merge →](./review-and-merge.md)

### Do the work yourself

| You want | Run |
| --- | --- |
| To start a fix for an issue | `upkeep issue:start <module> <nid>` |
| To check what you have written, on any branch | `upkeep check <module>` |
| To push it and open a merge request | `upkeep issue:publish <module> <nid>` |
| To take over somebody's merge request | `upkeep mr:checkout <module> <iid>` |
| To build on somebody's patch | `upkeep patch:promote <module> <nid>` |
| A shell, a path, or a running site to poke at | `upkeep env:dev <module>` |

[Work on an issue →](./issue-loop.md) ·
[Take over an MR →](./taking-over-an-mr.md) ·
[Working in an environment →](./environments.md)

### Act on an issue on drupal.org

These wrap [drupalorg-cli](./install.md#requirements), so they need PHP and
drupalorg-cli 0.10.3+.

| You want | Run |
| --- | --- |
| An issue fork for an issue | `upkeep issue:fork <module> <nid>` |
| Push access to that fork | `upkeep issue:get-access <module> <nid>` |
| To assign it to yourself (or name users) | `upkeep issue:assign <module> <nid> [users...]` |
| To unassign, or replace the assignees | `upkeep issue:unassign` / `issue:reassign <module> <nid> <users...>` |
| To add, remove or replace labels | `upkeep issue:label` / `issue:unlabel` / `issue:relabel <module> <nid> <labels...>` |
| The fork as a git remote in the module working copy | `upkeep issue:setup-remote <module> <nid>` |
| A fork branch checked out in the working copy | `upkeep issue:fork-checkout <module> <nid> [branch]` |

[Forks, access, assignees and labels →](./issue-loop.md#forks-access-assignees-and-labels)

### Work on a private security issue

| You want | Run |
| --- | --- |
| The issue's private fork in an environment of its own (at your terminal) | `upkeep security:checkout <fork-url>` |
| To check your fix, from inside that checkout | `upkeep security:check` |
| To release the fix, once the Security Team says go (at your terminal, from inside the checkout) | `upkeep security:release <version>` |
| To remove those checkouts afterwards | `upkeep security:remove <fork-url>` |

[Security issues →](./security-issues.md)

### Set upkeep up, or keep it tidy

| You want | Run |
| --- | --- |
| A cockpit, first time | `upkeep init <path>` |
| The per-core building blocks every environment copies | `upkeep base-artifacts:build --version=11` |
| To watch a module | `upkeep module:add <module>` |
| To test a module against another core version | `upkeep module:cores <module> <core>` |
| To stop watching one | `upkeep module:remove <module>` |
| To let environments install a package despite its security advisories | `upkeep advisories:ignore <package> --reason="…"` |
| To see where the disk went | `upkeep status` |
| To get the disk back | `upkeep prune` |

[Set up a cockpit →](./cockpit.md) ·
[Base artifacts →](../base-artifacts.md) ·
[Disk housekeeping →](../reference/disk.md)

## What will it do to me?

Three things are worth knowing before you run something unfamiliar. All three
are generated per command in the
[command reference](../commands.md#what-each-one-does-to-you); the shape of the
answer is this:

**Most of the surface changes nothing.** Every command that only reads —
`dashboard`, `issues`, `patches`, `status`, `explain`, `release:notes`, `env:path`,
`modules`, `issue`, `version`, `base-artifacts:status` — is safe to
run at any time, in any state.

**Thirteen commands write to drupal.org**, and only those:

| Command | What it does out there |
| --- | --- |
| `issue:publish` | pushes your branch and opens a merge request |
| `mr:merge` | merges one, after asking you about it |
| `release` | pushes a release tag, and the release branch when it is new |
| `mr:needs-work` | posts a comment |
| `issue:create` | opens an issue, where the issues are on GitLab (on drupal.org it prints the link instead) |
| `issue:fork`, `issue:get-access` | posts `/do:fork` or `/do:get-access` on the issue |
| `issue:assign`, `issue:unassign`, `issue:reassign` | changes who the issue is assigned to |
| `issue:label`, `issue:unlabel`, `issue:relabel` | changes the issue's labels |
| `module:add` | nothing — but it reads *your* memberships, so it needs a token |

(`module:add` is in the table for its token, not because it writes.) Those
are the only commands that need a **GitLab token** — except `release`, which
pushes over SSH as `git push` would and needs no token at all. Everything else reads
anonymously, because git.drupalcode.org serves a public project's merge
requests, refs, forks and raw files without one.

**They also need somebody present.** `issue:publish`, `mr:needs-work`, `release`,
`issue:create` and the eight other `issue:` commands above refuse when there is no terminal to confirm at, unless
you pass `--yes`; `mr:merge` refuses
outright, because an approval it consumes is one only a human can give. So a
script, a pipe or an agent cannot open a merge request or comment on somebody's
issue by accident:

```bash
echo | upkeep issue:publish pathauto 3223746
# Error: publishing pushes your branch and opens a merge request on
# drupal.org under your name, and there is no terminal here to confirm
# at. Re-run with --yes if that is what you meant
```

```bash
echo | upkeep issue:label pathauto 3223746 "Needs tests"
# Error: issue:label labels project/pathauto#3223746 under your name, and
# there is no terminal here to confirm at. Re-run with --yes if that is what
# you meant
```

`mr:needs-work --dry-run` is exempt, since it prints the comment and posts
nothing.

**Seven can lose something.** Nothing else can:

| Command | What it can lose |
| --- | --- |
| `prune` | environments, cached results and snapshots — **only with `--yes`**, and it lists candidates first |
| `mr:merge` | nothing local, but the merge itself is not undoable from here |
| `module:remove` | the module's core list, which is recorded nowhere else |
| `base-artifacts:build --force` | that core's existing artifact set |
| `issue:reassign`, `issue:relabel` | the issue's current assignees or labels, which they replace |
| `env:exec` | anything the command you hand it does |

Plus one category rather than a command: `mr:check`, `mr:review`, `patch:apply` and
`patch:check` **force-update the disposable branch they own** — `mr-<iid>` or
`patch-<nid>` — on every run. A commit you make on one of those is a commit
waiting to be destroyed. That is what `upkeep mr:checkout` and `upkeep issue:start`
exist for: they put you on a branch upkeep never resets.

## Fixtures

`--fixture=<name>` loads a named database fixture before the command does its
work. It is offered by three commands:

```bash
upkeep mr:check <module> <iid> --fixture=smoke
upkeep patch:check <module> <nid> --fixture=smoke
upkeep mr:review <module> <iid> --fixture=smoke
```

**Nothing loads a fixture unless you ask.** There is no default and no
automatic selection — a check runs against a clean minimal install until you
name one, which is what keeps a verdict reproducible. An unknown name aborts
before any check runs rather than quietly testing the wrong state.

Loading one **overwrites the environment's database**. That is the whole point
on `check`, `mr:check` and `patch:check`, whose environments are about to be used and
discarded. On `mr:review` it is worth a thought: you may have been poking at that
site.

[Fixtures →](./fixtures.md)

## The flags you will actually use

Four appear nearly everywhere:

| Flag | What it does |
| --- | --- |
| `--version=N` | the target **Drupal core major**, never an upkeep version. Defaults to the first core the module tracks |
| `--cockpit=<path>` | which cockpit to use, if not `$UPKEEP_COCKPIT` or the nearest directory at or above the current one holding a `registry.yml` |
| `-v` | every line of the engine's own output, rather than the latest. The way to see a truncated check report in full |
| `--fixture=<name>` | on the three commands above |
| `--json` | one JSON document on stdout instead of a table, on the ten commands a program reads |

`upkeep <command> --help` is authoritative for the rest, and
[the reference](../commands.md) lists them all in one page.

If you are scripting any of this, read [structured output](../reference/json.md)
rather than parsing the tables: the
columns truncate titles and are free to change, and the JSON is a contract.

## Pointing an agent at this

There is a skill for that, and a gate behind it. See [Agents](./agents.md).

## Exit codes

Three, and they mean the same thing everywhere:

| Code | Meaning |
| --- | --- |
| `0` | upkeep did what you asked |
| `1` | the work it supervised failed — a red check, a patch that would not apply |
| `2` | upkeep could not do the job — a bad argument, no environment, no credential |

So `1` is about your code and `2` is about your setup.

[Exit codes →](../reference/exit-codes.md)
