# Set up a cockpit

The directory that holds your registry, environments, base artifacts, fixtures and cached results.

## Cockpit setup

**You do not have to register a module to work on it.** `mr:check`, `mr:review`,
`issue:start`, `issue:publish`, `issue`, `issues`, `patch:*`, `env:dev`, `env:exec` and `env:path`
take any module machine name: the project is `project/<name>` by drupal.org
convention, and the core version comes from the base artifacts you have built.
So reviewing one patch on somebody else's module needs no setup:

```bash
upkeep mr:check paragraphs 42
```

The registry is a **watchlist**. It decides what `dashboard`, `patches`,
`issues` and `status` survey, and a module you register can say which cores it
supports — which then wins over anything upkeep would infer. Register the ones
you maintain; work on anything.

The cockpit is a plain directory holding your module registry, the per-core
base artifacts, your shared fixture library, and cached check results. Create
one:

```bash
upkeep init ~/upkeep-cockpit
```

That scaffolds `registry.yml` plus empty `base-artifacts/`, `fixtures/` and
`projects/` directories. Every command finds the cockpit via `--cockpit`, else
the `UPKEEP_COCKPIT` environment variable, else the nearest directory at or
above the current one that holds a `registry.yml` — the way git finds `.git`,
so running a command from inside an environment under `projects/` finds the
cockpit it lives in. If no directory up to the filesystem root holds one, the
command exits 2 and says to pass `--cockpit` or set `UPKEEP_COCKPIT`. Only the
current-directory fallback walks up: a cockpit you name with the flag or the
variable is used exactly as named, and `upkeep init` always scaffolds where it
is told. Exporting the variable once is the comfortable setup:

```bash
export UPKEEP_COCKPIT=~/upkeep-cockpit
```

Environments live under the projects root, resolved in this order:

1. `--projects-root`;
2. the `UPKEEP_PROJECTS_ROOT` environment variable;
3. `<cockpit>/projects/`, when that directory exists — which is why `init`
   creates it: a cockpit is self-contained by default;
4. `~/.upkeep/projects`.

Whichever wins must resolve to a path under `$HOME` (see the Colima note
above).

Two more directories appear inside the cockpit as you use it: `results/`
(cached check results) and `cache/` (cached GitLab and drupal.org data). Both
hold token-scoped remote data and raw check output, so Upkeep creates them
`0700` with `0600` files. If you keep your cockpit in version control, exclude
both — they are caches, they regenerate, and they are not meant to be shared.

## Register your modules

Edit `registry.yml`. Each entry is a module machine name with its
git.drupalcode.org project path and the list of core versions you maintain it
for:

```yaml
modules:
  conditions_helper:
    project: project/conditions_helper
    core_versions: ["10", "11"]
  field_visibility_conditions:
    project: project/field_visibility_conditions
    core_versions: ["11"]
```

Or skip the hand-editing: `module:add` lists every `project/` namespace
project your token is a member of on git.drupalcode.org — for a maintainer,
that's your modules — and registers the ones you opt into:

```bash
upkeep module:add                          # interactive: pick from your memberships
upkeep module:add token_or field_helper    # non-interactive: register by name
upkeep module:add --core-versions=10,11    # cores the new entries track (default: 11)
```

Already-registered modules are never offered twice, existing entries are never
overwritten, and the command is read-only against GitLab. Note: writing
regenerates `registry.yml`, so hand-written comments in it do not survive.

## Change which cores a module tracks

`core_versions` is the one registry field that moves in the ordinary course of
maintenance — a new core major reaches alpha, an old one goes end of life — so
it is a command rather than a file edit:

```bash
upkeep module:cores jumplinks              # what it tracks today
upkeep module:cores jumplinks 12           # track core 12 as well
upkeep module:cores jumplinks --remove=10
upkeep module:cores jumplinks --set=12,11  # replace the list, in this order
```

Cores named as arguments are **appended**, which matters: the first entry is
the core a command targets when you omit `--version`, so adding next year's
core does not quietly retarget every bare `upkeep check`. Moving that default
is `--set`'s job, and nothing else's.

`module:add --core-versions` does not do this — it applies to new entries
only, and deliberately never overwrites one you already have.

If a core you start tracking has no base artifacts yet, the command says so
and names the build; see [Base artifacts](../base-artifacts.md).

## Stop watching a module

```bash
upkeep module:remove jumplinks
```

The entry goes, so `dashboard`, `patches`, `modules`, `status` and `prune` stop
covering it. **Nothing on disk is removed and nothing stops working**: the
registry is a watchlist rather than a gate, so `mr:check`, `mr:review` and `env:dev`
still take the module by name. To reclaim its environments and cached results,
run [`prune`](../reference/disk.md).

The report prints the cores it removed, as the `module:add` that puts them
back — that list is a judgement you made, and the registry was the only place
it lived.

Check what is registered:

```bash
upkeep modules
```

## Let environments install a package with a security advisory

Composer 2.11 refuses to install a package version that has a published security
advisory. Usually that's what you want. It gets in the way when something you can't
change pins an affected version. For example, Drupal core 11.5.1 requires
`masterminds/html5 ~2.12.0`, and every 2.12 release has advisories, so the check
tools can't be installed for that core until core moves the pin.

Tell your cockpit's environments to proceed past one package's advisories:

```bash
upkeep advisories:ignore masterminds/html5 --constraint="<2.13.1" \
  --reason="Core 11.5.1 pins ~2.12.0; drop once core moves the pin"
```

- `--reason` is required, and is written into each environment with the setting.
- `--constraint` limits it to the affected versions, so it stops applying once a fixed
  version is allowed. Leave it out to cover every version.
- It's stored in `registry.yml` and applied to each environment's `composer.json`
  before upkeep runs Composer there. The base artifacts are never changed.
- Every run that applies it says so, with the package and the reason.
- It needs Composer 2.11 or later in the container.

Environments are disposable test sites, which is what makes this reasonable there.
Don't copy the setting into a site that serves real traffic.

List what's ignored, and remove an entry when it's no longer needed:

```bash
upkeep advisories
upkeep advisories:unignore masterminds/html5
```

Each environment drops a removed entry the next time upkeep runs Composer in it.
