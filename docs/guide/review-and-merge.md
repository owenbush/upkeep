# Review, merge and release

Reading the change, looking at the thing in a browser, the one-approval-per-merge fast lane, drafting release notes, and cutting the release.

For a whole review from start to finish, see [Review a merge request](reviewing-an-mr.md).

## Read the change

```bash
upkeep mr:diff pathauto 191
upkeep patch:diff pathauto 3628857
```

print the code under review as a unified diff, with no token and no
environment. `mr:diff` is the merge request as GitLab's Changes tab shows it:
the contributor's branch against where it was cut, which is also what GitLab
attaches inline comments to. `patch:diff` is the patch file itself, chosen the
way `patch:apply` chooses (`--file`, `--latest`, or a prompt when there are
several).

stdout is the diff and nothing else, coloured only on a terminal, so it pipes
into whatever viewer you use:

```bash
upkeep mr:diff pathauto 191 | delta
upkeep mr:diff pathauto 191 | less -R
```

`mr:diff` shows the change as written. `mr:check` tests it merged into the
current target, which differs when the target has moved on since the branch
was cut, so a clean diff and a red check are not a contradiction.

## Write a review on its lines

```bash
upkeep mr:diff pathauto 191 --review
```

opens the merge request in [self-review](https://github.com/e0ipso/self-review), a
separate review tool, where you comment on lines, suggest changes and finish the review.
upkeep saves it to `<cockpit>/reviews/<module>/mr-<mr>.xml`, which is where `mr:comment`
looks for it, so posting needs only the module and the merge request number. `--output`
saves it elsewhere, and upkeep then names the `--from` that posts it. Running it again on the same merge request reopens
the saved review. The review is of the merge request's exact commits, and the file
records them, which is how `mr:comment` knows whether it is still current.

The desktop app is used when it is installed, the browser version otherwise, and
`UPKEEP_SELF_REVIEW` names either. The merge request is fetched into a copy of the
project under `<cockpit>/cache/review/`, without file contents: no environment, no token.

## Post a review as inline comments

```bash
upkeep mr:comment pathauto 191 --dry-run
upkeep mr:comment pathauto 191
```

posts the review `mr:diff --review` saved for that merge request as inline comments,
each on the line it is about. `--from <file>` posts a review file from anywhere else:
anything in [self-review](https://github.com/e0ipso/self-review)'s format, which is a
separate tool, not part of upkeep.

- **Lines are placed from the merge request's own diff.** An added line is
  anchored by its new number, a removed one by its old number, and an unchanged
  one by both, which upkeep works out from the diff when the review recorded
  one side. Ranges stay ranges.
- **A suggestion becomes one GitLab can apply**, on lines of the new file. On a
  removed line it is shown as a code block instead, since there is nothing on
  the new side to replace.
- **What cannot go as written is said first.** A comment on the whole file, or
  on a file the merge request does not touch, is posted as a general comment
  naming the file. Attachments, replies, and threads that already exist on the
  merge request are not posted, and the preview counts each.
- **A review of an older version is refused.** When the review says which
  commit it was of and the merge request has moved since, its line numbers
  may point at other lines, so review it again. A review that does not say is
  posted with a warning.
- **It asks first.** Every comment is shown, then you confirm. Without a
  terminal it refuses unless `--yes`, like the other commands that write under
  your name, and it needs a GitLab token. `--dry-run` shows each comment
  exactly as it would be posted and needs neither.
- **It records what posted**, in a `.posted` file beside the review, so
  running it again after a failure posts only what did not land.

## Review an MR in the browser

```bash
upkeep mr:review field_visibility_conditions 2 --version=11
```

applies the MR to the running site in that environment, makes sure the module
is installed, and prints the site URL plus a one-time login URL.

## Fast-lane merge

```bash
upkeep mr:merge --fast-lane
```

walks the current `READY-AUTO` rows **one at a time** and asks for an
explicit per-MR approval; only an approved row is merged, via a single API
call. Rows that are not `READY-AUTO` are shown in a non-actionable summary
and are never offered. Immediately before each merge the MR is re-fetched:
head-SHA drift, a CI regression, a state change, or a new draft marker
demotes the row (with reasons) instead of merging, and the merge call itself
carries the expected head SHA so GitLab rejects races the re-check cannot
see.

**Policy stance.** The Drupal Association permits automation to *prepare*
work but expects merges to be individual human actions. Upkeep enforces that
structurally: one prompt, one approval, one API call per MR. There is no
batch mode, no flag that merges without prompting, and no unattended mode in
v1 — an unattended mode would need explicit DA approval first. `--fast-lane`
is required precisely because the command performs merges; the flag names the
workflow, it never skips approval.

**Degraded path.** If the GitLab instance refuses API merges (the merge
endpoint closed to PATs — HTTP 403), an approved row is not lost: Upkeep
prints the exact browser merge URL for that MR and records it as handled
manually. You perform the same single human action, just in the browser. A
rejected *credential* is HTTP 401 and is reported differently, because "use
the browser" would be the wrong advice for a bad token.

**Exit codes.** `mr:merge` exits 0 when everything you approved went through (or
you approved nothing), 1 when any merge failed, and 2 when GitLab rejected the
credential or no token was configured.

## Issue status

Most merge requests link to a drupal.org issue (via the `Issue #NNN:` title
convention or the branch name). To view the linked issue's details and open
it in the browser — where you can change the status to RTBC, Needs work,
etc.:

```bash
upkeep issue entity_type_access_conditions --mr 2
```

This extracts the issue number from the MR, fetches the issue from its queue
(title, status, priority, version, description and comments), and opens the
issue page in your browser. Use `--no-open` to just print the details
without launching the browser, or `--json` for a document instead.

To read an issue that has no merge request yet, name it directly:
`upkeep issue <module> <nid>`. That form only reads, and never opens
a browser.

The `--mr` value must be a merge request IID — a positive integer.
Anything else (`abc`, `0`, `-3`) is refused with exit 2 rather than being
turned into a request for `!0` and a confusing 404. The same rule applies
everywhere an MR number is taken: `mr:check`, `mr:review`, `issue`, `mr:needs-work`.

The dashboard also shows issue status for each MR in the ISSUE column (e.g.
`#3467675 (review)`), pulled live from the drupal.org API.

> **Note:** the drupal.org API is read-only, so status changes go through
> the browser. The `issue` command gets you there in one step.

## Release notes

```bash
upkeep release:notes conditions_helper
```

drafts paste-ready release notes: every MR merged into a release branch since
that branch's last tag, grouped and linked. Markdown by default. Takes a registered
machine name or a full project path (e.g. `project/conditions_helper`).

What counts as new is decided by git history, not dates: an MR is listed when
the commit it landed as (merge, squash or fast-forward) is in
`<last tag>..<branch>`. The last tag is the newest one in that branch's
history, so a tag cut on another release line is never the boundary.

The branch is the newest release line (2.1.x over 2.0.x, 2.x over 8.x-1.x),
falling back to the project's default branch, and the heading always names
it. Pass `--branch` to draft another:

```bash
upkeep release:notes liquid_voting --branch=2.0.x
```

For a drupal.org release node, whose body is HTML, pass `--format=html`:

```bash
upkeep release:notes liquid_voting --format=html
```

```html
<h3>Changes</h3>
<ul>
  <li>Issue #2: Fix stale vote form after voting (<a href="https://git.drupalcode.org/project/liquid_voting/-/merge_requests/3">!3</a> by owenbush)</li>
</ul>
```

It uses only `h3`, `ul`, `li` and `a`, which drupal.org's text format keeps,
and escapes titles and names, so a title with `<` or `&` in it pastes as
written. The heading is left out — drupal.org shows the project, version and
date — and the range is printed on stderr instead. With nothing merged,
stdout is empty.

## Cutting a release

```bash
upkeep release liquid_voting 2.1.3 --dry-run
upkeep release liquid_voting 2.1.3
upkeep release liquid_voting 2.2.0 --ref=2.1.x
```

tags a release on git.drupalcode.org after checking it against drupal.org's
rules:

- the version is `X.Y.Z` (with an optional `-alphaN`, `-betaN` or `-rcN`), or
  `8.x-1.5` on a legacy branch;
- it does not exist yet and is newer than the latest release on its own line
  (a backport to 2.0.x after 2.1.2 is fine);
- it is tagged on its line's branch — `X.Y.x`, or `X.x` when that is the one
  the project has — at that branch's **tip**.

When the branch does not exist yet, which is every new minor, pass `--ref`
with the commit to cut it from; the branch and the tag are then pushed
together, atomically. A `--ref` that is not the tip of an existing branch is
refused, because the release would leave out commits the branch already has.

Before pushing it shows the tag, commit, branch and draft notes, warns if
CI on that commit has failed jobs (counting the ones allowed to fail, like
phpcs and phpstan), and asks. With no terminal it refuses unless `--yes`;
`--dry-run` shows everything and pushes nothing. It pushes over SSH and needs
no token and no environment.

The notes are printed as HTML, as `release:notes --format=html` writes them. Afterwards
it prints the drupal.org link for creating the release node. The API is
read-only, so that step is yours: choose the tag, paste the notes.
