# Running checks

The isolated check flow: what it runs, how it matches drupal.org CI, and what it honours from your module.

## Check what you are working on

```bash
upkeep check widget --version=11
```

Runs the full suite against whatever the module working copy is currently on —
after `issue:start`, after `patch:promote`, or after your own edits. It needs no
merge request and no GitLab token, names the branch it checked, and warns if
the tree has uncommitted changes (they are included in the run).

**It caches nothing.** Every other check result is keyed by a subject and a
revision — an MR and its head SHA, a patch and its source URL — so the
dashboard can tell a fresh pass from one about work that has since moved. A
working copy has neither, and an entry keyed on a guess would put
permanently-fresh-looking evidence in front of the fast-lane gate. So this mode
reports and exits, which is all "did I break it?" needs.

Pair it with `upkeep env:dev widget` when you want to click through the site.

## Check an MR

```bash
upkeep mr:check field_visibility_conditions 2 --version=11
```

runs that MR through the full isolated flow: ensure the (module × core)
environment exists (built from the base artifact on first use), apply the MR
by symlink, run every check, print the per-check report,
and cache the results where the dashboard reads them.

Flags: `--version=N` selects the target core major (must be tracked by the
module's registry entry; defaults to the first one listed). `--fixture=NAME`
loads a named database fixture before checking (see Fixtures below). Note
that `--version` is *always* the core selector — `upkeep --version` does not
print an application version, by design.

See [Exit codes](../reference/exit-codes.md) for what `check` returns.

## Your module's own phpstan.neon and phpcs.xml.dist are honoured

Both tools discover their configuration from the working directory, and CI
runs them from **inside the module** — `.phpstan-base` opens with
`cd $DRUPAL_PROJECT_FOLDER`, `.phpcs-base` with `cd $CI_PROJECT_DIR` — so a
module that ships its own config gets it used, and the gitlab_templates
default is only a fallback.

upkeep now does the same — it used to run both with only the template it had
just downloaded in view, so your level, baseline, ignores and ruleset were
silently ignored and the check reported a verdict against rules your project
does not use.

It gets there by *naming* your config rather than by changing directory into
your module, and that difference matters: in CI the module repo root is where
`composer install` put `vendor/`, but under ddev-drupal-contrib your module is
a checkout symlinked into a site whose `vendor/` lives at the project root. Run
from inside the module, every vendor-relative path in a ruleset breaks —
`Referenced sniff "./vendor/drupal/coder/coder_sniffer/Drupal" does not exist`.
So the working directory stays where `vendor/` actually is.

The fallback config is kept at the project root rather than written into your
module: CI drops it beside the code because the container is thrown away, but
here that directory is your git checkout, and two untracked files in it would
make the next `patch:apply` or `issue:start` refuse on a dirty working copy.

Your module's own `require-dev` is installed alongside the check toolchain,
because a ruleset that references `./vendor/phpcompatibility/…` needs the
package your module requires and the site does not. CI has it because
`composer install` runs in your module's repository; here your module is
linked into the site rather than installed as a package, so nothing installs its
dev requirements. If any of them cannot be installed the run carries on with a
warning — a version conflict in a linting dependency should not take down your
tests.

## ESLint, Stylelint and CSpell run as CI runs them

The suite includes drupal.org CI's three front-end jobs, run the way
gitlab_templates runs them: with core's node modules, core's `.eslintrc`,
`.stylelintrc.json` and `.prettierrc.json`, and your module's own config files
where it ships them. CSpell uses your `.cspell.json` (or the template default)
prepared by the template's own `prepare-cspell.php`, so your
`.cspell-project-words.txt` and `_CSPELL_*` variables apply.

**Your `.gitlab-ci.yml` decides what runs.** `SKIP_ESLINT`, `SKIP_STYLELINT`
and `SKIP_CSPELL` turn a job off here too, and `_ESLINT_EXTRA`,
`_STYLELINT_EXTRA` and `_CSPELL_EXTRA` are honoured (`_ESLINT_EXTRA` defaults
to `--quiet`, as in CI). As in CI, ESLint runs only when the module has `.js`
or `.yml` files and Stylelint only when it has `.css` files; otherwise the
check reports `no-tests`.

**Your working copy is never touched.** CI's jobs write into the project as
they go (a `*.min.js` line in `.eslintignore`, a linked `.prettierrc.json`, a
rewritten `.cspell.json`). upkeep runs them in a scratch copy at
`<environment>/.upkeep-lint/<module>` instead, so nothing untracked ends up in
the branch you publish. Findings name paths inside that copy.

The first front-end check in an environment runs `yarn install` in core, which
takes a minute or two and needs the network; after that it is a file check.

## The deprecation check runs upgrade_status

`deprecation` reports what your module must change before the next major
core. The engine add-on has no command for it, so upkeep installs
[upgrade_status](https://www.drupal.org/project/upgrade_status) in the
environment the first time the check runs (`composer require --dev`), enables
it and your module, and runs `drush upgrade-status:analyze <module>`.

It fails when upgrade_status finds anything for the next major. Notes that
only matter for a later major, listed under "After Drupal 12" on a Drupal 11
environment, are shown but do not fail it. drupal.org CI has no deprecation
job, so this check can be red while CI is green: you can fix the findings now,
or wait until you add the next major to `core_version_requirement`.

If no upgrade_status release supports the environment's core yet, the check
reports `unavailable` with composer's reason and does not block the run.

upgrade_status reads your code; it does not run it. An API that is removed
only at runtime, which PHPUnit reports as a deprecation, will not show up
here, so look at the PHPUnit output too.

## The install check also checks your config schema

`module_install` installs the module, and when that passes it runs every file
in `config/install` and `config/optional` — the module's and each submodule's —
through core's config schema checker, the one Functional tests use. Each
problem is reported by file, key and kind:

```text
Warning: config schema: 2 problem(s) in the module's default configuration (a warning for now, not a failure):
  config/install/views.view.user_delegations.yml display.default.display_options.fields.scope_identifier.settings.link_to_entity: wrong type: variable type is boolean but applied schema class is Drupal\Core\TypedData\Plugin\DataType\StringData
  modules/liquid_voting_demo/config/install/field.field.node.decision.field_liquid_vote.yml default_value.0.enabled: no schema
```

This matters most for a module with no Functional tests, because then
drupal.org CI never runs the schema checker either and problems sit there
until somebody adds a test. For now it is a **warning**: the install check
still passes, so a module with existing problems does not suddenly fail.

Two kinds of file are skipped and listed as "not checked", because checking
them would report problems the site will never have: a file whose module or
theme dependencies are not installed (Drupal would not install it either), and
an uninstalled submodule that ships its own schema (Drupal loads that schema
only once the submodule is installed).

## When a check disagrees with CI

Two differences from CI are closed for you rather than reported. **The
toolchain is the one CI installs for your core**: `drupal/core-dev` is pinned
to exactly the installed core, and coder comes from it, so an 11.4 environment runs coder 8.3
as CI does. **PHPStan analyses for the PHP CI runs on**, which is the minimum
PHP the core supports (8.3 for Drupal 11), whatever PHP the environment runs.
Each run says which:

```
Analysing for PHP 8.3, the minimum drupal/core supports and the PHP drupal.org CI runs on.
```

A module that sets `phpVersion` in its own PHPStan config keeps it. PHPUnit
still runs on the environment's PHP.

Three things make upkeep's phpcs or phpstan report something CI does not, or
the reverse. The first is the usual one.

**The standards are versioned, and the core you ask for picks them — and the
two can want opposite things.** Every run names them:

```
Checking with drupal/coder 9.0.1, squizlabs/php_codesniffer 4.0.1.
```

`--version=12` installs `drupal/core-dev:^12`, which requires coder `^9`,
which requires PHP_CodeSniffer `^4`. A module whose branch declares
`^10.3 || ^11` has its own CI running coder 8 on PHPCS 3. Both are right about
their own core, and the newer standard legitimately finds things the older one
does not — which is the point of checking against a core you are preparing for.
Compare that line with the versions CI prints in its own phpcs job before
concluding anything is broken.

**Do not run phpcbf from a check against a core your module does not declare
yet.** The standards are not merely stricter and laxer: on a real file coder 9
and coder 8 wanted *opposite* formatting, so `phpcbf` under coder 9 produced a
file coder 8 rejected and the fix had to be reverted. A file cannot satisfy
both. While your branch declares `^10.3 || ^11`, coder 8 is the gate that
decides whether your work merges, and the core-12 findings become real when
your own CI starts running core 12.

upkeep says so before the checks run, rather than leaving you to find out:

```
Warning: jumplinks declares core_version_requirement "^10.3 || ^11", which
does not include core 12. The phpcs and phpstan findings below come from that
core's coding standard, which the module's own CI does not use — treat them as
a preview of the work, not as a defect list. Applying them, phpcbf included,
can fail the CI that gates this branch.
```

They still fail the run. A maintainer wants to know, and a verdict that went
green on a standard it could not satisfy would be its own kind of lie.

**CI's phpcs and phpstan jobs are `allow_failure: true` by default.** Unless
the project sets `_PHPCS_ALLOW_FAILURE=0`, a red phpcs job does not fail the
pipeline — so "CI is green" and "CI found nothing" are different statements.
upkeep treats a non-zero exit as a failure, because a maintainer deciding
whether to merge wants to know.

**Your `_PHPCS_EXTRA`, `_PHPSTAN_EXTRA` and `_PHPUNIT_EXTRA` are honoured**,
read from your module's `.gitlab-ci.yml`, so a check tuned for CI is tuned
here. One exception: a value containing shell metacharacters is refused and
said so. They are spliced into a command line, and upkeep runs checks against
other people's contributions — a bot branch, a patch from a stranger — so the
file is not trusted to do that. The run names the variable it ignored, because
the verdict then differs from CI's by exactly those arguments.

A ruleset kept where CI's fetcher looks — `.gitlab-ci/assets/phpcs.xml.dist`
or `.gitlab/assets/phpcs.xml.dist` — is used, as CI uses it, when your module
ships no root-level `phpcs.xml`.

## An MR is checked the way CI checks it

GitLab publishes two refs for every merge request:

- `refs/merge-requests/<iid>/head` — the contributor's branch.
- `refs/merge-requests/<iid>/merge` — that branch merged into the **current**
  tip of the target.

**CI analyses the second one**, and so does upkeep. The distinction is not
academic: an MR branch is a commit or two of work sitting on the target *as it
was when the branch was cut*, and fetching it gets you the newest version of
that — not the target's newer commits, which were never pushed to it. Measured
on pathauto, branches run 7 to 41 commits behind, and **23 of 25 open merge
requests have a merge tree that differs from their head tree**. Checking the
branch meant agreeing with CI by luck.

When GitLab publishes no merge ref, it could not merge the branch into its
target — normally a conflict. upkeep checks the branch alone and says so,
because a branch-only verdict is not the one CI would give.

Local check results are keyed on that merge ref's SHA, not the branch head's.
The merge tree changes when **either** side moves, so a result keyed on the
head would still read as current after the target gained a commit — the same
"evidence about a tree nobody checked" one level down. When a commit lands on
the target, your cached results for that branch go stale and say so.

## The base is brought up to date first

Every command that cuts a branch — `patch:apply`, `patch:check`,
`patch:promote`, `issue:start` — fetches the base from origin first and cuts from
what came back. This is not a convenience; it is the difference between a
verdict that means something and one that does not.

**drupal.org's CI does not check your branch.** It checks
`refs/merge-requests/<iid>/merge`: your work merged into the *current* tip of
the target. A module working copy is cloned once, so its `2.0.x` sits still
while drupal.org's moves on — and a patch checked on top of a stale base is
checked against code CI will never run.

That failure is silent, because git has nothing to complain about. A real
case: a base sixteen months old, a target since rewritten for Drupal 12 (the
module file moved to OOP hooks and lost a `use` import), and a patch that only
added a function. The merge was clean. In the merged file the added block was
the only thing still naming the imported class, with no import left, so it
resolved to the global namespace. Local check green; CI red on one line, with
no hint that the two had looked at different code.

When the base has moved you are told how far:

```
2.0.x was 47 commits behind origin — updated. CI tests your work merged into
this, so a check against the old tip could have disagreed with it.
```

The local base is fast-forwarded when it can be, and **never reset**. A base
carrying your own commits is left exactly as it is, and upkeep says so and
cuts from origin anyway — because that is what CI merges into, and because
discarding unpushed work to tidy a check is not a trade it gets to make.

If the fetch fails, upkeep **refuses** (exit 2) rather than checking against
the stale base. Everywhere else it degrades and says so; here the degraded
result is a verdict that looks exactly like a good one and gets cached as
evidence. `--no-update` makes that a choice instead — for working offline, or
for reproducing a verdict against the tree as it was.

**Nothing is pushed.** `patch:promote` stops at the commit; publishing somebody
else's work under your account is a step a human types. It is also worth
running `patch:check` first — a patch that only applies with reduced context is
a weaker guarantee than a merge request implies.

**It assumes you can push to the project.** `issue:publish` pushes to `origin` and
opens the MR on the canonical project, which is the maintainer's flow.
Contributors without push access need a drupal.org issue fork, which
drupal.org's own UI creates.

## When a check cannot find a class it should find

A check that fails on `Class ... not found`, for a class that belongs to a
package the module declares in `require-dev`, is usually not a defect in the
contribution. Look further up the run for this:

```
Could not install the module's own dev dependencies (drupal/paragraphs).
```

upkeep installs the module's own `require-dev` on every check, because a
module's phpcs and phpstan configuration can reference its own packages. When
that install fails the checks still run, deliberately, so a linting dependency
cannot take down phpunit and the install check. phpstan then reports every
symbol it could not resolve.

The usual cause is that a Drupal core security advisory has landed since the
base artifacts for that core were built. Composer will not load a core affected
by an advisory, and every install into a seeded tree is a partial update that
cannot move core, so the resolve fails. Rebuild that core's artifacts and the
environments re-provision themselves:

```bash
upkeep base-artifacts:build --version=11 --force
```

[Base artifacts](../base-artifacts.md) has the mechanism and the other causes.
Composer's own output names whichever one it is, and reaching it needs `-v`.

If Composer says a package "was not loaded, because it is affected by security
advisories" and no release of the thing pinning it allows a fixed version yet, a
rebuild won't help. Let environments proceed past that package's advisories with
[`upkeep advisories:ignore`](cockpit.md#let-environments-install-a-package-with-a-security-advisory).

## When a failing check's output is cut

The console echoes the tail of a failed check's output, and says so when it
left anything out:

```
FAILED: phpstan
(the first 140 line(s) of output are not shown — re-run with -v for all of it)
```

`-v` keeps every line of child output as it arrives, which is the whole thing
rather than an excerpt. Nothing persists the full output, so that is the only
way back to it once a run is over.

The excerpt is cut **on a line boundary**. It used to be a raw byte slice, so
it opened on the back half of whatever line the budget landed in — output
starting `ssertSame() when expecting` or `tion extends to column 143`, which
reads like a broken tool rather than a truncated report. It was also not
UTF-8 safe, and phpstan labels every finding with an emoji identifier.

The console shows more than a merge-request comment quotes, deliberately: a
comment is a pointer for somebody who can open the pipeline, while the console
output is what the person who just ran the check diagnoses from.
