# CLAUDE.md — upkeep

Maintenance orchestrator CLI for contributed Drupal modules. One static Go
binary (Go >= 1.26, cobra). User-facing docs: `README.md` and `docs/`.

**This file is the architecture and the rationale.** The separate design
documents it used to point at — the design document, the dashboard row model,
"any module, not just yours" and the Go-port record — were removed, on the
grounds that `docs/` is for people using the tool and a second copy of the
reasoning loses. What was load-bearing in them is stated here, at the code it
governs; the rest is in git history.

This was a PHP application until it was rewritten in Go; the PHP was the
specification for that port and is now only in git history. Where this file
says why something is the way it is, the reason usually predates the rewrite
and was learned the hard way.

## Layout

- `cmd/upkeep` — the console entry point **and the composition root**: it
  registers every command and is the only file outside `internal/adapter/` allowed
  to name a concrete engine. It builds one `adapter.DdevContribFactory`
  and injects it into the commands that need an environment.
- **The fixture add-on's command names are one constant, checked against the
  add-on itself.** `adapter.FixtureAddOn*::LOAD_COMMAND` is
  `upkeep-fixture-load`, and `MARKER` is derived from it (ddev names a host command after the file it came
  from). They used to be two independent strings and they disagreed: the
  adapter ran `ddev upkeep-fixture-load` while owenbush/ddev-upkeep has always
  published `fixture-load` — its README, bats tests and recorded end-to-end run
  all use the short name, and the `upkeep-` prefix appears there only on
  snapshot names and environment variables. So **`--fixture=NAME` could never
  have worked**, and the installed-probe looked for a file that is never
  written, re-fetching the add-on on every call. The unit suite was green and
  could not have been otherwise — the engine fake records whatever string it is
  handed, and the marker fixture is built from the same constant under test, so
  both halves agreed with each other and with nothing real.
  `internal/adapter/fixtureaddon_test.go` reads the add-on's own
  `install.yaml` and compares. It takes a local checkout via
  `UPKEEP_ADDON_SOURCE` first and an API read otherwise; the read needs no
  credential now the add-on is public, so its CI step is unconditional and a
  skip is a failure. **The release is pinned** (`FixtureAddOn::VERSION`), as
  `EngineAddOn` pins ddev-drupal-contrib: a published add-on with no pin means
  every environment tracks whatever its latest release happens to be, so a
  breaking change over there arrives everywhere at once — the command rename
  below would have been exactly that. The install probe is the command file
  **and** a version stamp (`FixtureAddOn::STAMP`), because a file's presence
  says nothing about which release wrote it; the marker alone would pin every
  existing environment to whatever it installed first. An override
  (`UPKEEP_ADDON_SOURCE`) pins no version — a checkout has no release — and
  stamps its source, so moving between a checkout and the release re-installs. The commands are **namespaced**
  (`upkeep-fixture-*`) because ddev gives every add-on's host commands one flat
  namespace per project, so a name as general as `fixture-load` claims ground
  this add-on has no business claiming. That rename lands in the add-on first:
  the probe looks for the command *file*, so upkeep expecting a name the
  installed add-on does not publish reinstalls it on every call and then fails.
- `internal/adapter/` — the engine adapter: everything ddev / ddev-drupal-contrib
  specific (provisioning, MR checkout, patch application, check execution,
  teardown, the ddev-upkeep fixture add-on). Engine pinned:
  ddev-drupal-contrib 1.1.5 (`internal/adapter/addon.go`). Commands receive
  `adapter.Factory` and never construct an engine themselves.
  Two operations put the working copy on a branch of upkeep's own —
  `applyMr` (`mr-<iid>`) and `applyPatch` (`patch-<nid>`) — and
  `adapter.ProjectRegistration` guards the one collision the layout makes
  structural: engine project names are global to the machine while the projects
  root is configurable, so a moved root collides with whatever the old one
  registered. Checked *before* provisioning does any work (the engine only
  raises it at `ddev config`, after a seeded codebase and a cloned repo), and
  the engine's own refusal is translated for the case `describe` cannot see —
  the record survives, the directory it names is gone. Both messages name the
  recovery command and say that it deregisters rather than deletes.
  `adapter.IsManagedBranch` names both prefixes so base-branch resolution
  rejects either as a base. A managed branch used as a base would silently
  stack one contribution on another. `applyPatch` commits what it applies
  (checks must run against a clean tree) and resets the branch from the base
  every time (a re-roll is tested alone, not stacked on the last one). Applying
  escalates: straight, then `--3way`, then `-C1` (reduced context). The third
  rung is load-bearing — drupal.org generates patches against an export whose
  files may carry a trailing blank line the repository does not, so a hunk
  header promises seven context lines for a six-line file and git refuses the
  whole patch over one of them; without `-C1` essentially every Project Update
  Bot patch reads as stale. A non-exact rung succeeding is logged, because a
  hunk placed on one line of context is a weaker guarantee. Only when all three
  fail is it an `AdapterException`, built from `git apply --stat` and
  `--check -v` so the message names which files are stale and what context git
  could not find.
- **A check that disagrees with CI is worse than no check**, so the three
  reasons it can are closed or stated. (1) **The standards are versioned and
  the requested core picks them**: `--version=12` pulls `core-dev:^12` →
  coder `^9` → PHPCS `^4`, while a branch declaring `^10.3 || ^11` has CI on
  coder 8 / PHPCS 3. Both are right about their own core, so this is reported
  rather than reconciled — `StandardsVersions` reads coder, php_codesniffer
  and phpstan out of the project's `composer.lock` (on disk, no container
  round trip) and names them once per run. Reported from a real mismatch where
  upkeep found four auto-fixable errors that CI's green job did not — **and the
  standards want opposite things**, which is the part that made this urgent:
  `phpcbf` under coder 9 produced a file coder 8 rejected, so upkeep's advice
  broke CI and had to be reverted. A file cannot satisfy both. So
  `StandardsPreview` warns, before the checks run, whenever the checked core is
  not one the code under test declares — read from the working copy's own
  info.yml, because `--working-copy` exists for uncommitted edits no ref
  carries. The checks stay **blocking**: a maintainer wants to know, and a
  verdict that went green on a standard it could not satisfy would be its own
  lie. Silence when the module declares the core or declares nothing readable,
  because a warning that fires when there is no mismatch trains people to
  ignore it.
  **PHPStan analyses for the PHP CI runs on** (#74): gitlab_templates'
  `_TARGET_PHP` defaults to `CORE_PHP_MIN`, and PHPStan's default target is
  the PHP it runs on, so an 8.4 environment missed phpstan-drupal's
  below-8.4-only readonly rule — 22 CI errors, zero locally. `CorePHPMinimum`
  reads the minimum from drupal/core's own `php` requirement in the lock (no
  table of majors), and `PhpstanTarget` pins it through a wrapper config that
  includes a one-line `phpVersion` file *before* the real config, so a module
  setting `phpVersion` itself still wins, as in CI. The environment's own PHP
  is not changed: that would move the base artifact build and its skew check
  with it, and PHPUnit's exposure remains.
  (2) **CI's phpcs and phpstan jobs are `allow_failure: true` by default** —
  `_PHPCS_ALLOW_FAILURE` is blank and the fallback rule inherits the job-level
  default — so "CI is green" and "CI found nothing" differ. upkeep stays
  blocking, deliberately, and the guide says why. (3) **`_PHPCS_EXTRA`,
  `_PHPSTAN_EXTRA` and `_PHPUNIT_EXTRA` are honoured** from the module's
  `.gitlab-ci.yml` (`ReadCiExtras`), because they are the documented way a
  project tunes a check — **but treated as untrusted**: CI runs a project's own
  pipeline, upkeep runs strangers' contributions, and these land in a `bash -c`.
  A value carrying shell metacharacters is **refused and reported**, never
  quoted (multi-token values are the point, so the string cannot be quoted
  whole) and never silently stripped (that would be the same mismatch, quieter).
  Also `ownConfig` now looks where CI's `get-file-via-curl.sh` looks —
  `.gitlab-ci/assets/` then `.gitlab/assets/` — before falling back to the
  fetched default, which a module keeping its ruleset there needed.
  What was *checked and ruled out*: `--standard=<file>` versus CI's
  working-directory discovery makes no difference, tested with real phpcs on a
  ruleset carrying `<arg name="extensions">` — identical findings either way.
- **module_install checks the default config against its schema** (#88),
  `internal/adapter/configschema.go`. Only a Functional test runs core's
  config schema checker, so a module without one has wrong types and
  schemaless keys nobody — CI included — reports; liquid_voting had two. After
  a passing install a PHP script (written to the project root, never the
  module, and removed) runs every `config/install` and `config/optional` file
  of the module **and its submodules** through `SchemaCheckTrait` via
  `drush php:script`. Submodules because liquid_voting's demo field lives in
  `liquid_voting_demo`, which the install never enables, and its schema comes
  from the parent. Skipped and said: a file whose module or theme
  dependencies are not installed, and an uninstalled submodule shipping its
  own schema (loaded only once installed) — both would be problems the site
  can never have. **A warning, never a failure**, so a module passing today
  does not fail tomorrow over what CI does not check either; the findings go
  to the console and into the result's output. The script prints a final
  marker, and a report without it is "did not finish", never "clean".
  Verified on a real Drupal 11 site: both of liquid_voting's problems found,
  and votingapi, node, views and views_data_export report nothing.
- **CI's front-end jobs run too, against a scratch copy** (#74).
  `internal/adapter/frontend.go`. eslint, stylelint and cspell failed CI on
  liquid_voting while upkeep ran none of them (eslint and stylelint existed as
  check types that called ddev-drupal-contrib's own commands, outside the
  default suite — and those commands `cd` to a directory named after the ddev
  site, which upkeep's project names never match). They now run CI's scripts
  from gitlab_templates' main.yml, nearly verbatim, and **reproduced CI exactly
  on the commit CI failed** (liquid_voting `bb2d08b`, pipeline 1061124: eslint
  50 errors, stylelint 142, cspell 261 issues in 66 of 153 files — the same
  numbers). **The copy is the design**: CI's jobs write into the project
  (`*.min.js` appended to `.eslintignore`, core's `.prettierrc.json` linked,
  `.prettierignore` written, `.cspell.json` rewritten by prepare-cspell.php),
  harmless on a disposable checkout and fatal in a working copy upkeep commits
  and pushes from. So each job copies the module to
  `<project>/.upkeep-lint/<module>` — outside the docroot, so Drupal never
  discovers a second copy — and runs there. These scripts **may `cd`**: unlike
  phpcs and phpstan below, the node tools discover their config from the
  working directory and the copy has no `vendor/` to break.
  `$DDEV_COMPOSER_ROOT` joins the container-variable allowlist (verified in a
  real container). The unquoted `./**/*.css` is deliberate: globs expand in the
  inner shell after the `cd`, and without globstar that is CSS one directory
  down — CI's behaviour exactly, quirk included (liquid_voting's
  `components/*/x.css` are not linted, there or here). `_WEB_ROOT=../../web`
  points prepare-cspell.php's core dictionaries back at the site from the copy.
  CI's file rules (`**/*.js`/`**/*.yml` for eslint, `**/*.css` for stylelint)
  give `no-tests`; `SKIP_*` gives unavailable; a failed `yarn install` is a
  **failure** of each job, never unavailable, because CI would have run them.
  Node modules are installed on first use, not by the base artifact build,
  which would put hundreds of megabytes into every environment.
- **The deprecation check runs upgrade_status itself** (#75).
  `internal/adapter/deprecation.go`. ddev-drupal-contrib 1.1.5 ships no
  upgrade-status command, so the check was `unavailable` on every environment.
  It now `composer require --dev drupal/upgrade_status` on first use (skipped
  when the lock has it), enables it and the module, and runs
  `drush upgrade-status:analyze <module>`; the exit code is the verdict (3 for
  next-major messages or a failed analysis, 0 otherwise, "after next major"
  notes do not count). The engine's own command still wins if a future add-on
  ships one. Unconstrained on purpose: composer picks 5.x for core 10.4+, 4.x
  before, and `UpgradeStatusAnalyzeCommand` uses the 4.x name for 4.x.
  An install or enable failure is `unavailable` (upgrade_status's gap, not the
  module's); the module failing to enable is only a warning, because that is
  module_install's to report and the analysis says what it could not check.
  Verified on real ddev, core 11.4.11, upgrade_status 5.0.0, liquid_voting
  `9deaee9`: exit 0 with one "after Drupal 12" note; with the module not
  enabled, exit 3 on the "cannot check deprecated library use" message.
  It is static analysis: the runtime D12 removals reported in #75 come from
  PHPUnit output and this check will not see them.
- **phpstan and phpcs run from inside the module, as CI does.**
  `internal/adapter/ddev_checks.go`. Both discover their configuration from the *current
  working directory*, and upkeep ran them from the project root — where the
  only config is the gitlab_templates default it had just downloaded. A module
  shipping its own `phpstan.neon` or `phpcs.xml.dist` had its level, baseline,
  ignores and ruleset silently ignored. CI does the opposite deliberately:
  `.phpstan-base` opens with `cd $DRUPAL_PROJECT_FOLDER` and fetches the
  template only in the `else`; `.phpcs-base` opens with `cd $CI_PROJECT_DIR`
  and looks for `{.,}phpcs.xml{.dist,}` first. Two consequences worth knowing:
  `--autoload-file` becomes load-bearing once the working directory is not the
  project root (PHPStan resolves Drupal through the site autoloader and cannot
  find it from inside the module — CI passes it for the same reason), and the
  fallback config is written **at the project root, never into the module**.
  CI writes it beside the code because the container is disposable; here the
  module directory is a git checkout whose cleanliness the next `applyPatch`
  or `startWork` refuses on, so two untracked files there would break the tool.
  **No shell variable of upkeep's own, no `cd`, one line.** All three are paid
  for. `ddev exec` re-joins its arguments and hands the result to a shell that
  expands the string *before* the container's shell runs it, so an assignment
  and its use in one command cannot work — `ROOT=$(pwd) && … "$ROOT/x"` dies
  with `ROOT: unbound variable`, as an earlier `MODULE=…` did. Only variables
  already in the container's environment (`$DDEV_DOCROOT`,
  `$DRUPAL_PROJECTS_PATH`) survive, which is why the long-standing scripts
  worked and two rewrites did not. The `cd` went for a different reason: CI
  runs these from inside the module because there the module repo root *is*
  where composer put `vendor/`, while under ddev-drupal-contrib `vendor/` is
  at the project root — so from inside the module every vendor-relative path
  in a ruleset breaks (`Referenced sniff "./vendor/drupal/coder/…" does not
  exist`, on a real module). So the working directory stays at the project
  root and the module's config is *named* rather than discovered. Which one
  applies is decided in PHP from `test -f` probes run in the tool's own
  precedence order, and guarded steps are braced because `&&` and `||` bind
  equally left-to-right. Two tests hold the invariants, because nothing in the
  suite executes what these build: no variable outside the container's
  environment, and no `cd`. **And using a module's configuration means
  installing what it references**: `adapter.ModuleDevRequirements` reads the
  module's own `require-dev` and provisions it alongside the toolchain,
  because those configurations point at the *module's* packages —
  field_visibility_conditions' ruleset references
  `./vendor/phpcompatibility/php-compatibility/…`, which its composer.json
  requires and the site does not. CI has it because `composer install` runs in
  the module repository; here the module is linked in rather than installed,
  so nothing installs its require-dev for it. A failed install warns
  rather than refusing: a version conflict in a linting dependency must not
  take down phpunit, the install check and the smoke test, and phpcs names a
  missing sniff itself. **It runs whether or not the toolchain is already
  there.** The toolchain gate returns early once phpunit/phpstan/phpcs are in
  the module's `vendor/bin`, and putting this inside that block made it do
  nothing on every
  *existing* environment — which is every environment after the first. The
  packages are gated on their own absence from `vendor/` instead, so a reused
  environment costs a directory test rather than a composer round trip.
- **`issue:publish` locates the environment holding the branch; it never defaults
  the core.** Every other subject command defaults to `core_versions[0]`, and
  for publish that default is a guess about *where the work is* — wrong in the
  case the tool most encourages, since `module:cores` appends so a module that
  gained core 12 still defaults to 11. Benign when it misses (`PushWork`
  refuses a branch the working copy is not on) and not benign when it hits: the
  same branch checked out in two environments at different commits means the
  wrong commits go to an already-open merge request. No `--force` bounds that
  to a fast-forward, so remote history survives; the wrong work still lands.
  `publishCore` asks each of the module's cores what its working copy is on —
  local git calls, no round trip — and takes the one match, refusing on none
  (listing what each is on) or on several (naming `--version`). An absent
  environment is skipped rather than reported as detached, which a surviving
  mutant caught: both carry no branch name. An explicit `--version` still wins
  outright, having already been validated against the tracked cores.
- **`mr:checkout` is the way in to *changing* a merge request**, as against
  reading one. `check` and `mr:review` fetch the merge ref onto the managed
  `mr-<iid>` branch — force-updated on every apply, refused by `issue:publish` — so a
  commit there is a commit waiting to be destroyed, and the merge tree is a
  tree that exists on neither side and can be pushed nowhere. This fetches the
  merge request's **own source branch** from the fork it lives on, adds the
  SSH remote `issue:publish` already uses, and prints the `issue:publish` line with the
  issue nid and branch filled in. Resolution is `SourceProjectID` →
  `IssueForkNids` → `IssueFork`, all existing API: the source project id alone
  does not say which issue it belongs to, and the issue is what names the
  remote. **It deliberately does not check the declared core** — the reason to
  take over a merge request is often that it does not support the core yet, and
  refusing the checkout because the branch lacks what you are about to add
  would be the tool declining its own purpose; `check` asks that, where a
  verdict is produced. Fetch is anonymous HTTPS and push is SSH, the same split
  as everywhere else, so taking over somebody's work needs no credential until
  it goes back. **Both shapes of source are handled**: an issue fork, which is
  what drupal.org's queue produces, and the canonical project itself, which is
  what a GitLab-issues project produces — on `helper` four of five open merge
  requests are same-project, because the maintainer has write access and needs
  no fork. This refused that outright on the pathauto measurement (100 of 100
  from a fork), which made it useless on exactly those projects; generalising
  from one project was the mistake. `adapter.CanonicalRemote` is the push
  target there, named once rather than per project because a working copy
  belongs to one canonical project, and the report says to push rather than
  naming `issue:publish`, which has no issue to publish against. An existing local branch is **resumed, never reset**. Two
  refusals, two messages, because one in the other's words would be a lie: a
  zero `SourceProjectID` means GitLab did not say where the branch is, which is
  not "it is on the project itself" — a distinction a surviving mutant found.
  **Named `mr:checkout`, again.** It was `mr:checkout`, then `checkout`,
  because it was then the only namespaced command in an unnamespaced
  merge-request family and a namespace of one says nothing. #97 moved that
  family under `mr:`, which removed the reason; see the command-naming bullet.
  `docs/guide/taking-over-an-mr.md` is the worked example.
- **The module is linked in, never installed as a package.** It used to be a
  Composer path repository plus `composer require drupal/<module>:<branch>-dev`,
  and that cost two things. It **enforced the module's declared `drupal/core`
  against the seeded core**, so an environment for the core whose support you
  are adding could not be built — `drupal/jumplinks 1.0.x-dev requires
  drupal/core ^10.3 || ^11 -> ... fixed to 12.0.0-beta1`, on the exact work
  upkeep exists for. And it **put a composer resolve on every branch switch**,
  because the pin named `<branch>-dev` and `applyMr`, `applyPatch`,
  `startWork` and plain checkout each had to re-sync it. Now
  `linkWorkingCopy` makes the symlink itself (relative, so the tree stays
  relocatable under a moved `--projects-root`) and `syncModuleDependencies`
  installs only what the module's own `require` names — `ModuleRequirements`,
  the sibling of `ModuleDevRequirements`, **with `drupal/core` dropped**. Which
  is the point: a module declares the cores it *supports*, and whether this
  core should be tested is one decision made once at the orchestrator, in
  `assertBranchDeclares`, where it can be reasoned about and overridden rather
  than enforced a second time inside composer with no diagnosis. The
  dependency sync is the half of the pin worth keeping — an MR can add a
  dependency, and without it the checks fail on a missing class rather than on
  the contribution. **Each dependency is required with the module's own
  constraint** (`drupal/votingapi:^3`, not a bare name), because CI installs
  it that way and a bare name gets composer's newest *stable* choice — nothing
  at all for a project that has never had a stable release, or a major the
  module never asked for. **And the environment accepts pre-release
  dependencies** — `minimum-stability: dev` with `prefer-stable: true`, written
  by `acceptPreReleaseDependencies` into the *environment's* composer.json
  before the first require, never into the base artifact set. Composer honours
  stability flags only in the root, so no module can ask for a beta itself;
  without this, liquid_voting (drupal/votingapi has only ever published betas
  and alphas) could not be provisioned at all, and every command needing an
  environment was blocked for it. prefer-stable is what keeps it safe — a
  stable release still wins wherever one satisfies the constraint — and the
  module's dev dependencies get the same before theirs. **The ownership check
  runs whether or not anything was installed**: composer puts those dependencies into the same
  `modules/contrib`, and `composer/installers` will write over a path it thinks
  it owns — a real directory there is a copy git does not own, so an apply
  would mutate one tree while the checks read the other. `internal/adapter/wiring.go`
  keeps the removed path-repository code's rationale as a note, because "wire
  it through a path repository" is the obvious design and will be proposed
  again.
- **An MR is checked as CI checks it: the merge, not the branch.** GitLab
  publishes two refs per merge request — `/head` is the contributor's branch,
  `/merge` is that branch merged into the **current** tip of the target — and
  CI analyses `/merge`. `applyMr` fetched `/head`, so upkeep and CI were
  reading different trees on any merge request whose branch had fallen behind.
  Measured on pathauto: **23 of 25 open merge requests have a merge tree that
  differs from their head tree**, with branches 7 to 41 commits behind the
  target. This is not staleness a fetch can fix — an MR branch is one commit
  of work on top of the target *as it was months ago*, and the tree CI runs
  exists on neither side until GitLab computes it. Same failure as a patch on
  a stale base, through the other door. `MrCheckout::preferredRef()` picks the
  merge ref from what `ls-remote` actually advertises (one lightweight round
  trip, against a command that is about to provision an environment), and
  falls back to `/head` **loudly**: GitLab computes no merge ref for a merge
  request that conflicts with its target, so the fallback is a diagnosis, not
  a detail. **Evidence is keyed on the merge ref's SHA**
  (`gitlab.MergeRevision`, `ModuleSnapshot::$mergeRefShas`, one
  `/merge_ref` call per open MR at refresh), because the merge tree moves when
  *either* side does: keyed on the head SHA a result would still read as
  current after the **target** gained a commit, which is the same
  evidence-about-another-tree problem one level down. No merge ref means the
  head SHA is the revision — the adapter checks the branch there too, so both
  halves fall back together. `mr:merge --fast-lane` re-reads the merge ref at
  prompt time for the same reason it re-reads the MR. Neither ref at all is a refusal — that is a wrong iid, not a state
  to guess about. The "head moved since it was fetched" note is now conditional
  on having used the head ref: a merge commit is never the MR's head SHA, so
  comparing them would warn on every healthy run. **Cached MR results written
  before this describe the branch, not the merge** — clear
  `<cockpit>/results/` once after upgrading.
- **The base branch is fetched before anything is cut from it.**
  `adapter.BaseRefresh` (Update by default, Skip only via `--no-update`) and
  `adapter.DescribeBaseUpdate`. A module working copy is cloned once and was
  then never fetched again on any path that cuts a branch, so its `2.0.x`
  stayed frozen at the day of the clone. That alone would only make a verdict
  old; what makes it *wrong* is that drupal.org's CI does not check your
  branch — it checks `refs/merge-requests/<iid>/merge`, your work merged into
  the **current** tip of the target. Live proof of the cost: a base sixteen
  months stale, a target since rewritten for Drupal 12 (module file moved to
  OOP hooks, a `use` import removed), and a patch that only added a function.
  Git merged it without a conflict; in the merged file the new block was the
  only remaining reference to the imported class, with no import, so it
  resolved to the global namespace. Local green, CI red, one line, no
  explanation, hours lost. So `applyPatch`, `startWork` and `promotePatch` now
  `git fetch origin <base>` and cut from `FETCH_HEAD` (never `origin/<base>` —
  a remote-tracking ref is a property of how the clone was configured;
  FETCH_HEAD is always written). The local base is fast-forwarded when it can
  be and **never reset**: one carrying local commits is left alone and said
  so, since discarding somebody's unpushed work to tidy a check is not a trade
  upkeep makes. A failed fetch is the one place here that **refuses instead of
  degrading** — every other degraded path produces a visibly reduced answer,
  while this one produces a verdict indistinguishable from a good one that
  then gets cached as evidence the fast-lane gate reads. Resuming an existing
  work branch fetches nothing; the refresh belongs to cutting a new branch.
- **Publishing goes to an issue fork, never to origin.** On drupal.org a merge
  request always comes from `issue/<machine-name>-<nid>` and is opened *across*
  projects into the canonical one — measured on pathauto, 100 of 100 open MRs
  come from a fork and none from the project. So `GitlabClient::issueFork()`
  resolves it (**null when absent, not a failure** — an unstarted issue is a
  state, not an error), `pushWork()` takes an `adapter.GitRemote` naming where
  to push, and `createMergeRequest(..., into: $project)` sets
  `target_project_id`. The remote is `issue-<nid>`, named per issue because one
  environment serves every issue for a (module x core) and a generic `fork`
  remote would be silently re-pointed. `mergeRequestForBranch(..., from: $fork)`
  narrows by source project: branch names are `<nid>-<slug>` and so collide
  across every fork of an issue. **`issue:publish` does not create the fork** —
  drupal.org mints it *and* links it to the issue, so publish refuses before
  pushing anything and names the browser handoff. Asking for one is a separate,
  deliberate act: `upkeep issue:fork` posts drupalorg-cli's `/do:fork` under
  your name, behind the write gate. Origin is never pushed to or altered, so fetch stays anonymous and
  read-only work needs no key.
- **Publishing follows the fork where there is one, and the project where
  there cannot be.** `publishRouteFor` resolves the destination: the issue fork
  wins wherever it exists, so every drupal.org project and every *migrated*
  issue behaves exactly as before — helper has 85 issue forks, all for issues
  predating its migration. The canonical project is the fall back, and **only**
  for a project whose issues are on GitLab, because there the old refusal could
  never be satisfied: a GitLab-native issue has no drupal.org issue page, so
  nothing can mint a fork for it. Worse, the refusal sent people to
  `drupal.org/node/<nid>` to click a button that is not there, and the iid
  sequence continues from the migrated node ids — so that URL resolves to an
  unrelated node. Measured on the issue that prompted this: helper issue
  3619173 is "Add timestamp date-only field widget" while drupal.org node
  3619173 is a *different project's issue* — title "Mercury Editor", type
  `project_issue`, status Closed (fixed), in the German translation project.
  That is the sharp version of the hazard: api-d7 does not 404, it returns a
  well-formed issue of the right node type with a real status, so nothing at
  the call site distinguishes it from a correct answer. Observed in the wild,
  as `start helper 3619173` printing `Issue #3619173 "Mercury Editor"
  (closed)`. Confidently wrong is worse than not answering. A project that has not moved keeps the handoff,
  because there the fork is genuinely missing and the click genuinely fixes it.
  The canonical description is **`Closes #N`, not the issue URL**, for two
  reasons that both bite: it is GitLab's closing vocabulary, so GitLab links
  and closes the issue on merge; and it is what `ExtractOwningIssue` reads — a
  work-items URL matches neither of the URL patterns, so a merge request
  described by its URL would have paired with nothing on the very dashboard
  that opened it. `assertPushable` is one guard for both destinations (push
  access, then an SSH URL that is never assembled), asked before the push
  because discovering either afterwards leaves a branch on a remote the
  operator never chose.
- **`publish --json` reports the pushed commit as the merge request's head.**
  `publishPayload` takes `head_sha` from what `PushWork` returned, never from
  the API: GitLab moves a merge request onto a push asynchronously, so the
  listing read a moment later still carries the previous head, and the
  document said `sha` X beside `head_sha` Y while `git ls-remote` showed X
  (#76). The push is the authority — unforced and successful, so the branch
  is at that commit. Polling the API until it agreed was rejected: a wait and
  a timeout to report a value already in hand.
- **The merge request description is a reference line upkeep owns and a body
  you own.** `publishDescription` composes `<reference>\n\n<body>`, which is
  the shape drupal.org's own merge requests take — measured on pathauto, three
  of six open ones are the bare reference and nothing else, the form
  drupal.org auto-populates, and the rest are that line followed by the
  author's prose under their own headings. The reference stays upkeep's because
  a description without it is a merge request that pairs with nothing on the
  dashboard that opened it; the body comes from `--description`,
  `--description-file`, or the footer, and **supplying one replaces the footer
  rather than appending to it** — somebody who wrote a description did not ask
  for upkeep's signature under it, and a second flag to say so would be a poor
  trade. `--no-footer` is for wanting neither. Two sources is a refusal rather
  than a precedence rule nobody would remember, and an unreadable or empty
  `--description-file` is a refusal rather than a silent fall back, which would
  publish a description that is not the one somebody wrote.
  **The fork route's reference moved from `Fixes <issue.URL>` to
  `Closes #<nid>`, and the old form was only reliable by accident.** The
  pairing matches a `/node/` or `/project/x/issues/` URL, which is the shape
  api-d7 happens to produce — while `drupal.org/i/<nid>` is an equally real
  drupal.org link (302 to the full URL, and what the issue page offers you)
  that matched *neither*. So a description built from a URL arriving in that
  form paired with nothing. Found by a test written for the new flags, not by
  reading. The number cannot have that problem, and it is drupal.org's own
  convention besides. `shortURL` now recognises the short link too, because
  upkeep reads *other people's* descriptions to pair their merge requests —
  and all three URL patterns gained the `\b` they never had: without it
  `notdrupal.org/node/123` paired as an issue reference, since that host
  contains "drupal.org".
- **The outward-facing commands need somebody present.** `mr:merge` has refused
  without a terminal since it was written, which is what makes the DA
  one-approval stance structural rather than advisory. `issue:publish` and
  `mr:needs-work` had no such property and are the other two commands whose
  effects land on somebody else's project — a merge request under your name, a
  comment a contributor will read and act on — so a script, a pipe or an agent
  could reach either, and the mistake is not a broken build but a wrong thing
  said in public. Both now refuse without a terminal **unless `--yes`**, and so
  do the eight drupalorg-cli commands that post (`issue:fork`, `get-access`,
  the assign and label families), through the same `assertDeliberateWrite` —
  `--yes` is already this tool's word for "I meant this" (`prune`). A flag rather than
  `mr:merge`'s hard refusal, and the difference is the stance: a merge consumes an
  approval only a human can give, while a publish is an action a human can
  authorise in advance. `mr:merge` keeps its own refusal and gains no `--yes`.
  `mr:needs-work --dry-run` is exempt because it posts nothing, and gating a
  preview would have made the safe path as awkward as the unsafe one. The gate
  is asked **before the credential**, same reasoning as the node id: a caller
  told the wrong refusal configures a token they did not need.
  **It also fixed a hole the terminal test had from the start.**
  `isTerminalReader` asked whether stdin's mode carried `os.ModeCharDevice`,
  and `/dev/null` is `crw-rw-rw-` — so a process whose stdin was /dev/null, what
  CI steps and many agent runners hand a child, was read as somebody typing.
  `mr:merge` survived that by accident: it went on to read EOF and fall to the
  default, which is always the answer that does nothing. A gate has no such
  second line, so it would simply not have existed in the case it was built
  for. Found by running the real binary with `< /dev/null`, not by reading.
  `golang.org/x/term` now does the ioctl — the fourth direct dependency, taken
  deliberately, because this is the one job that cannot be done from the
  standard library without per-platform build tags.
  **The test harness pins stdin** (`invokeWith` sets it to a buffer): left
  unset it is `os.Stdin`, which made the gate open when the suite ran from a
  shell and closed under CI — an answer that depends on where it ran, which is
  the one thing a gate's tests must not be. 51 call sites gained `--yes`, as a
  caller would.
- **Two refusals, opposite answers.** `adapter.PushAuthorizationHelp` tells
  *authentication* (GitLab does not know you — SSH key) from *authorization*
  (it knows you and says no). On drupal.org the second is the ordinary state of
  a fresh issue fork: creating one does not grant push access, which is a
  separate button on the issue. Authorization is matched first because its
  output can carry "denied" too, and it is the more specific diagnosis. An
  unrecognised refusal gets no guessed diagnosis, and git's own output is
  always kept above whatever is added. `Project::canPush()` asks the same
  question *before* pushing — **null is unknown, never "no"**, since an
  unauthenticated read omits `permissions` entirely and refusing on that would
  block pushes that would work.
- `internal/adapter/remote.go` holds the clone URL and the SSH host. Push URLs
  are **never assembled** — they are GitLab's own `ssh_url_to_repo`, because
  git.drupalcode.org serves the web and the API while the SSH remote it
  advertises is git.drupal.org; a URL built by swapping the scheme points at a
  host that does not answer. SSH rather than the PAT because **upkeep never
  hands git a credential**: every way of doing that writes the token to
  `.git/config`, to a credential store, or to argv `ps` can read. The one
  sanctioned hand-over (`proc.Exec`'s explicit credentials map, used only for
  drupalorg-cli — see `internal/drupalorgcli/`) does not cover git, and
  extending it to git would mean one of those three places. A refused push
  names the SSH-key recovery, against the host actually in the remote, because
  git's own message suggests a password and GitLab will never accept one.
- **A truncated check report says it was truncated, and is cut on a line
  boundary.** `check.Result.OutputTail` replaces a raw byte slice off the tail,
  which opened the excerpt on the back half of whatever line the budget landed
  in — reported from the wild as phpstan output beginning `ssertSame() when
  expecting` and phpcs output beginning `tion extends to column 143`. A reader
  cannot tell that from a check whose output is genuinely strange, so the first
  thing they doubt is the tool. Byte slicing was also not UTF-8 safe and these
  checks emit multi-byte characters (phpstan labels every finding with an emoji
  identifier), so a cut inside one put a replacement character at the front of
  the report; a newline is never part of a multi-byte rune, so cutting after
  one lands on a boundary by construction, and a `utf8.RuneStart` loop covers
  the single line too long to hold a newline at all. **The two budgets are now
  separate**: `ExcerptBytes` (2000) is what a merge-request comment quotes,
  `ConsoleExcerptBytes` (12000) what the console echoes. One number served
  both and was far too small for a linter — phpstan's boxed layout for 32
  findings, or phpcs's full report plus two summary tables, runs to several
  times it — so the cut landed mid-findings and **said nothing about having
  done so**, which is the part that cost an afternoon. The dropped-line count
  is returned rather than rendered, so each surface words it for its own reader
  and none can print a number it did not measure, and the note names `-v`
  because nothing persists the full output: an excerpt is all there is once the
  run is over. The results cache has the same rule applied to its *head*
  (`headExcerpt`) — head rather than tail because what reads it is the
  dashboard asking what happened, where the first lines are where a check says
  what it was doing.
- **`--json` is a published contract, and the internal models are not.**
  `internal/report` declares the payloads; the ten commands a program reads
  (`dashboard`, `issues`, `issue`, `patches`, `check`, `patch:check`,
  `status`, `mr:review`, `issue:publish`, `patch:promote`) emit them. **Not `json.Marshal` of the
  internal structs**: `dashboard.Row` holds pointers into gitlab, gate, results
  and patches, so marshalling it would publish the whole internal object graph
  and freeze it — every field rename in those packages would become a breaking
  change for somebody's script. It is also **not the table serialised**: the
  tables truncate titles to a column width and print an en dash for an empty
  cell, both right for reading and useless to a program. Where a *judgement* is
  what the command exists to give — a row's status phrase and its next command
  — the payload carries it from the same `dashboard.GuidanceFor` the table
  uses, so the two surfaces cannot disagree about what to do with a row.
  **One document on stdout and nothing else**, which is cheap to hold because
  the split already existed (progress to stderr, payload to stdout) and is
  guarded by a test that unmarshals the whole of stdout for every command
  declaring the trait — a stray `cli.Println` on a stdout path is the one way
  this breaks. The JSON branch sits **before every early return**, so a run
  that found nothing emits an empty array rather than silence: an agent cannot
  otherwise tell "no open issues" from "it stopped earlier". **Exit codes are
  unchanged** — a failed check emits its payload *and* exits 1, which is what
  lets a consumer act without parsing — and `emitJSON` returns only an error
  for that reason, because a helper returning OK would have turned every red
  check green. The three-line `if err := emit(); err != nil` form was collapsed
  to `return code, emit(...)`: `cli.Run` ignores the code when the error is
  non-nil, so the branch was unreachable, and removing it *raised* coverage.
  `warnings` is in the document, not only on stderr: these readers degrade by
  returning less data, so a consumer needs to know the lists are lower bounds.
  `schema` is an integer bumped only when a field changes meaning or goes away.
  The shape is pinned by committed golden payloads
  (`internal/report/testdata/`, `-update` to regenerate), so a renamed field is
  a diff in review rather than a silently different answer. Declared as a trait
  as well as a flag, cross-checked both ways, so the generated reference cannot
  claim structured output a command lacks.
- **Child-process output is progress, not payload.** ddev, composer and git
  print through `cli.LiveStatus`: on a terminal, the latest line sits on
  one line that overwrites itself and is erased when the child exits; under
  `-v` every line is kept; anywhere that is not a terminal nothing extra is
  written, because overwriting a line in a CI log produces escape codes, not
  progress. It used to be all or nothing, and both ends were wrong for the
  same reason. All of it buried the few lines a command exists to print — a
  fresh provision is hundreds of lines and `env:dev`'s four-line answer scrolled
  off the top. None of it, the fix for that, made a wedged `ddev start`
  indistinguishable from a slow one: after a reboot it stalled on "Starting
  Mutagen sync process..." and upkeep said "starting it" and then nothing.
  The line is cleared from `ProcessRunner`'s `onIdle` hook, which fires in a
  `finally` as each child exits, however it exits — the one moment nothing
  can be mid-print, so a stage line or a results table never lands glued onto
  the end of it. The indicator advances only when output arrives; frozen is
  the point, since that is what waiting looks like, and a spinner on a timer
  would keep turning while nothing happened. **`env:path` and `env:exec` stay
  silent on purpose**: the first prints a path meant to be captured
  (`cd $(upkeep env:path …)`) and the second passes through your own command's
  output, so a status line in either would end up inside what you asked for.
  **A child's escape codes never reach the terminal.** `cli.plainText` strips
  ANSI sequences and control characters from every relayed line, and the
  truncation counts runes. The status line is one line upkeep erases and
  rewrites, so a child's colours and cursor moves are instructions about a line
  it does not own — and one of them was actively breaking: a coloured composer
  line longer than `statusWidth` lost its `\x1b[0m` to a *byte* truncation,
  `\x1b[2K` erases characters rather than attributes, so nothing reset and every
  line after it came out red. Including the results table, which goes to stdout
  and never came through here — a run that passed every check said "All checks
  green" in the colour of failure. Stripping rather than balancing the
  sequences also makes `statusWidth` mean a hundred visible columns rather than
  a hundred bytes of which forty were escape codes.
- `internal/cli/command/` — one class per CLI command; thin, delegating to the
  namespaces below. All extend `internal/cli`, which owns the shared
  option surface, the resolution seam, and the exit-code mapping.
- `internal/cockpit/` — cockpit directory + `registry.yml` module registry.
  **The registry is a watchlist, not a gate.** It was
  doing two jobs — how to find a module and which cores to test it on, *and*
  which modules the surveys cover — and the first is now derivable:
  `project/<name>` is drupal.org's convention (`PruneExecutor` already assumed
  it) and the usable cores are the ones `ArtifactLayout::versionsOnDisk()`
  finds. So `cockpit.ResolveModule` gives **subject** commands (`check`,
  `mr:review`, `env:dev`, `env:exec`, `env:path`, `issue`, `issues`, `mr:needs-work`,
  `release:notes`, `patch:*`, `issue:start`, `issue:publish`, `api:probe`) any module, registered
  or not, while **survey** commands (`dashboard`, `patches`, `modules`,
  `status`, `prune`) keep iterating the watchlist and `requireModule()` stays
  strict for narrowing into it. `release:notes` and `api:probe` read as survey
  commands in older prose and are neither: nothing iterates, and
  `NotesCommand::resolveProjectPath()` falls back to treating the argument as
  a project path — the one place a missing registry is deliberately not an
  error. A registry entry always wins where there is
  one: a maintainer's `core_versions` is a deliberate statement and outranks
  anything inferred. `Module::$watched` carries that provenance, because it
  changes what a refusal can honestly say, and now *which command it names* —
  an unavailable core is `upkeep module:cores <module> <core>` for a watched
  module and `upkeep base-artifacts:build --version=N` for a derived one, and
  sending somebody to a command that would refuse them (there is no entry to
  edit) is worse than not answering. A derived module's cores are **newest first**, because
  `selectCoreVersion()` documents `core_versions[0]` as the default and
  `versionsOnDisk()` sorts ascending — passed through unchanged, asking about
  an unregistered module answered for the *oldest* core built on the machine. What is **not** dropped is the refusal — a name that
  cannot be a Drupal machine name is refused outright, and a derived name that
  404s is offered the watched name it nearly matched
  (`ModuleResolution::projectFailure()`, shared by the two places that report
  it). That hint lives at the *failure*, not at resolution: until drupal.org
  says there is nothing there, an unheard-of name is an ordinary request.
- **A legacy contrib branch is a base branch.** `8.x-1.x` and `7.x-2.x` are
  the pre-semver convention a great many modules are still on, pathauto and
  token among them, and `WorkingCopyStatus.IsOnCustomBranch` did not recognise
  them — so `HasLocalWork` was permanently true there and every guard keyed on
  it refused: stale teardown, prune, and the dirty-copy check before an apply.
  The tool declined to work on the modules it is most often pointed at. The
  port knew: the test *recorded* the behaviour as faithful to the PHP and "a
  decision to take deliberately", because recognising the shape loosens a
  guard on destructive operations. The PHP then took that decision, on the
  reasoning that the other three local-work signals still catch anything
  genuinely unsaved — so this adopts it, at the moment the PHP is removed and
  the two can no longer disagree.
- **`module:cores` is how core_versions changes.** The one registry field
  that moves in the ordinary course of maintenance — a core major reaches
  alpha, an old one goes end of life — and the refusal that sends people to it
  used to end "Add it to core_versions in registry.yml", which is a tool
  describing a file edit rather than offering to make it; it now names
  `upkeep module:cores <module> <core>`, with the module and core filled in
  so the line can be pasted. **The suggestion is tested by being run**, not by
  being compared — `TestTheCommandAnUntrackedCoreNamesIsOneThatWorks` scrapes
  the command out of the refusal, executes it, and asserts the original
  command then fails for some other reason. A renamed command or an argument
  in the wrong order fails there, where a string comparison would still pass. Cores named as
  arguments are **appended, never sorted or inserted**, because
  `core_versions[0]` is what `SelectCoreVersion` targets when `--version` is
  omitted: sorting the list would silently retarget every bare `upkeep check`
  of that module, so moving the default is `--set`'s job and nothing else's.
  Deliberately **not** folded into `module:add --core-versions`: that command
  skips a name already registered on the stance that an existing definition is
  a maintainer's deliberate statement, and it reads GitLab for your
  memberships — needing a credential to change a local YAML list would be
  absurd. `cockpit.Editor` grew `SetCoreVersions` beside `Add`, both through
  one `issue:publish` (render, temp file, re-validate *from that file*, rename), and
  an unregistered name is a refusal rather than an insert — inventing an entry
  would hand every survey command a project path nobody chose. A newly tracked
  core with no base artifacts **warns and names the build** rather than
  refusing: tracking a core before building for it is an ordinary order to do
  these in, and the check that needs the artifacts is the next command anyway.
  Its stdout is empty on every path; `upkeep modules` is the reader.
- **`module:remove` is the last hand-edit on this surface**, and with it no
  message in the tool sends anybody to `registry.yml` with an editor.
  `module:cores`'s refusal for emptying a core list now names it, and
  `upkeep modules` on an empty registry names `module:add` rather than a
  path — the command is what knows how to find what you maintain, and it
  reports a missing credential properly, which is the reason somebody would
  have been editing the file. Untracking **writes without asking**: nothing on
  disk is touched, because the registry is a watchlist and not a gate, so the
  module drops out of the surveys and every subject command still takes it by
  name. The environments and cached results are `prune`'s business and that
  one does ask. What the report carries is the **core list**, in the shape of
  the `module:add` that restores it: that list is a judgement somebody made
  and this file was the only place it lived, while the project path comes back
  from GitLab, which is its authority. Emptying the registry is allowed —
  `modules: {}` is what `init` scaffolds, so unwatching the last module leaves
  a first-run cockpit rather than a broken one. Completion is narrower than
  every subject command's (`AddWatchedModuleCompletion`): those also offer a
  module an environment exists for, which is right for them and wrong here,
  since a module with no entry has nothing to edit.
- **Reading needs no credential.** git.drupalcode.org serves a public
  project's merge requests, refs, forks and raw files anonymously — measured
  across upkeep's whole read surface — so requiring a token to *look* was a
  restriction upkeep imposed rather than one GitLab does. `GitlabClient`'s
  token is nullable and the header is **omitted** when absent, never sent
  empty: GitLab reads a present-but-empty PRIVATE-TOKEN as a bad credential
  and answers 401. `GitlabClientFactory::readOnly()` always returns a client
  and notes the degraded mode once, naming what it costs — a private project
  answers an anonymous read with **404, not 401**, because GitLab hides
  existence, so a module you can see while signed in reads as missing. Writes
  (`mr:merge`, `postNote`, `createMergeRequest`) refuse **in the client**, before
  any request, so no command can reach one down this path by forgetting to
  check. Which commands may take it is declared, not inferred:
  `AbstractMrCommand::readsOnly()` defaults to false and `check`/`mr:review`
  override it, pinned by `CommandSurfaceTest` — a future write command that
  forgets gets the strict path.
- `internal/gitlab/` — git.drupalcode.org API client, token resolution
  (`UPKEEP_GITLAB_TOKEN` env, else `~/.config/upkeep/drupal-pat`), MR/pipeline
  models, and the sealed `gitlab.Failure` taxonomy (`Unauthorized` 401,
  `EndpointClosed` 403, `NotFound` 404, `RateLimited` 429, `RequestRejected`
  other 4xx/5xx, `MalformedResponse`, `TransportError`, `ResourceMissing`).
  Client methods return an `ApiFailure` rather than throwing, so callers
  `match` on the condition. Never log or print a token.
  **`mr:logs` is native and reads the pipeline where it ran.**
  `PipelineJobs` and `JobTrace` address the project in `Pipeline.ProjectID`
  (GitLab's `project_id` on the head pipeline), not the merge request's
  target: an issue-fork MR's pipeline runs in the fork, and the target
  project answers 404 for the same pipeline id. That is exactly drupalorg-cli
  0.10.3's `mr:logs` bug (content_sync !22: pipeline 1013844 is in project
  250962, the CLI asks 55211), and since nearly every drupal.org MR comes from
  a fork it fails on the ordinary case — so this one capability was written
  natively rather than wrapped. `mrlogs.go`'s `pipelineLocation` falls back to
  `SourceProjectID`, then the project, when GitLab omits it. Jobs allowed to
  fail are printed and labelled, because drupal.org's phpcs and phpstan jobs
  are, and "passed with warnings" is a pipeline with failed jobs somebody wants
  to read. Anonymous, like every read.
- `internal/drupal/` — drupal.org API client and issue models (status, priority,
  file attachments, MR ↔ issue references). Two api-d7 shapes are load-bearing
  and both cost an extra request: `field_project_machine_name` exists on
  *project* nodes only, so an issue listing is filtered by the project's node
  id (resolved once per project per run) and never by machine name — filtering
  a listing by machine name matches nothing and reads exactly like "no issues";
  and an attachment is always returned as a bare reference
  (`{"file":{"uri":…,"id":…}}`) with no name, so `DrupalOrgClient` dereferences
  each one against `/file/<fid>.json` (once per distinct file per run) before
  building the `Issue`. Without that, every issue has zero attachments. Those
  lookups run `DrupalOrgClient::MAX_CONCURRENT` (8) at a time — measured ~50ms
  per request against ~530ms serialised on a cold cache. Concurrency is by
  *creating* requests before consuming any, never `stream()`: that yields HTTP
  errors by throwing out of the generator, where a per-response catch cannot
  reach them, so one 404 attachment would take the whole batch down.
  **The client never fails loudly and never fails silently either**: every
  request that does not answer is recorded in `warnings()`, because returning
  less data is indistinguishable at the call site from there *being* less data
  — the exact under-reporting the patch surface exists to prevent. Commands
  surface it through `UpkeepCommand::reportScanWarnings()`. Both clients set
  a whole-request deadline as well as an idle one: an idle timeout bounds
  nothing on its own.
- `internal/drupalorgcli/` — the single way upkeep runs
  [drupalorg-cli](https://github.com/mglaman/drupalorg-cli) (a PHP phar).
  The user-facing account of the split, with the evidence, is
  `docs/reference/drupalorg-cli.md`; keep the two in step.
  **The CLI is used only where upkeep has no native path**, and today that
  means ten workflow actions and nothing else. The binary is
  `UPKEEP_DRUPALORG_BIN`, else `drupalorg` on PATH; **0.10.3 or newer is
  required, checked once per process** (`versionGate`), and a missing binary,
  missing PHP or old release is one `TransportError` naming the install route
  and the override. Commands run **exactly as the caller built them** — no
  injected `--format`, no reordering — with concurrency bounded at 8, the same
  as the native clients. The exit/output → `gitlab.Failure` mapping table is
  the package comment in `drupalorgcli.go`; the CLI has no structured error
  channel, so the rules read Guzzle's `` `404 Not Found` `` text first and the
  CLI's own prose after, first match wins, and `Status` is set only when the
  output actually named one.
  **The token is handed over, and this is the one place that happens.** The
  resolved `gitlab.TokenResolver` token reaches the child only as
  `DRUPALORG_GITLAB_TOKEN`, through `proc.Exec`/`ExecIn`'s explicit
  credentials map — never in argv, never `UPKEEP_GITLAB_TOKEN` (which is still
  scrubbed), only when one resolved, and redacted from both streams before
  this package reads them, so no failure message can quote it. With none, the
  CLI falls back to `glab`'s configured token, which is its business.
  **Nothing moved to the CLI, and that is a measured result, not a pending
  one.** Plan 1 ran a live parity harness over the four MR reads
  (`OpenMergeRequests`, `MergedMergeRequests`, `MergeRequest`,
  `HeadPipeline`) on content_sync, pathauto, token and jumplinks, and all four
  failed: `mr:list`/`mr:status` cannot supply AuthorID, Description,
  SourceProjectID, MergedAt, HeadSHA, DetailedMergeStatus, diff refs or the
  pipeline's ProjectID — which bot recognition, MR↔issue pairing, "already
  landed", evidence keying, the gate's no-changes reason and `mr:logs` read;
  `mr:list` emits invalid JSON (`\<`) for any title containing `<`, so one
  title took down every read of pathauto; `mr:status` collapses statuses
  (`skipped` → `canceled`); and the CLI ran 2.6–9× slower (two PHP processes
  per single-MR read). The CLI-backed reader, its fixtures and the harness
  were then deleted by decision, so **upkeep parses no CLI JSON** — it relays
  the CLI's text to the person who asked. `drupal.Issue` and
  `ProjectIssues` were never candidates (no attachments, a title-only search,
  nothing for GitLab-native issues). A capability moves to the CLI only after
  a live diff of what its callers read comes back clean; the upstream gaps
  are drafted in the plan directory, unfiled.
  **The wrapped commands are one table**, `drupalorgActions` in
  `internal/cli/command/drupalorgcommands.go`, which builds both the cobra
  commands and the signatures `go run ./cmd/livecheck --cli-contract` checks
  against `drupalorg help <cmd>` (read-only), so what upkeep passes and what it
  checks the CLI takes cannot drift. Eight post on drupal.org under your name
  and go through the write gate (a terminal or `--yes`): `issue:fork`,
  `issue:get-access`, `issue:assign`, `issue:unassign`, `issue:reassign`,
  `issue:label`, `issue:unlabel`, `issue:relabel`. Those always pass
  `project/<machine>#<nid>`, never a bare number, because a migrated
  project's iids continue drupal.org's nids and a bare number names
  *something* on both sides. Two act locally in the module working copy of an
  existing environment and are not gated: `issue:setup-remote`, and
  `issue:fork-checkout`, which runs the CLI's `issue:checkout` under a name
  that leaves upkeep's own `mr:checkout` alone. Every run passes
  `--no-interaction` and puts the arguments after `--`, so a label starting
  with a dash is not an option. `mr:logs` is **not** here — see
  `internal/gitlab/`.
- `internal/gate/` — fast-lane gate classification (READY-AUTO / REVIEW / BLOCKED).
  **`BLOCKED` is set by red CI and by nothing else** — the gate never inspects
  mergeability, so it does not mean merge conflicts whatever older docs said.
- `dashboard.Guidance` turns a row into a plain-English status and the command
  to run for it, which is what the dashboard renders by default; the gate's own
  reason tokens move behind `-v`. The *order* the reasons are considered is the
  design: several apply at once and only one phrase can show, so they rank by
  what blocks progress — nothing upkeep can fix, then your evidence the work is
  wrong, then missing evidence. **Every row yields a command** — red CI and
  draft are *modifiers* on the status, not reasons to suggest nothing, since
  both are exactly when a maintainer wants the branch locally; a property test
  over every subset of gate reasons holds that. `command.Glossary` +
  `upkeep explain` define every term the tool prints, which nothing did before:
  the patch arrow existed only in a source comment. The overview's columns use
  the same words as the rows they summarise — `PATCH ISSUES` (not `PATCHES`,
  which would collide with a row's file count) and `CI FAILED` (not `BLOCKED`,
  which is what that verdict is actually set by). There is no `REVIEW` column:
  it counted everything neither ready nor CI-failed, i.e. every row.
- **Which issue queue a project uses is the project's property, and
  drupal.org states it.** Issue queues are migrating into GitLab one project at
  a time, so `IssueQueues` (`internal/cli/command/issuequeue.go`) routes per
  project behind the existing `IssueClients`/`IssueSource` seam and every
  consumer — dashboard, gate, patch surface, `issues`, `issue:start`, `issue:publish` — is
  unchanged. The GitLab reader returns **`drupal.Issue`**, not a parallel type,
  because each of them is about an issue rather than about where it was read
  from; a second shape would have been a second code path through all of them.
  **Detection is `field_project_has_issue_queue` on the project node** —
  drupal.org's own statement, false for `helper` and true for pathauto, token
  and jumplinks. It costs no request (`ProjectNid` already reads that node, so
  the nid and the flag share one fetch and one cache entry) and it answers for
  a migrated project with *nothing open*, which the first design — counting
  GitLab issues — could not. `issues_enabled` and `open_issues_count` were the
  obvious signals and are **absent from an anonymous project read**, so they
  are unavailable to a tool whose reads need no credential. **Not knowing is
  not "moved"**: an unreadable project node reads drupal.org, which is what
  every release so far did, because guessing wrong scans an empty queue and
  reports a module as having no open issues at all. A migrated project whose
  GitLab side fails is a **reported shortfall, never a fall back** to the queue
  drupal.org has just said is not the live one — that would list the migrated
  issues as though they were all there were.
  **The justification is not the one it looks like, and the first version of
  this comment had it wrong.** api-d7 is *not* stale for a migrated project:
  measured on `helper`, api-d7 lists 73 open issues against GitLab's 74 and the
  statuses agree exactly (needs review 13, needs work 3, RTBC 1, to be ported
  1), every migrated issue kept its node, and `drupal.org/node/<nid>` 301s to
  the work item — which is why the six `drupal.IssueURL(nid)` call sites still
  produce working links. What justifies reading GitLab is the **one issue in
  that difference**: iid 3619172 was opened after the migration and has no
  drupal.org node at all, so no api-d7 query can return it whatever it filters
  on. That is 1 of 74 today and *every future issue* on that project. Worse
  than the gap is the collision — GitLab continues its iid sequence from the
  migrated nids, so a native issue's number is also some unrelated drupal.org
  node's id (3619172 is a change notice there), and a lookup built from it
  lands on that node. **`IssueSource.Issue` therefore takes the project**: it
  was always implicit, both callers had the module in hand, and for a migrated
  project the implicit version is actively wrong.
  **The label vocabulary is read off helper, never derived from drupal.org's
  names**, and the difference is load-bearing: drupal.org's "Active" is
  `state::accepted`, so the migration renames rather than transliterating —
  which is why `state::postponed` and `state::fixed` are *not* mapped (they
  return no rows; "Fixed" is `state::closed` with no reason label, 92 of 100).
  Closure is three passes so label order cannot decide the answer — structural
  `state` field, then the open `state::` scope, then the `why::` scope that
  carries drupal.org's several flavours of closed (`why::duplicate`,
  `wontFix`, `worksAsDesigned`; 8 of 100 closed issues). An unrecognised label
  is ignored and the issue still lists. `Files` is empty because a project that
  has moved takes contributions as merge requests, so the patch surface finding
  nothing is the truth rather than a gap, and `User` is **never routed** — a
  uid is a drupal.org account id whatever queue the issue came from, and a
  migrated project has no patch files to promote. The `issues` progress line
  stopped saying "from drupal.org", which was a claim rather than a report;
  where it read is said *afterwards*, by the reader that decided, and only when
  that is not where it has always been — a line confirming the status quo on
  every run is a line people stop reading.
- **GitLab's closing vocabulary pairs a merge request too.** A project whose
  issue queue has moved to GitLab declares what a branch fixes the GitLab way:
  `Closes #N`, and the four verb families of GitLab's documented default
  closing pattern — clos(e|es|ed|ing), fix(|es|ed|ing), resolv(e|es|ed|ing),
  implement(|s|ed|ing). Demonstrated on `helper`: MR !94 is on branch
  `url-helper` with "Closes #3619171", so no title convention, no leading
  digits in the branch and no drupal.org URL — it paired with nothing while
  GitLab's own `/closes_issues` knew the answer. **Read from the description
  upkeep already has, never from that endpoint**, which would be one request
  per merge request — a cost already on record at 155 requests for a pathauto
  refresh. The endpoint is the authority; the description is where the
  authority reads it from. Ranked *above* `relatesTo` and applied in both
  modes, because a declaration outranks a mention and the two do appear
  together: a bot merge request says only "Relates to #NNN" and whoever takes
  it over adds what it fixes. The owning rule is unchanged — a mention still
  cannot claim an issue, or anybody could suppress its patches by referring to
  it — and the drupal.org signals still win where they exist, so a project
  that has not moved behaves exactly as before. The word boundary is
  load-bearing: without it "prefixes #12" is "fixes #12".
- **An MR belongs to the issue its fork was made for.**
  `IssueReference::fromForkPath()` reads the nid out of `issue/<module>-<nid>`,
  and `GitlabClient::issueForkNids()` maps every fork of a project in one
  request (source-project id => nid) rather than one per MR. It outranks every
  other signal in `Contribution::pair()` because it is a fact about how the
  repository came to exist. It is also the **only** thing that pairs a Project
  Update Bot MR: those are titled "Automated Project Update Bot fixes" on
  branch `project-update-bot-only`, and say only "Relates to #NNN" — which
  `extractOwning()` rejects by design so a bot cannot suppress an issue's
  patches by mentioning it. Correct, and it left every bot MR paired to
  nothing.
- **"Has this been done?" for issues kept open on purpose.** Bot compatibility
  issues stay open by convention so the bot can post again, so an open one may
  have landed months ago. `mergedMergeRequests()` fetches merged MRs alongside
  open ones (without which a landed issue reads as untouched),
  `Contribution::landed()` names the merge and `hasWorkNewerThanLanding()`
  is the discriminator — anything on the issue newer than the merge is new
  work. **It never says "resolved" and never changes a status**: both readings
  are statements about evidence, and closing is a judgement about the
  convention. Live proof of the two shapes: conditions_helper #3596502 (active,
  MR merged 2026-06-12) vs field_visibility_conditions #3598272 (needs review,
  open draft). **Both views** carry it, through one implementation:
  `Contribution::renderMergeRequestCell()` is static because
  the dashboard row renders the same cell and only sometimes holds an `Issue`.
  A landing outranks every other reading of the row. It is a fact about the
  *issue*, not about a merge request — the row a maintainer is staring at is
  usually the bot's open draft while the work that landed came from a different
  MR entirely — which is why a row keyed on the issue gets it for nothing.
  `ModuleSnapshot` carries `mergedMrData` and `forkNids`; a snapshot written
  before they existed reads as "nothing known to have merged", i.e. the old
  behaviour.
- `results.LocalEvidence` is what a row knows locally **across every core
  that applies**, now that core is evidence rather than identity. Several
  cores can disagree and the cell is one string, so **worst case wins and
  names its core** (`fail 10`, `stale 10`, `pass 11 · ? 10`); every core is
  listed under `-v`. `FastLaneGate::classify()` takes the applicable cores and
  this, and is stricter than what it replaced: **every** applicable core must
  be green, where the old (subject x core) rows let a merge request green on 11
  and unchecked on 10 present a READY-AUTO row that the fast lane then took.
  `attentionCore()` is where a row's NEXT command gets its `--version=`, so the
  cell and the command cannot name different cores. Its `$byCore` is typed
  `array<array-key, …>` deliberately — PHP stores `"10" => x` as `10 => x`, so
  no caller can supply string keys and declaring them would be a type false at
  every call site.
- **A branch supports several cores at once.** `drupal.CoreCompatibility`
  reads `core_version_requirement` from a branch's info.yml (fetched with
  `GitlabClient::fileContents()`, one request per branch a row could sit on)
  and answers which tracked cores apply. `ModuleSnapshot::$coreConstraints`
  caches the **raw constraint**, not a resolved answer — the registry's tracked
  cores can change between the fetch and the read, and a snapshot holding
  "10,11" would be answering a question nobody had asked yet.
  `RowFactory::applicable()` narrows per row, which matters more now the fast
  lane needs *every* applicable core green: an unchecked core the branch never
  claimed would deny a merge on its own.
  Measured live: pathauto's *single* 8.x-1.x declares `^10.2 || ^11 || ^12`,
  so treating core as part of a row's identity multiplied every row by a test
  matrix while saying nothing new. Matching
  is interval intersection, not a regex over majors — computed here rather than
  by a library, and verified against 18,273 cases generated from
  composer/semver with no divergence:
  `^10.2` does declare core 10, and only an interval gets that right. **Null is
  "cannot tell", never "supports nothing"**, and an empty intersection returns
  the tracked set unchanged — a module vanishing from the dashboard is the
  worst failure mode this tool has. `MrResolver` also **refuses a core
  the merge request's own tree does not declare** — checking a tree on a core
  it never claimed fails at composer resolution and reads as though the
  contribution is broken. That matters more now the core can be inferred from
  the disk for an unregistered module: without it upkeep would pick a core and
  then blame the module for it. **The merge ref, or the head ref when GitLab
  publishes none — never the branch it targets.** It read the target branch
  first and that was backwards for the commonest merge request upkeep sees: a
  core-compatibility MR exists to add the new core to info.yml, so the target
  branch cannot declare it until the work lands, and the guard refused the one
  thing it existed to let somebody verify. Same ref question
  `MrCheckout.preferredRef` answers and the same answer, because this has to
  agree with the tree `applyMr` will check out. The merge ref SHA is read once
  and shared with the context rather than fetched twice. The suggestion names only cores that are both
  declared *and* built here. Unreadable info.yml, unparseable constraint,
  closed endpoint: all silence, because refusing on not-knowing blocks work
  over a file that merely failed to fetch.
- **A patch belongs to the branch its issue is filed against.**
  `drupal.BranchCandidates` turns the issue's version into a base branch and
  `PatchApplication::$baseBranch` carries it to the adapter, which prefers it
  over whatever the working copy sits on — without it a 2.0.0 issue's patch was
  applied to the default 1.0.x and read as needing a re-roll. **It never
  parses authoritatively**: it proposes candidates most-specific-first
  (`2.0.0` → `2.0.x` → `2.x`) and the caller intersects them with
  `GitlabClient::branchNames()`, because the field holds whatever anyone typed
  — sampled live: `2.0.0`, `8.0.x-dev`, `4.6.x-dev`, `5.1`, `6.14`, and `x.y.z`
  56 times. Every failure (no version, no token, unreadable branches, no match)
  falls back to the old behaviour and says so; none refuses, because this
  exists to be right more often, not to add a way to be stopped.
- `upkeep issues` reads merge requests from the dashboard snapshot when there
  is one and **live when there is not**. It used to be cache-only, to spare a
  never-refreshed cockpit "a credential error" — anonymous reads removed that
  constraint, and the watchlist split made the gap harmful: an unwatched module
  has no snapshot and cannot be given one (`dashboard --refresh` surveys the
  watchlist), so every issue looked unclaimed and NEXT said `upkeep issue:start` on
  work somebody had already done. The fork map is fetched with the merge
  requests, because it is the only thing that pairs a Project Update Bot MR to
  its issue. Any failure costs the CONTRIBUTION column, never the list.
  **Filters narrow the list after the scan, except `--status`**
  (`issuesfilter.go`). `--status` narrows the request itself; `--search`
  (every word, in the title), `--branch`, `--category` and `--priority` filter
  what came back, because neither queue can be asked for them in a way both
  readers share, and ninety issues filter locally for nothing. `--branch`
  matches through `drupal.BranchCandidates`, the patch surface's reading of
  the version field, so `2.0.x` keeps `2.0.x-dev`, `2.0.0` and `2.0.5`; an
  issue naming no version is left out and **counted on stderr**, since it is
  on no stated line rather than on another one. **An unknown value is
  refused (exit 2) before any read.** `--status` used to fall back to every
  open status, reasoning that an empty table would read as "none" — but the
  fall back printed the whole queue under a command line that said it had
  been narrowed, which is the same lie the other way round.
- **The issue loop** (`issues` / `issue:start` / `issue:publish`) is the entry point the
  tool lacked: every other verb begins at a contribution, so writing a fix
  happened outside it. `drupal.IssueStatus::open()` is the canonical scan —
  the old Needs Review + RTBC pair is `awaitingReview()` and saw 42 of
  pathauto's 93 open issues. `adapter.IssueBranch` names a maintainer's own
  branch to drupal.org's `<nid>-<slug>` convention; it is **not** an
  `adapter.IsManagedBranch`, and the distinction is load-bearing: `mr-<iid>` and
  `patch-<nid>` are reset with `checkout -B` on every apply, which against a
  work branch would destroy commits held nowhere else. The two are disjoint by
  construction (no managed prefix starts with a digit; a work branch always
  does), `startWork()` never resets, `pushWork()` never forces, and
  `MrCheckout::resolveBaseBranch()` refuses a work branch as a base — cutting a
  disposable branch from it would test the contribution *plus* unpushed work
  and report a verdict on the contribution alone. `issue:publish` opens merge
  requests and never merges: proposing work for review is the opposite of the
  risk the one-approval-per-merge stance manages.
- **An issue can be read by its number** (#82): `upkeep issue <module>
  --issue <nid>` prints the details, the description and every comment, and
  `issue:start` prints the description. Before this the only way in was a merge
  request, and the moment the description matters most is before one exists —
  an agent told to stay inside upkeep had to stop and ask. The by-number form
  **never opens a browser** (it exists to be read, often by something with no
  browser), the merge request form still does, and `--json` never does.
  `IssueSource.IssueComments` is routed like `Issue`, because a migrated
  project's iid is also an unrelated drupal.org node's id and asking api-d7
  would return somebody else's thread. **GitLab comments are read through
  GraphQL, not REST**, because REST's `/issues/:iid/notes` answers 401 to an
  anonymous read while the issue itself and GraphQL's `release:notes` connection both
  answer — measured on helper 3619172. System notes are dropped. An unread
  thread is `null` in the JSON and an empty one `[]`, and neither reader ever
  returns a partial thread as a whole one. **drupal.org stores HTML**, so
  `drupal.PlainText` reduces it (a deliberately small regexp reducer over the
  filtered-HTML vocabulary, not a parser, and no new dependency);
  **GitLab's Markdown carries HTML too** — the migration's issue template and
  the bot's note on every migrated issue — so `drupal.MarkdownText` holds code
  fences and spans aside and reduces the rest, which matches what the page
  shows since GitLab renders inline HTML rather than printing it. The
  description is **not** in `Issue.ToAPIMap`, so the dashboard snapshot does
  not carry every open issue's prose for no reader; a command that shows an
  issue reads it live. Comments are never read by a scan: they are a request
  or more per issue.
- **`issue:create` opens an issue where it can and drafts one where it
  cannot** (#89). Where is drupal.org's statement
  (`IssueSource.IssuesOnGitLab`, the same `field_project_has_issue_queue`
  the router reads), never inferred from where a read went. On GitLab it is
  an API write under the maintainer's name — gated like `issue:publish`, confirmed
  at the `Prompt`, gate before credential. On drupal.org api-d7 is
  read-only, so it prints `node/add/project-issue/<machine>` on stdout with
  the text to paste, writes nothing, is not gated, needs no token, and exits
  **0**: it did everything that can be done, and 1 would read as the issue
  having failed. An unreadable answer assumes drupal.org *and says so*,
  naming the GitLab form too. Title and description only: labels are the
  project's own vocabulary, read off it rather than assumed.
- `internal/patches/` — the patch-contribution surface. `patches.Select`
  decides *which* patch on an issue was meant (`--file` pins, `--latest` takes
  the newest, one candidate settles itself, several are `ambiguous` so the
  command can prompt — an unmatched `--file` is a refusal, never a fallback);
  `patches.Fetcher` is the download boundary (http(s) only, name reduced
  to a safe basename, body sniffed for a diff header, size capped) and the only
  thing that writes a patch to disk. Also holds how an issue's work arrived
  (`patches.Kind`:
  patch-only / patch + MR / patch with an empty MR / MR-only / nothing) and the
  issue-plus-its-MRs pairing `patches` renders. An MR counts as covering an
  issue only when it claims authorship of it
  (`drupal.ExtractIssue::extractOwning`, which unlike `extract()` rejects a
  bare "Relates to #NNN" mention) **and** carries changes
  (`gitlab.MergeRequest::carriesChanges()`, which keys on
  `diff_refs.base_sha != head_sha` — `changes_count` is null on an empty MR
  and `detailed_merge_status` reads `draft_status` for a draft, so both lie).
  Unknown emptiness always reads as real work; nothing may treat it as empty.
  `patches.Attribution` is the commit message a *promoted* patch travels
  under (`patch:promote`): promoting is the one operation here that moves
  another person's work into history under whoever pushes it, so the message
  names the account that posted the file, in drupal.org's own
  `Issue #NNN by author: Title` convention — which `IssueReference` already
  parses, so the resulting MR pairs with its issue by the ordinary rule.
  **No `--author`, no `Co-authored-by:`, ever**: both want an email, api-d7
  publishes a username and a profile URL and no address, and a synthesised one
  would put a guess about somebody's identity into permanent history. An
  unresolvable author is warned about and the commit says the work is not the
  promoter's — silence there is the exact misappropriation the attribution
  exists to prevent. The author costs one extra request and no more: the file
  resource's `owner` reference is already in the payload the client
  dereferences for the filename (`IssueFile::$ownerUid`), so only
  `DrupalOrgClient::user()` is new work, once per promotion.
  **A patch that will not apply is the start of a re-roll, not a dead end.**
  Applying escalates (straight, `--3way`, `-C1`) and only then reports; the
  report distinguishes two failures that want opposite things.
  `PatchCheckout::cutFromReleaseTarball()` reads the failing context for the
  lines drupal.org's packaging script appends to every `.info.yml` at release
  time — `version`, `project`, `datestamp`. A patch generated from an unpacked
  release carries them as *context*, no commit has ever had them, and it
  therefore cannot apply to a checkout however fresh the branch is; telling
  somebody to "re-roll against 1.0.x" sends them looking for changes nobody
  made. Found on static_setting_contexts #3603341, where the report blamed a
  file that had not moved. Either way the refusal ends by naming
  `patch:promote --partial`, which applies every hunk that still fits onto the
  issue work branch and leaves the rest as `.rej` files — the work of
  re-rolling rather than a description of it. It **never commits**: a
  promotion's commit carries the patch author's name
  (`patches.Attribution`), and half their patch plus a pile of rejects is
  not what they wrote, which is the misattribution that rule exists to
  prevent. Exit 1, not 0, because the patch did not apply and a script reading
  success would publish half a contribution. Nothing fitting at all refuses as
  before — an empty working copy beside rejects is no head start. The apply
  reads `git apply --reject`'s *output*, never its status: it exits 1 even
  when it applied most of the patch. `adapter.PatchPromotion` carries which
  outcome happened, because "committed at this SHA" and "partly applied,
  nothing committed" are different answers and a nullable string would not
  have said which.
  `check` runs the same suite against whatever the working copy
  holds, needing no MR and no token, and **caches nothing**: every other
  verdict is keyed by a subject and a revision so staleness is detectable, and
  a working copy has neither — an entry keyed on a guess would put
  permanently-fresh evidence in front of the fast-lane gate. It closes a
  dangling instruction: `issue:start` had been telling people to run
  `upkeep check <module> --branch`, a flag that was never built.
  `patch:promote` stops at the commit — `issue:publish` is the outward-facing half,
  and it routes through `EngineAdapterInterface::promotePatch()`, which
  delegates to `startWork()` rather than reimplementing it: a work branch may
  hold the only copy of something, so it must never meet `applyPatch`'s
  `checkout -B`.
- `internal/dashboard/`, `internal/results/` — dashboard row assembly, cached check
  results (`<cockpit>/results/`). The dashboard is two-tier: bare `dashboard`
  renders `dashboard.ModuleSummary` (one line per module), naming a module or
  passing `--all` renders the rows. The summary is aggregated from exactly the
  rows the drill-down would print, never recounted from the underlying data —
  two counts of the same thing that can disagree are worse than one. **A row is
  one issue's work on one module branch** — identity is `(module, issue,
  branch)` and evidence is per core. That
  removed two multipliers which added rows without adding information: an issue
  appeared once per merge request *and* again as a patch row, which is why
  `RowFactory` carried a filter whose only job was suppressing the duplicate it
  had just made; and every row was multiplied by the module's tracked cores
  even though a branch supports several at once. The one multiplier left is
  real — an issue backported to two branches is two pieces of work — and a
  merge request claiming no listed issue keeps a row of its own, which 33 of
  pathauto's 162 do. Subjects (MRs, patch issues) are still counted once per
  module. A row with no *open* merge request carries no `GateVerdict`, so
  `isReadyAuto()` is false for it *by construction* rather than by a check
  someone has to remember. `RowAssembler` has no snapshot and so groups
  nothing — one row per merge request, which is what the fast lane wants; the
  *classification* is identical, which is the part that must not drift.
  The ISSUE cell used to be filled by a per-merge-request drupal.org lookup —
  **155 requests on a pathauto refresh**, plus an attachment lookup per file on
  each. A row *is* an issue now and takes it from the open-issue scan the
  snapshot already holds, so that fetch and `ModuleSnapshot::issue()` are gone.
  Verified end to end against live pathauto data rather than fixtures:
  244 rows became 115, and of the 48
  merge requests left unpaired, 46 name an issue that is genuinely closed and
  2 name none — no pairing misses.
  `results.MergeRequestKey` keeps MR and patch results in separate path namespaces
  (`<iid>` vs `patch-<nid>`) — both subjects are identified by a number and
  nothing keeps the ranges apart, and a patch verdict
  read as an MR verdict would put unmergeable evidence in front of the
  fast-lane gate. Patch results are keyed by `patches.Revision` (a hash of
  the patch's source URL, not its bytes — the dashboard must judge staleness
  from the attachment list without downloading anything).
- `internal/baseartifact/` — per-core base tree + clean-install dump build/scan.
  Lifecycle in full (building, rebuilding, what propagates, sharp edges):
  `docs/base-artifacts.md`.
  **A core major in pre-release is built deliberately, and everything after
  that follows it.** `drupal/recommended-project:^12` resolves to nothing
  while 12 is in alpha — packagist carried exactly one 12.x release when this
  was written — and composer says only that no matching version was found.
  That is not an edge case for this tool: a Drupal major spends months in
  alpha and beta, and *that is when compatibility work happens*, since the
  Project Update Bot merge requests the fast lane exists to merge are about
  the unreleased core. `baseartifact.AssertStability` holds the whole answer.
  `--stability` is a **flag, never a fallback**: substituting a pre-release
  when a stable constraint finds nothing would make every later verdict a
  statement about a tree nobody asked for, and a base artifact set is the one
  place a silent substitution is least acceptable. A failed *stable* resolve
  gets the hint appended to composer's own words; once a stability was given
  it does not, because then the constraint is not the obvious suspect and
  repeating advice already taken buries what composer said. Nothing downstream
  takes the flag — `drupal/core-dev:^12` fails to resolve for exactly the same
  reason, so `ensureCheckToolchain()` pins core-dev to **exactly** the
  installed core (`CoreDevRequirement`, from the lock, else the artifact
  meta's `core_version`), and an exact version carries its own stability.
  Derived rather than asked for again: a second flag could disagree with the
  tree it is installing into, and this way 13 and everything after it need no
  change here. **Exact rather than `^N`, and coder never required directly,
  because core-dev picks the standard** (#74): a bare `drupal/coder` was
  written as `^9.0`, which only core-dev 11.5+ accepts, so under the
  environment's pre-release stability composer moved core-dev to 11.5.0-beta1
  beneath an 11.4.11 core — and phpcs ran coder 9 where CI ran 8.3, finding
  none of CI's five errors. `ToolchainDrift` spots an environment provisioned
  that way (core-dev and core disagree in the lock, or coder sits in
  require-dev) and re-provisions it; positive evidence only, so a missing
  lock never costs a resolve.
  **A pre-release tree records its own stability, and without that nothing
  installs into it.** `composer create-project drupal/recommended-project:^12@beta`
  applies the stability to that one install and never writes it into the
  composer.json it creates, so the tree declares `stable` while its lock holds
  a beta core — and every later `composer require` is a partial update composer
  refuses *over core*, whatever you were installing. Verified with a real
  resolve: `composer require psr/log:^3`, entirely stable and unrelated, fails
  that way. Wiring the module, its dev requirements, the check toolchain and
  the drush install are all `composer require`, so **no environment seeded from
  a pre-release tree could do anything at all** — `--drush` addressed a symptom
  of this. `Builder.persistStability` runs `composer config minimum-stability
  dev` and `prefer-stable true` after the resolve and before anything copies
  the tree. `env:dev` rather than the stability asked for, because `beta` fixes the
  above and still cannot install a dev toolchain; `prefer-stable` is what makes
  `env:dev` safe and is not optional — measured, core 12.0.0-beta1 plus drush
  `^14@dev` moved no already-locked package and left exactly three at dev.
  Nothing is written for a released core, whose tree must stay byte-identical
  to what the previous version produced.
  **`--drush` is still needed on top of it.** Core `12.0.0-beta1` pins guzzle
  `^8.0.1` and symfony `^8.1`; drush 13.8.0 wants guzzle `^7.0`, `13.x-dev`
  wants symfony `^6 || ^7`, and only `14.x-dev` (guzzle `^7.8.2 || ^8.0`,
  symfony `^7 || ^8`) fits — so `--with-all-dependencies` cannot help, nothing
  satisfies both sides. **The hint said `^13@dev` first and that was wrong**:
  13.x-dev clears guzzle, which is the constraint composer names first, then
  fails on symfony. Checking the one dependency in the error message is how
  that happened, and a test now pins `^13@dev` out of the hint. A flag rather
  than a fallback for the same reason `--stability` is one, with the added one
  that an unpinned dev branch can break overnight. **Since #108 that table is
  history**: 14.x was abandoned unreleased and Drush 15.0.0 carries its ranges,
  so core 12 resolves a release with no flag; the hint survives for the next
  major and names `drushDevBranch` (`^15@dev`). **The constraint is persisted and the stability is not**, an
  asymmetry that is the point: `meta.yml` takes `tool_require`, because
  `check`/`mr:review`/`env:dev` do not take the flag and should not, so a set built
  with a constraint provisioning then ignored would be a working artifact set
  no command could use — while the stability is *derivable* from the recorded
  `core_version` via `StabilityOf`. The key is `omitempty` and optional on
  read, so every set built before it existed still reads.
  **The adapter boundary shaped this, and the invariant caught the first
  attempt.** `drush` is one of the forbidden words, so none of it could live
  where it was first written (`baseartifact`, and a `--drush` string in the
  command): `internal/adapter/drush.go` holds the package, the hint, *and the
  flag's own name*, and `base-artifacts:build` declares a flag whose name it
  asks the adapter for. The orchestrator genuinely does not know which tool it
  selects; `baseartifact.Meta` calls the field `ToolRequire` and treats it as
  opaque. An engine driving something other than drush answers differently in
  one file and no command changes.
  **A rebuild is staged beside the live set, never over it.** `--force` used to
  `rm -rf` the version directory and *then* resolve into the empty space, so a
  routine "pick up the newer alpha" rebuild that hit a network blip left the
  core with no artifact set at all — every environment for it unusable, the
  previous set unrecoverable. The build now resolves into
  `<base-artifacts>/.building-d<major>-<hex>/<major>/` and swaps at the end:
  the outgoing set is renamed aside, the incoming one takes the name, the
  staging directory goes. Two renames in one directory, so the exposure is
  bounded by those rather than by the minutes a resolve and a site install
  take, and a failed build costs the attempt only (the run says the existing
  set is untouched, because the other reading is that everything is gone). The
  leading dot is load-bearing: `versionsOnDisk()` matches whole numbers, so a
  build in progress is invisible to `base-artifacts:status`, to prune, and to
  the core inference that gives an unregistered module its versions — a
  half-built tree must never read as a core somebody can be offered. A staging
  directory left by a killed build is collected by the next build for that
  core; nothing else would, since prune protects the whole base-artifacts
  directory. The residual window is the two renames, and the failure messages
  name every path rather than deleting anything. There is deliberately **no**
  restore branch for a failed second rename: both renames need write
  permission on the same two directories, so it cannot be reached once the
  first has succeeded, and the message reports the staging directory as a
  whole instead of branching on a state that cannot occur.
- `internal/maintenance/` — prune/status inventory and selection.
- `internal/workflow/` — shared MR- and patch-flow context and the exit-code contract
  (0 did what was asked / 1 the supervised work failed / 2 upkeep could not do
  the job).
- `internal/filesystem/` — the single write path (`FileWriter`: atomic
  temp-file + `rename()`, explicit modes, reports a write that does not land)
  and `Canonicalize`/`IsWithin` containment. `Commit` holds the only direct
  file write in `internal/`.
- `internal/security/` — `Redactor` (scrubs credential material out of process
  output before it is logged, rendered, or cached), `ScrubbedEnvironment`
  (removes `UPKEEP_GITLAB_TOKEN` from every child process environment), and
  private security forks: recognising a checkout of one (`PrivateForkRemote`)
  and reading one from a pasted URL (`ParseFork`).
- `internal/notes/`, `internal/config/` — release-notes drafting; config resolution.
- **Release notes are decided by history, not dates** (#86). `release:notes` listed
  merged merge requests updated after the last tag's commit date, and the
  merge request that *made* the tagged commit is always updated at or after
  that date — so every draft listed the release's own last change as new.
  Now the boundary is the newest tag **in the release branch's history**
  (`TagReachable`: `<branch>..<tag>` is empty), the range is
  `CommitsBetween(<tag>, <branch>)`, and a merge request counts when its
  merge, squash or head commit is in it (`notes.InHistory`). The date only
  bounds the listing, a day early for committer clock skew. The branch is
  `--branch` or the newest release line (`notes.ReleaseBranch`), **not** the
  default branch — liquid_voting's is `main`, still at 1.0.0 — and the
  heading names it, because 2.0.x and 2.1.x give different answers. All
  anonymous: the commits endpoint takes a revision range in `ref_name`.
- **Release notes have two renderings of one `notes.Draft`.** Markdown is
  the default and whole (heading, notice, sections). `--format=html` is the
  drupal.org release node's body only: `h3`/`ul`/`li`/`a`, the subset of
  drupal.org's allowed tags it needs (anything else is stripped there), every
  GitLab string `html.EscapeString`ed, links only for http(s) URLs. The
  heading is left out — drupal.org shows project, version and date — and
  goes to stderr (`Draft.Context`); nothing merged is an empty stdout.
  `release` always prints HTML, since the release node is the one place its
  notes are pasted.
- **`release` pushes refs, not a working copy** (#87). The commit is already
  on drupal.org, so `adapter.ReleasePusher` fetches exactly that one commit
  (`--depth=1 --filter=tree:0`, by full SHA, which GitLab serves anonymously)
  into a scratch bare repository and pushes `<sha>:refs/tags/<v>` — plus
  `<sha>:refs/heads/<X.Y.x>` for a new line — with `--atomic`, over SSH,
  because upkeep never hands git a credential. No environment, no token, and
  the SHA confirmed at the prompt is the SHA pushed however the branch moves
  meanwhile. drupal.org's rules are `internal/release`, pure functions of
  names: a version is checked against its **own line** only (a backport is
  not "older"), a tag sits on `X.Y.x` or `X.x`, and an existing branch is
  released at its tip, never behind it. CI failures warn and never refuse —
  including allowed-to-fail jobs, since a green pipeline is not a clean one.
  The release node is drupal.org's and the API is read-only, so it ends at a
  link (`node/add/project-release/<project nid>`, `IssueSource.ProjectNid`,
  never routed). Gated like `issue:publish`, but asked of the `Prompt` as `mr:merge`
  is, so the confirmation itself is testable.
- **Command names say what they act on** (#97, before 1.0). `mr:*` for
  somebody's merge request (`mr:check`, `mr:review`, `mr:checkout`,
  `mr:merge`, `mr:needs-work`, `mr:logs`), `issue:*` for an issue, including
  the work loop (`issue:start`, `issue:publish`), `patch:*`, `env:*`
  (`env:dev`, `env:exec`, `env:path`), `module:*` (`module:add`,
  `module:cores`, `module:remove`), `release` and `release:notes`. Plural
  bare names list, singular namespaces act: `issues`/`issue:*`,
  `patches`/`patch:*`, `modules`/`module:*`. Bare
  names are what acts on everything or on your own work: `dashboard`,
  `check` (your working copy — `--working-copy` is no longer needed), the
  lists (`issues`, `patches`, `modules`, `issue` to show one) and
  housekeeping. `issue <module> <number>` takes the number as the argument,
  like every `issue:*` command; `--mr` reaches it through a merge request.
  The release candidates' names are hidden aliases (`renamed()` in root.go)
  that warn on stderr and run the new command, until 2.0; `check <module>
  <mr>` and `issue --issue` warn the same way inside their commands. The
  JSON envelope's `command` names the payload's shape, not the CLI word, so
  it did not change (`patch:check` already said `check`). `api:probe` is
  hidden: a diagnostic, not part of what 1.0 promises.
- **`mr:diff` and `patch:diff` show the code under review**, which nothing
  did: `mr:check` gives a verdict and `mr:review` a site. `mr:diff` reads
  GitLab's `raw_diffs` (anonymous, plain text, `gitlab.MergeRequestDiff`) —
  the merge base to head, the Changes tab's diff, **not the merge ref** that
  `mr:check` tests, because a review reads the contributor's change and that
  is the diff GitLab anchors inline comments to. `patch:diff` is the patch
  surface's choice and cached download, printed; no environment, nothing
  applied. stdout is the diff alone, coloured by line prefix only on a
  terminal, so it pipes into delta or less unchanged. **The groundwork for
  posting a review back**: line comments need GitLab's `diff_refs`, and the
  `/versions` endpoint that also carries them answers 401 anonymously.
- **`mr:comment` posts a review as inline comments** (`internal/review`).
  It reads self-review's `review.xml` (v1–v3, matched without namespace) and
  places each comment from the merge request's **own diff**, because GitLab
  anchors an added line by `new_line`, a removed one by `old_line` and an
  unchanged one by both, while a review records one side: `FileDiff.Locate`
  reads a hunk's lines and shifts a line outside every hunk by what the hunks
  before it added or removed. Ranges are `line_range` with GitLab's
  `line_code` (SHA-1 of the path and both numbers, GitLab's definition).
  Verified on git.drupalcode.org (sdc_showcase !5): added, unchanged inside
  and outside a hunk, a range and a suggestion all land as DiffNotes, and a
  line outside the diff is **accepted**, not refused or demoted. A suggestion
  is a GitLab `suggestion:-N+0` block only on the new side. A file-level
  comment or a file not in the diff becomes a general comment naming it,
  said in the preview. Comments with a `remote-id` came from the forge and
  are skipped; replies and attachments are counted, not posted. **A review
  of another head is refused**: `ReviewedHead` reads `remote-head-sha` or a
  `<sha>..<sha>` in `git-diff-args`, and line numbers from another version
  point at other lines. **What posted is recorded** beside the review
  (`<review>.posted`, comment key → discussion id), so a run cut short by a
  failure is repeated without double-posting; a refused credential stops at
  the first comment. Gated like `issue:create`: gate, credential, question.
  `diff_refs.start_sha` is read from the merge request, which answers
  anonymously, so only the posts need the token.
- **`mr:diff --review` opens a merge request in self-review**
  (`adapter.SelfReview`, behind `command.ReviewOpener`). No environment: the
  project is cloned `--filter=blob:none --no-checkout` into
  `<cockpit>/cache/review/<project>` once, and each review fetches
  `refs/merge-requests/<iid>/head` (which serves a fork's branch from the
  project itself) and the base SHA. self-review runs **on exactly
  `<base_sha>..<head_sha>`**, which it records as `git-diff-args` — that is
  what `mr:comment`'s staleness check reads, verified end to end on pathauto
  !191. The file goes to `<cockpit>/reviews/<module>/mr-<iid>.xml`, outside
  `cache/` because it is somebody's writing; an existing one is passed as
  `--resume-from`, which also makes an **agent's draft** editable: self-review
  resumes a file it did not write (verified), and finishing stamps the exact
  range on it. **A walkthrough guide needs no code**: self-review loads
  `<output-basename>.guide.xml` beside its `--output` at startup (verified with
  self-review-serve 2.3.1), so an agent writing `mr-<iid>.guide.xml` there gets
  guided mode; the skill says how. No `--flat`/`--guided` flag on purpose —
  self-review's own Guided/Flat switch appears whenever a guide loaded, and it
  has no option to ignore one. Desktop `self-review` before `self-review-serve`, or
  `UPKEEP_SELF_REVIEW`; it is optional and never a dependency.
  **`mr:comment` reads that same path when `--from` is not given**
  (`defaultReviewPath`, keyed by the project's machine name so a registered
  and an unregistered module agree), so posting needs only the module and the
  number; `--output` elsewhere makes `--review` print the `--from` it needs. Its output goes
  to stderr so stdout is the review file's path alone. Passthrough, not the
  timed runner: it is interactive and has no business being killed.
- **No outward command runs from inside a private security fork** (#106,
  `command/privatefork.go`, `security.PrivateForkRemote`). Security issues are
  worked in a private fork per issue (`security/<issue>-<module>-security` on
  git.drupalcode.org) and nothing from one goes public before the coordinated
  release; the Security Team's advice is to run agents *inside* that checkout,
  on files only. So `guardPrivateForks` wraps every command behind the write
  gate, plus `mr:merge`, aliases included, to refuse when the working
  directory's repository has a remote in `security/` or `drupal-security/`.
  **No `--yes`**, unlike the write gate: that one lets a person authorise a
  public action in advance, while here the action is what must not happen.
  Dry runs too, because one rule is easier to trust than one with exceptions.
  `PushWork` checks the module working copy as well, because the Security
  Team's page describes adding the fork to an existing clone. Detection reads
  the repository's `config` (following worktrees' `gitdir`/`commondir`) rather
  than running git. The refusal names the remote, **never its URL**, which
  names the module and the issue and may be read by an agent whose output
  leaves the machine. It is a guardrail, not the boundary: the boundary is that
  the token reaching the fork is not one upkeep or an agent holds, which the
  token guide says. `outward`'s set is pinned by name in its test.
- **`security:checkout` / `security:check` / `security:remove` test a fix
  in a private fork without upkeep holding its token** (#106, step 2;
  `internal/security/checkout.go`, `adapter/securitycheckout.go`,
  `command/security.go`). A security checkout is an ordinary environment with
  three differences, each the point. **The clone is typed into**:
  `git -c credential.helper= clone -c credential.helper=` through
  `proc.Passthrough`, because git prompts on `/dev/tty` and the timed runner
  puts its child in a process group of its own, which a terminal read would
  stop. The second `-c` writes the empty helper into the new repository, so a
  later push there asks again rather than storing. upkeep still never hands
  git a credential, and `security:checkout` refuses without a terminal and has
  no `--yes`. **The name is a hash** (`upkeepsec-<sha256(path)[:12]>-d<core>`):
  engine project names are listed by tools upkeep does not control, and one
  carrying the module would tell anybody — an agent on unrelated work included
  — which module has an unreleased security issue. It also deliberately misses
  the inventory's `upkeep-…-d<n>` shape, because prune tears down by
  (module, core) and for one of these would have named the *public*
  environment; `security:remove` is the way out, through the same
  local-work guard as every teardown (`teardownGuarded`). **The public project
  is a `public` remote with push URL `no-push`**, the Security Team's advice for
  public clones applied to the one place upkeep creates one. `security:check`
  takes no module: it finds the checkout holding the working directory
  (`ReuseSecurityEnv`), caches nothing (as `check`), and **never provisions** —
  a stale checkout is a refusal naming `security:checkout`, because a rebuild
  re-clones and needs a person to type the token, and an agent may run
  `security:check` while it may not run `security:checkout`. One checkout per
  core, each its own clone: sharing one working copy across environments would
  need a path the container can see outside its project, and it cannot.
- **`security:release` publishes the fix without a token** (#106, step 3;
  `adapter/securityrelease.go`, `command/securityrelease.go`). Run from inside
  the checkout, it takes the fix from the checkout's HEAD **on this machine**
  rather than downloading the merge request's diff: whether a fine-grained
  token can read `.diff`/`raw_diffs` was an open question, and the checkout
  already holds the fix, fetched with the token the person typed. A scratch
  clone of the public release branch (anonymous HTTPS, verified to be at the
  tip the version was checked against) fetches HEAD from the checkout's path
  and `merge --squash`es it, then commits with a generic message — squashed
  so the fork's commits and messages never reach the public history, merged
  rather than diffed-and-applied so a fix cut from an older commit of the line
  lands on the tip three-way, and a conflict refuses. The push is branch and
  tag in one `--atomic` push over SSH, as `release`: the branch update is a
  fast-forward, so anything landing meanwhile refuses both. The version obeys
  `internal/release`, and the line's branch must exist — a security fix goes
  on a line in use, and `release` creates new lines. **Warnings, never
  refusals**: outside Tuesday 17:00 UTC onward, test files in the fix (the
  team wants exploit-revealing tests after the advisory), and a HEAD the fork
  may not have reviewed: on no branch of it (asked of every remote-tracking
  ref, because a branch made locally has no upstream — the case the first
  version missed, found in a real dry run), or behind its branch there. Uncommitted
  tracked changes are refused, since the release is the commit. Terminal
  required, no `--yes`, and no `--yes` flag also keeps it out of the
  private-fork guard, which is the point: it is the one outward command meant
  to run inside the checkout.
- **Two site CLIs, chosen per environment from the lock** (#108,
  `adapter/sitecli.go`). Drush 15 replaced its entrypoint with Drupal core's
  `dr` — `vendor/bin/drush` is a stub that prints "call dr" and exits 1 — and
  conflicts with core below 11.5, so an unconstrained require gives Drush 13
  on core 10 and 11.0–11.4 and Drush 15 from 11.5. Core 10 is end of life and
  still in use, so both are driven: `siteCLIFor` reads `drush/drush`'s major
  from `composer.lock` (15+ is `dr`; an unreadable version falls back to
  whether `vendor/bin/dr` exists). `dr` is `ddev exec --raw vendor/bin/dr`,
  never `ddev dr`: that command arrived in ddev 1.25.3 and upkeep supports
  1.24.10, and `--raw` skips the shell that would eat php:eval's backslash.
  The two differ in exactly two places — the base URL is `--uri` for drush and
  `--url` for dr, and `dr status` has no `--field`, so the bootstrap gate asks
  `php:eval 'echo \Drupal::VERSION;'`. **The clean install is Drupal's own
  installer on every core** (`siteinstall.go`, a PHP script through
  `ddev exec --raw php`), not `site:install`, which Drush 15 dropped: `dr
  install` is core's SQLite quick-start and, measured on ddev with core
  11.5.1, said "Drupal is already installed" over a MySQL database with no
  tables. `install_drupal()` is what site:install called, and with ddev's
  settings.php naming the database it installs there; the script ends with a
  marker, and output without it stops the build before any dump. upgrade_status
  5.1 ships a `dr` command of the same name and exit code, so the deprecation
  check needed only the tool swapped.
- **A cockpit can let environments proceed past security advisories, per
  package** (#110; `cockpit/advisories.go`, `adapter/advisories.go`,
  `command/advisories.go`). Composer 2.11 blocks package versions with
  published advisories during require/update, and core 11.5.1's
  core-recommended pins `masterminds/html5 ~2.12.0`, every release of which
  has one — so the check toolchain (`require --with-all-dependencies`) could
  not be installed for that core at all. A setting, not a hard-coded
  exception, because the next upstream pin will be another package: an
  `advisories.ignore` mapping in `registry.yml` of package to
  `{constraint, reason}`, reason required, managed by `advisories`,
  `advisories:ignore` and `advisories:unignore` so nobody edits the file.
  **Every registry edit now writes both halves** (`Editor.publish` takes the
  ignores), or a module edit would have silently dropped them. The factory
  reads them from the registry (an unreadable one applies none; the command
  reports it) and the engine writes them into the *environment's*
  composer.json as `config.policy.advisories.ignore` before each of its five
  `composer require` calls, through `ddev exec --raw composer config --json`,
  replacing the whole value (removal is `--unset`) and skipping the round trip
  when composer.json already holds exactly that. Never into the base tree.
  Said once per run with every package and reason; a Composer too old to take
  the key is a warning, because the require after it may need nothing
  ignored. Verified on real ddev: core 11.5.1, the ignore set, and the full
  check suite ran where the toolchain install had refused.
- **There is no browser UI, and that is a decision.** `upkeep ui` served the
  cockpit as a local web page: a second renderer over the same core, actions
  shelling out to `cmd/upkeep` so exit codes and redaction were inherited
  rather than reimplemented. It was removed. Nothing forced it to track the
  core it rendered, and it fell behind twice — the row-model rework, and then
  the change that made `issues` read merge requests live when there is no
  snapshot, which its state builder never got. The result was a page showing
  no issues for every module while the CLI showed them, which is worse than
  having no page. The structural problem underneath: every action handed you
  back to the terminal the moment it failed, so it was a read-mostly view
  competing with a CLI that reads better, and the one action worth a button —
  merging — is deliberately absent under the DA one-approval stance. It is in
  git history if it is ever worth reviving; reviving it means solving "what
  makes this stay in step with the core", not porting the code.
- **The agent skill is published, and upkeep does not install it.**
  `skills/upkeep/SKILL.md` is the flat layout the skills.sh CLI documents
  (`skills/<name>/SKILL.md` in a standard discovery location), so
  `npx skills add owenbush/upkeep` finds it — verified against the real CLI,
  which clones the *default branch* and reads the frontmatter, so merging is
  what publishes a skill and a release has nothing to do with it. Required
  fields are `name` (lowercase, hyphens, ≤64) and `description` (≤1024, and it
  is the *routing signal*, so it says when to use the skill rather than only
  what it does); `metadata.internal` must stay unset, since it hides the skill
  from discovery. **Only one skill directory**, because `.claude/skills/` is
  also a discovery location and a second there would publish two skills from
  one repository.
  **There is deliberately no `upkeep skill` command.** One was built and
  removed: it printed the embedded file for redirecting into place, and every
  example written around it hardcoded one agent's directory. The skills CLI
  handles **seventy-odd harnesses**, auto-detects which are installed and takes
  `--agent`; upkeep could only compete by carrying that table and keeping it
  current, which is not its job — and the command cost a `go:embed` package at
  the module root, a coverage exclusion, and a thirty-first command on a
  surface already reported as overwhelming. What survives of the idea is the
  useful half: the skill ships **inside the release archive** beside the
  LICENSE, for the case npx cannot serve (no Node, no network), costing one
  file rather than a command that pretends to know your agent's layout.
  **What the skill carries is judgement, not a command list** — that is
  `docs/guide/which-command.md`. Where to stop, which branches get destroyed,
  what an exit code means, what costs minutes, and the two things an agent
  otherwise reports wrongly and confidently (a green pipeline is not a clean
  one; CI tests the merge ref, not the branch).
  **Its shape is an invariant**, in `internal/invariant/skill_test.go`, because
  nothing in the binary reads the file any more: the frontmatter standard, the
  body length, that it names no particular agent, and that the stop section
  still *lists* all three outward commands. Pinned to the bullets rather than
  the names — the section also explains the `--yes` behaviour, so every name
  survives deleting the list itself, which a mutation run found twice.
  **The enforcement is in the binary.** A skill is instructions and
  instructions can be misread, so `issue:publish` and `mr:needs-work` refuse without a
  terminal and `mr:merge` refuses outright. An agent passing `--yes` to get past
  one unasked is the agent at fault, not the gate being awkward — a thing worth
  being able to say plainly, and only true because the gate exists.
- **Shell completion** — `upkeep completion <shell>` is cobra's own,
  and command names complete for free. What does not is *values*, so
  `UpkeepCommand::complete()` suggests the registry's module machine names for
  the `module` argument and the named module's tracked cores for `--version`.
  It **may never throw**: completion runs on every press of TAB, and an
  exception would spill a stack trace across the prompt — so an unresolvable
  cockpit or an unparseable registry suggests nothing and the ordinary run a
  moment later reports it properly. Values nothing local can enumerate (MR
  IIDs, issue nids) are deliberately not completed: that would be a network
  round trip per keystroke.
- Tests sit beside the code they cover, as `_test.go` files.

## Quality gates

Four, matching the PHP's, and all blocking in CI
(`.github/workflows/go.yml`, on Go 1.26 and 1.27):

```bash
gofmt -l cmd internal   # must print nothing
go vet ./...
./coverage.sh           # the suite, and the per-package coverage floor
go run ./cmd/upkeep --help
```

**`composer install` breaks the Go build**, and that is not a bug in either.
Go switches to vendor mode whenever a `vendor/` directory sits next to
`go.mod`, and Composer's is exactly that. `vendor/` is gitignored and CI never
sees both — the Go jobs run no `composer install` and the PHP jobs run no Go —
so it bites only a working copy that has done both. `rm -rf vendor` puts the
Go side right; `composer install` puts the PHP side back. It resolves for good
when `internal/` goes.

**`docs/commands.md` is generated and CI checks it** (`go run ./cmd/docgen`
writes it, `--check` fails when it is stale), so a new command lands with
its regenerated reference.

**Live checks are not gates.** `go run ./cmd/livecheck [module]` drives the
domain core against real data, and `go run ./cmd/livecheck --cli-contract`
holds the installed drupalorg-cli to the signatures of the ten commands
upkeep wraps (via `drupalorg help`, posting nothing). Both need the network,
so run them before a release or a drupalorg-cli upgrade rather than per push.

CI also runs `go test -race ./...`, the invariant tests named separately so a
red build is legible, and a `go mod tidy` job — which earned its place
immediately by catching cobra and yaml.v3 marked `// indirect` when both are
direct dependencies, something no amount of local testing would notice with a
warm module cache.

**A fifth job, and it is a gate even though it is not one of the four.**
`.github/workflows/vulnerabilities.yml` runs `govulncheck` over `./...`, and
it is the complement to Renovate rather than a duplicate: Renovate asks
whether a newer version exists, which for three slow-moving dependencies is
usually no, while this asks whether a known vulnerability sits on a path upkeep
calls. **Most of what it finds is the standard library of the toolchain**,
which the dependency bot is deliberately told to leave alone (`.github/renovate.json5`). It earned its place on the day it was added:
the `go` directive said 1.24.4 and the scan reported **35 called
vulnerabilities, every one of them stdlib**; raising the floor to the last 1.24
patch left 23, because Go backports only to the two most recent minors and
1.24 had stopped being one, so those 23 were never going to be fixed there.
The toolchain moved to 1.26 and the scan came back clean. Not one of the four
gates, the race detector, `go mod verify` or Renovate would have said a
word. It reads the toolchain from `go.mod` rather than naming one, so what is
scanned is the floor anyone building this is held to, and a vulnerability fixed
only in a later minor fails the build until that floor moves — which is the
decision it should force. **Its own workflow because of the schedule**: the
vulnerability database changes without this repository changing, so a run
triggered only by a push would miss the case it exists for. Weekly, plus
pushes, plus a button. It blocks, and it can go red with no commit behind it;
that is the signal working.

**The coverage floor is per package, not one number** (`coverage.sh`). This
is the port of the PHP's 100%-line coverage threshold, and being
per-package is the point: statement coverage is not line coverage, and one
overall figure lets a well-covered package pay for a bare one. Each floor is
where that package actually stands, so the only direction it moves is up — the
script fails a package that drops below its floor **and** one that rises above
it without the floor being raised, because a floor left behind stops being a
gate. Lowering one is a decision, written in that file where a reviewer sees
it. Three packages are excluded, each with a written reason. **Never lower a
floor to make a change pass**; that is the exact move the gate exists to
prevent.

**Mutation testing is the verification discipline.** After each package, break
the behaviours it claims one at a time and confirm the suite catches each. A
survivor is either a missing test — write it — or a genuinely equivalent
mutant, documented at the code. This is not ceremony: it has caught assertions
that could never fail (a table row searched for `"keep"` when every path in it
contains "up**keep**"; column offsets measured in bytes while the table pads in
runes; a whole coloriser unexercised because a test's output is not a
terminal), and each of those was invisible to reading.

## The fifth suite, and it is not one of the gates

`internal/contract` crosses the container boundary: real ddev, real commands,
reading what comes back. It needs docker and a started fixture project, so it
skips itself without one and the four gates stay fast and offline.

```bash
internal/contract/fixture/setup.sh ~/contract-fixture
UPKEEP_DDEV_PROJECT=~/contract-fixture go test ./internal/contract/ -v
```

It exists because the rest of the suite is structurally blind to a whole class
of failure. **Three bugs shipped past a fully green PHP suite in two days**,
all at the point where a built string meets a real container: a command that
could not survive `ddev exec`, a `cd` copied from CI whose precondition
ddev-drupal-contrib does not meet, and a dependency the path-repository layout
never installs. Every adapter test in this repository drives a *fake* runner,
which records what it was handed and cannot tell you whether a container would
accept it.

The fixture is deliberately **not** a Drupal site. Everything under test is a
fact about the layout, and a bare ddev project starts in about a minute where
installing Drupal takes fifteen — which is the half that makes container CI
flaky and then ignored.

**Half of it needs no container.** `issue:publish`'s git half is plain git against
whatever URL it is handed, so a `file://` bare repository exercises it
completely — including the `pre-receive hook declined` a fresh issue fork gives
you, which a hook reproduces on demand and the real thing does not. Those run
in the ordinary Go workflow; only the ddev half waits for the contract one.
**No credential, no network, and no merge request is opened anywhere.**

`.github/workflows/contract.yml` runs it per push, **and fails if the tests
skip themselves**: a job that goes green having executed nothing is the hole
this suite exists to close. `internal/contract` is excluded from the coverage
floor with that reason written in `coverage.sh` — measuring it would report
whatever the local machine could run.

**Assert positively here.** Reintroducing the `cd` bug on purpose showed why:
it moved the failure earlier, to a `--basepath` error, so a test watching for
the historical "Referenced sniff" text passed while the check was
comprehensively broken. What holds is "a Drupal sniff fired" and "phpcs
produced a report" — the negative strings are kept to explain a failure, not
to detect one.

One guard is weaker than it was, and the comment says so: the original
`unbound variable` shape no longer reproduces on ddev 1.24, where an
assignment and its use in one `ddev exec` argument survive. That test now
refuses the whole class of command-level failure rather than one symptom.

## Ported from PHP

This was a PHP application, rewritten command for command in Go. The record
of how that was done — and of the eight defects the port found in the PHP on
the way — was `docs/go-port.md`, removed with the other design documents; it
is in git history, and its one operational half is `docs/reference/releasing.md`.
Nothing here restates it: a second copy of the truth loses, which is why
`docs/commands.md` is generated rather than written.

**The corpora are the PHP's answers, and they are still the specification.**
`registry.yml`, `meta.yml`, the dashboard snapshot's raw api-d7 payloads, the
patch cache's safe filenames, the "did you mean" edit distance, and the
`core_version_requirement` semantics are each held to a committed corpus that
the PHP generated — `corpus.json` and `testdata/`. The generators went with
the implementation they drove and are in git history; the answers stay,
because a cockpit written by the old binary is still a cockpit this one has to
read.

Where the port deliberately differs from what the PHP did, the reason is **in
a comment at the code** rather than here: the stage lines that go to stderr
rather than stdout, the `--draft` prefix that is not doubled, the merge-ref
keying that the PHP got wrong in three places. Each says why where it happens.

### Structural invariants

`internal/invariant/` holds checks over the source itself, for properties no
single code path shows. They are ordinary tests, and they are stricter than the
PHP greps they replace:

- **Only `internal/proc` may start a child process.** Stricter than the PHP
  invariant, which only requires each construction to scrub the environment.
- **Engine specifics stay inside `internal/adapter`.** An AST scan for
  `{ddev, docker, colima, mutagen, drush, podman}` case-insensitively outside
  that package, skipping comments. It earns its keep: it refused a
  `--scratch-dir` help string that named Docker.

### Shapes Go forced

- **Package cycles.** PHP tolerates `Adapter ↔ Maintenance` and
  `Adapter ↔ BaseArtifact`; Go does not. Broken with neutral types
  (`adapter.ProjectVolume`) and consumer-declared interfaces
  (`baseartifact.InstallSite`, `maintenance.Teardown`, `dashboard.Reader`).
  Declare the interface where it is *used*, not where it is implemented.
- **No base class.** The PHP has twenty-one commands extending
  `internal/cli`. `internal/cli` does those jobs instead, which is the
  better shape for them: what they share is behaviour applied to a command, not
  identity.
- **One composition root.** `cmd/upkeep/main.go` builds a
  `command.Surface` and hands it to `command.NewRoot`. It and
  `adapter.DdevContribFactory` are the only places engine selection happens.

## Hard rule: the adapter boundary

Engine specifics (ddev, ddev-drupal-contrib, docker, container/volume names)
live **only** in `internal/adapter/`. The rest of the orchestrator talks to
`EngineAdapterInterface`, obtained from an injected `EngineAdapterFactory`,
and must stay engine-agnostic. Guard:

```bash
grep -ri "ddev" internal/ --exclude-dir=Adapter
```

must return nothing. **The `-i` is load-bearing.** The guard was previously
written case-sensitively, and passed only because five command classes
constructed `DdevContribAdapter` with a capital D — nominally satisfied,
substantively breached. Engine selection now happens once, in `cmd/upkeep`.
If a change needs engine knowledge outside `internal/adapter/`, grow the adapter
interface instead.

The same rule holds on the Go side, where it is a test rather than a grep
(`internal/invariant/adapter_boundary_test.go`) — an AST scan, so a comment
mentioning ddev is fine and a string literal is not. Growing
`adapter.Engine` is the answer there too.

## Conventions

- Commands resolve the cockpit as `--cockpit` > `UPKEEP_COCKPIT` > the
  nearest directory at or above cwd holding a regular-file `registry.yml`
  (`cockpit.Resolve`, walking to the filesystem root the way git finds
  `.git`) — so a command run from inside a working copy under
  `<cockpit>/projects` finds its cockpit (#77). The shell's spelling of cwd is
  walked first, then the canonical one, so a symlinked projects directory
  works either way; the found root is canonicalised by `cockpit.New` as a
  named one is. Only the cwd fallback walks: a named cockpit is used as named,
  and `init` takes its directory directly and never walks. A walk that finds
  nothing **falls back to cwd rather than failing**, because the drupal.org
  commands run without a registry when no cockpit was named; `LoadRegistry`
  is where that reports, as an exit 2 naming `--cockpit` and `UPKEEP_COCKPIT`.
  The projects root resolves as `--projects-root` > `UPKEEP_PROJECTS_ROOT` >
  `<cockpit>/projects` (when that directory exists) > `~/.upkeep/projects`.
- The resolved projects root — and `base-artifacts:build --scratch-dir` — must
  canonicalise to a path under `$HOME`, or the command is refused with exit 2.
  This is functional, not just hardening: the tree is bind-mounted into the
  Docker VM and macOS providers only share the home directory, so an
  environment outside it can never start. Containment is checked on the
  canonical path (`filesystem.Canonicalize`), so `..` and symlink escapes are
  caught. **There is no escape hatch**; adding one is a decision, not a patch.
- `--version` is *always* the target-core selector, never an app-version flag
  — on check/review/dev/exec/env:path/needs-work, as a filter over assembled
  rows on dashboard, and on `base-artifacts:build` (which used to spell it
  `--core`). The application-level `-V/--version` is deliberately removed in
  `cmd/upkeep`.
- The one MR-IID rule lives in `cli.MrIID`: a positive integer,
  or exit 2. `!0` is not a merge request, so it is refused rather than turned
  into a confusing 404.
- Exit codes are a CLI-wide contract, mapped once in `cli.Run` and expressed
  by the `workflow` constants: **0** the command did what was asked, **1** the
  work it supervised failed, **2** upkeep could not do the job. A command
  returns `workflow.OK` or `workflow.Failed`; returning an `error` is the
  documented way to report a 2, so no command has to remember the number.
- Every write goes through `filesystem.Commit` — atomic, checked, explicit
  mode. Do not add a raw `os.WriteFile`; an ignored error is how `init` used
  to report "Cockpit created" over a registry that never landed. Caches holding
  token-scoped remote data or raw check output are `0600` in `0700`
  directories (`filesystem.ModePrivate` / `ModePrivateDir`).
- `UPKEEP_GITLAB_TOKEN` is never forwarded to a child process
  (`security.ScrubbedEnvironment`), and process output is passed
  through `security.Redactor` before it is logged, rendered or cached.
  **A child receives a credential only through `proc.Exec`'s explicit
  credentials map**, named at the call site, never inherited, never in argv,
  and redacted from everything returned. Exactly one caller uses it:
  drupalorg-cli, as `DRUPALORG_GITLAB_TOKEN`. git never gets a token. A second
  caller is a decision to write down here, not a convenience.
- **Every suppression requires a written justification** — a comment on the
  line above saying what is being suppressed and why it cannot be fixed. That
  applies to `//nolint`, a `t.Skip` that is not conditional on the environment,
  and lowering a floor in `coverage.sh`. The repository currently has **zero**
  `//nolint`; that is the state to preserve. Verify with:

  ```bash
  grep -rn "nolint" cmd/ internal/
  ```

  Prefer restructuring the code over suppressing the tool. An untested error
  path is exactly the kind that reports success over a failure.
- Merges are one-human-approval-per-MR by DA policy; never add a batch or
  unattended merge path (see README "Policy stance"). Held by
  `internal/cli/command/merge_test.go`, which asserts a second merge request
  needs its own answer.
