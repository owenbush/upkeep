# Work on an issue

The loop that starts at an issue rather than at somebody else's merge request: issues, start, publish.

The other three commands start from a *contribution* — a merge request, or a
patch somebody already posted. These start from the issue itself, which is
where a maintainer's own work begins.

```bash
upkeep issues pathauto                  # every open issue, and what is on it
upkeep issues pathauto --unclaimed      # only what nobody has started
upkeep issues pathauto --status=active
```

```
ISSUE       STATUS      PRIORITY  VERSION  CONTRIBUTION  TITLE

#3608478    RTBC        Major     8.x-1.x  !183          Memcache Transaction-Aware Issue After…
#3616056    review      Normal    8.x-1.x  1 patch       Deprecated function: Using null as an…
#3223746    review      Normal    8.x-1.x  unclaimed     JSON API response has empty path when…
#3611658    active      Normal    8.x-1.x  unclaimed     Generator pattern cache grows unbounded…

93 open issues · 42 awaiting you · 29 unclaimed
```

### Narrowing the list

A busy queue is easier to work through filtered. Every filter combines with
the others, so an issue is listed only when it passes all of them:

```bash
upkeep issues pathauto --status=review,rtbc          # waiting on a maintainer
upkeep issues pathauto --search="alias cache"        # titles containing both words
upkeep issues pathauto --branch=8.x-1.x              # filed against that release line
upkeep issues pathauto --category=bug --priority=critical,major
```

| Flag | Keeps | Values |
| --- | --- | --- |
| `--status` | issues in these statuses | `active`, `review`, `needs-work`, `RTBC`, `postponed`, … |
| `--search` | titles containing every word, in any order and any case | free text |
| `--branch` | issues whose version is on that line: `2.0.x` matches `2.0.x-dev`, `2.0.0` and `2.0.5` | a branch name |
| `--category` | these categories | `bug`, `task`, `feature`, `support`, `plan` |
| `--priority` | these priorities | `critical`, `major`, `normal`, `minor` |

`--status`, `--category` and `--priority` take several values, comma-separated
or by repeating the flag. A value upkeep does not recognise is refused, with the
valid ones listed, rather than quietly ignored. An issue whose version field is
empty is on no stated line, so `--branch` leaves it out and says how many it
left out. The filters work the same on a project whose issues are on GitLab,
where the version, category and priority come from the issue's labels.
`--json` returns the filtered list.

`unclaimed` is the point of the view: an issue nobody has contributed to is the
most actionable row on the list. The old scan covered Needs Review and RTBC
only — 42 of pathauto's 93 open issues — so everything Active, Needs work or
Postponed was invisible, which is precisely where work begins.

Read what an issue asks for, and what has been said on it, before starting:

```bash
upkeep issue pathauto 3223746
upkeep issue pathauto 3223746 --json
```

That prints the issue's details, its description and every comment, oldest
first, from whichever queue the project uses — drupal.org, or GitLab for a
project that has moved. It needs no merge request and opens no browser.
drupal.org stores issue text as HTML, so upkeep reduces it to readable text,
keeping code blocks and link targets; GitLab's Markdown is shown as written,
with any inline HTML reduced the same way. In the JSON, `comments` is `[]` when
nobody has replied and `null` when the thread could not be read.

Then:

```bash
cd $(upkeep issue:start pathauto 3223746 --version=11)
# ... write the fix, commit it ...
upkeep issue:publish pathauto 3223746
```

`issue:start` prints the issue's description as it begins, on stderr, so stdout is
still only the path. It does not print the comments, which cost a request of
their own; it names the `upkeep issue` command that does.

`issue:start` provisions the environment and opens a branch named to drupal.org's
issue-fork convention (`<nid>-<slug>`), so drupal.org, GitLab and upkeep all
recognise it as belonging to that issue. Re-running **resumes** — an existing
branch is checked out as it stands, and nothing here ever resets, forces or
discards. That is the difference from the `mr-` and `patch-` branches, which
*are* reset on every apply so a contribution is tested alone.

`issue:publish` pushes the branch and opens the merge request. What it pushes
re-enters the pipeline that already existed: an ordinary MR that `dashboard`,
`mr:check` and `mr:merge` have always handled. Re-running after more commits reports
the MR that exists rather than duplicating it.

**It opens merge requests; it never merges them.** Those are opposite acts, and
merging stays behind `mr:merge --fast-lane`'s per-MR prompt.

**It cannot create issues or change their status.** drupal.org's API is
read-only (a POST answers 403), so that will always be a browser action —
`upkeep issue` gets you there in one step.

## Opening a new issue

```bash
upkeep issue:create helper --title "Add a date-only widget" --body-file issue.md
upkeep issue:create pathauto --title "Alias cache is not cleared" --body "Steps: ..."
```

Where the project keeps its issues decides what happens:

- **On GitLab**, the issue is created through the API under your name, after
  upkeep shows the title and body and asks. With no terminal it refuses unless
  you pass `--yes`; `--dry-run` shows it and creates nothing. It needs a
  GitLab token, and prints the new issue's URL.
- **On drupal.org**, nothing can be created: drupal.org's API is read-only. It
  prints the create-issue link on stdout and the title and body to paste,
  needs no token, and exits 0.

Labels, components and categories are not set: choose them on the issue
itself.

## Forks, access, assignees and labels

The issue-side chores drupal.org does through `/do:` slash commands are
available as upkeep commands. They take the module first, like everything
else, and run [drupalorg-cli](./install.md#requirements), so they need PHP and
drupalorg-cli 0.10.3+.

```bash
upkeep issue:fork pathauto 3223746              # posts /do:fork
upkeep issue:get-access pathauto 3223746        # posts /do:get-access
upkeep issue:assign pathauto 3223746            # assigns you; or name users
upkeep issue:label pathauto 3223746 "Needs tests"
```

`issue:unassign`, `issue:reassign`, `issue:unlabel` and `issue:relabel` take
the same shape. **The `re-` ones replace** the current assignees or labels
rather than adding to them.

These post on drupal.org under your name. Like `issue:publish`, they refuse without
a terminal to confirm at unless you pass `--yes`, and they need a
[token](./gitlab-token.md). upkeep always passes the issue qualified by the
module's project (`project/pathauto#3223746`), so a number can never land on
another project's issue that happens to share it.

Two more act only on your machine, inside the module working copy of an
environment that already exists (`upkeep env:path` names it). They do not
provision one:

```bash
upkeep issue:setup-remote pathauto 3223746      # add the issue fork as a git remote
upkeep issue:fork-checkout pathauto 3223746     # check out a branch from the fork
```

`issue:fork-checkout` is drupalorg-cli's `issue:checkout`. It has a different
name so it does not collide with `upkeep mr:checkout <module> <iid>`, which takes
over a merge request ([taking over an MR](./taking-over-an-mr.md)).

`upkeep mr:logs <module> <iid>` is related but does not use drupalorg-cli. It
prints the end of each failed CI job's log, reading the pipeline from the
issue fork where it actually ran, and needs no token.

## Projects whose issue queue has moved to GitLab

drupal.org is moving issue queues into GitLab, one project at a time. Where a
project keeps its issues is a property of the project, not a setting you
configure, so upkeep asks drupal.org and reads whichever queue is live:

```bash
upkeep issues helper
```

```
helper keeps its issues in GitLab, not on drupal.org — read from GitLab.
```

That line is printed only when a project has moved. Everything downstream is
unchanged: the same `ISSUE`/`STATUS`/`PRIORITY` columns, the same `issue:start` and
`issue:publish`, the same dashboard rows. An issue is an issue wherever it is filed.

**Merge requests never moved.** They have always lived in GitLab, so `mr:check`,
`mr:review`, `mr:merge`, `mr:checkout` and `issue:publish` behave identically on a migrated
project. The one difference you will notice is that merge requests tend to come
from the canonical project rather than an issue fork, because a maintainer with
write access needs no fork — [taking over an
MR](./taking-over-an-mr.md) covers both shapes.

### What changes, and what does not

| | drupal.org queue | GitLab queue |
|---|---|---|
| issue numbers | node id | issue iid — the same number for a migrated issue |
| statuses | Needs review, RTBC, … | `state::needsReview`, `state::rtbc`, … labels |
| patch files on an issue | yes | **no** — contributions arrive as merge requests |
| `upkeep patches` | lists them | finds nothing, because there is nothing |

The patch surface finding nothing on a migrated project is the truth rather
than a gap. A project that has moved takes contributions as merge requests, so
`upkeep dashboard` and `upkeep issues` still show all the work; only the
patch-shaped half of it is absent, because nobody posts patches there.

### Why upkeep reads GitLab at all

api-d7 is *not* stale for a migrated project — and it is worth saying so,
because the obvious assumption is wrong. Measured on `helper`: api-d7 lists 73
open issues against GitLab's 74, and the statuses agree exactly. Every migrated
issue kept its drupal.org node, which still answers, and
`drupal.org/node/<nid>` redirects to the GitLab work item.

What justifies reading GitLab is the one issue in that difference. An issue
opened *after* the migration has no drupal.org node at all, so no api-d7 query
can return it however it filters — and today that is 1 issue of 74, while it is
**every future issue** on that project.

There is a sharper edge underneath. GitLab continues its issue numbering from
the migrated node ids, so a post-migration issue's number is also some
unrelated drupal.org node's id.

**It does not fail loudly.** Reading `helper` issue 3619173 from drupal.org
returns this:

```
$ upkeep issue:start helper 3619173
Resolving issue #3619173 via drupal.org ...
Issue #3619173 "Mercury Editor" (closed)
```

That is a real, well-formed issue — node type `project_issue`, status Closed
(fixed) — belonging to the German translation project. Nothing about it looks
like an error, which is exactly what makes it dangerous: it is not a 404 you
would notice, it is a plausible answer about somebody else's work. The actual
issue is "Add timestamp date-only field widget". (If you see the `via
drupal.org` line above, you are running a build from before this, which is the
quickest way to tell.)

Reading the issue from the queue that owns the number is what keeps the number
attached to the thing it names.

### Publishing an issue that only exists in GitLab

`issue:publish` sends the branch to an **issue fork** wherever there is one, which is
every drupal.org project and every issue that predates a migration — `helper`
has 85 of them.

A GitLab-native issue has none, and never can: issue forks are minted by
drupal.org's issue page, and there is no drupal.org issue to mint from. So for
a project whose queue has moved, `issue:publish` pushes to the **canonical project**
and opens the merge request there:

```bash
upkeep issue:publish helper 3619173
```

```
Destination
Pushing to project/helper
...
Opened !104 against 2.x.
```

This needs push access to the project itself. If you do not have it, `issue:publish`
says so before pushing anything rather than after.

The merge request is described as `Closes #3619173` — GitLab's own closing
vocabulary, so GitLab links it to the issue and closes it on merge, and so
upkeep's own pairing finds it again on the dashboard.

A project that has **not** moved still gets the browser handoff for a missing
fork, because there the fork is genuinely missing and clicking "Create issue
fork" is genuinely the fix. The same missing fork means opposite things
depending on where the project keeps its issues.

### When drupal.org will not say

If the project node cannot be read, upkeep reads drupal.org's queue — the
behaviour every release so far has had — and the failed read is reported with
the run's other warnings. It does not guess that a queue has moved: guessing
wrong means scanning an empty queue and reporting a module as having no open
issues at all, which is the worst failure this surface has.
