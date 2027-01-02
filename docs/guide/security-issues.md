# Security issues

Security issues for Drupal projects are worked in a private fork per issue, in the
`security` group on git.drupalcode.org: `security/<issue>-<module>-security`. The issue
itself is work item 1 in that fork. Nothing from one goes public before the
coordinated release that the Security Team arranges with you.

upkeep helps with two parts of that: **testing your fix across the checks drupal.org CI
runs, on your own machine, before the release**, and **making the release** once the
Security Team gives the go-ahead. It does not read, list or comment on security issues,
and it never pushes to the fork: those stay in your browser and your own git.

The Security Team's pages are the authority, and this guide follows them:

- [Contacted by the Security Team. Now what?](https://classic.drupal.org/drupal-security-team/contacted-by-the-security-team-now-what)
- [Security issues on git.drupalcode.org](https://classic.drupal.org/drupal-security-team/security-team-procedures/security-issues-on-gitdrupalcodeorg)
- [Working safely in a private security fork](https://classic.drupal.org/drupal-security-team/working-safely-in-a-private-security-fork)

## Before you start: a token for the fork

Make a **fine-grained** personal access token on git.drupalcode.org for that fork alone:
Code: Download to clone, plus Code: Push if you will push your fix. Give it a short
expiry. Keep it out of everything upkeep or an agent reads (`UPKEEP_GITLAB_TOKEN`,
`~/.config/upkeep/drupal-pat`); you type it when git asks. See
[GitLab token](gitlab-token.md#security-issues).

## Check out the fork

In your own terminal:

```bash
upkeep security:checkout https://git.drupalcode.org/security/<issue>-<module>-security
```

Any URL inside the fork works, including the issue's own page (`.../-/work_items/1`).
Add `--version=10` for a core other than the module's first.

This builds an environment as `check` uses, with two differences:

- **Its working copy is a clone of the fork.** git asks for your username and a
  password during the clone. At the password prompt, paste the token, not your account
  password: git.drupalcode.org accepts only a token there. upkeep never sees it, and git is told not to store it, both
  for the clone and in the checkout itself, so a later push asks again.
- **The public project is a remote named `public`, with the push URL `no-push`.** You
  can fetch it to compare with what is released; nothing can be pushed to it from here.

It prints the working copy's path on stdout and nothing else, so you can go straight
there:

```bash
cd "$(upkeep security:checkout <fork-url>)"
```

It needs you at a terminal and has no `--yes`, so an agent or a script cannot run it.

## Test your fix

From anywhere inside that working copy:

```bash
upkeep security:check
```

This runs the same suite as [`upkeep check`](checks.md) against what the working copy
holds, uncommitted edits included. It needs no token, reaches nothing private, and
**caches nothing**, so no result about unreleased code reaches the dashboard or the
fast-lane gate. An agent working in the checkout may run it.

If the checkout has gone stale (say, you rebuilt the base artifacts for that core),
`security:check` does not rebuild it, because a rebuild clones the fork again and needs
you to type the token. It tells you to run `security:checkout` again. That refuses to
rebuild over work that exists only in the checkout, as every rebuild does.

**Each core is its own checkout.** To test on another core, run `security:checkout`
again with `--version`. Move your work between the two with git: commit in one, then
in the other run `git pull <path of the first working copy> <branch>`, which needs no
token.

## What upkeep refuses in a security checkout

Every command that acts in public refuses to run from inside a checkout whose remote is
in `security/` or `drupal-security/`: `issue:publish`, `mr:needs-work`, `mr:comment`,
`mr:merge`, `release`, `issue:create`, and the `issue:` commands that post. There is no
`--yes` to get past it, and dry runs are refused too. See
[Agents](agents.md#security-issues).

## Push your fix for review

Push your fix to the fork yourself, from the working copy, and open the merge request in
the fork as the Security Team's page describes. git asks for the token again.

## Release

Once the Security Team gives the go-ahead (usually on an agreed Tuesday, after 17:00
UTC), in your own terminal, from inside the checkout:

```bash
upkeep security:release 2.0.5 --dry-run   # build and show the commit, push nothing
upkeep security:release 2.0.5
```

This:

1. Checks the version as [`upkeep release`](review-and-merge.md#cutting-a-release)
   does: newer than the last release on its line, and on that line's branch, which
   must already exist.
2. Takes the fix from the checkout's last commit: everything it has that the release
   branch does not. Commit the fix first; uncommitted changes are refused.
3. Applies it to the tip of the release branch in a scratch clone of the public project,
   as **one commit with a generic message** ("Security fix", or `--message`), so the
   fork's own commits and their messages stay private. If it doesn't apply cleanly,
   bring the fix up to date in the fork and run it again.
4. Shows the commit, the files it changes and where it goes, then asks.
5. Pushes the commit and the tag together over SSH: both land or neither does. If
   anything reached the branch in the meantime, nothing is pushed.

It needs no token: the fix comes from the checkout on your machine, and the public
project is read anonymously and pushed to over SSH, as `release` does. It needs you at
a terminal, with no `--yes`.

It warns, without refusing, when:

- it is not Tuesday after 17:00 UTC;
- the fix includes test files, which the Security Team asks you to commit after the
  advisory;
- the checkout's commit is on no branch of the fork, as of git's last fetch, so the
  Security Team cannot have reviewed it (a branch you made locally and never pushed is
  the usual case);
- the checkout's branch in the fork has moved on from the commit, so the reviewed fix may
  include more than what would be released.

It ends with the link for creating the release on drupal.org. Choose the tag, tick
**Security update**, and keep the notes to the advisory; the Security Team publishes
the advisory itself.

## Afterwards

Remove the checkouts for a fork, on every core:

```bash
upkeep security:remove <fork-url>
```

It refuses any checkout whose working copy holds work that exists nowhere else, and
says how to clear it. `upkeep status` and `upkeep prune` do not list or remove security
checkouts: their names are a hash, so that nothing listing your environments can tell
which module has an unreleased security issue.
