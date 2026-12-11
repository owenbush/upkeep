# Review a merge request

A worked review from start to finish, without leaving the terminal: find what is waiting, check it, read it, try it, write your comments on its lines and post them.

The example is pathauto's MR !191. Substitute your own module and merge request number throughout.

## Before you start

- **Reading needs nothing.** Steps 1 to 5 work with no GitLab token.
- **Posting needs a [GitLab token](gitlab-token.md).** Step 7 writes under your name.
- **Writing comments on lines needs [self-review](https://github.com/e0ipso/self-review)**, a separate review tool upkeep opens for you. Install it once:

  ```bash
  brew install --cask e0ipso/self-review/self-review   # macOS desktop app
  npm install -g @self-review/serve                    # anywhere Node runs; opens in your browser
  ```

  upkeep uses the desktop app when it finds it, and the browser version otherwise. Set
  `UPKEEP_SELF_REVIEW` to the program's path to choose one yourself.

## 1. Find what is waiting on you

```bash
upkeep dashboard pathauto
upkeep issues pathauto --status=review,rtbc
```

The dashboard lists every open merge request with its CI and local-check state, and the
command to run next. `issues` lists the issues waiting on a maintainer, with the merge
request on each.

## 2. Read the issue

```bash
upkeep issue pathauto 3628857
```

The issue's description and every comment, oldest first. The agreed approach is usually in
the comments, and it is what the merge request should be judged against.

## 3. Check it

```bash
upkeep mr:check pathauto 191
upkeep mr:logs pathauto 191
```

`mr:check` runs the same checks as drupal.org's CI, locally, against the merge request
merged into the current target. `mr:logs` prints the failed jobs of its pipeline on
drupal.org. A green pipeline does not mean CI found nothing: drupal.org lets PHPCS and
PHPStan fail without failing the pipeline, and `mr:check` does not. See
[Running checks](checks.md).

## 4. Read the change

```bash
upkeep mr:diff pathauto 191 | delta
```

The change as GitLab's Changes tab shows it: the contributor's branch against where it
was cut. Pipe it into whatever diff viewer you use, or read it as it comes.

## 5. Try it

```bash
upkeep mr:review pathauto 191
```

Applies the merge request to a running site and prints its address and a one-time login
link, for anything you would rather click through than read.

## 6. Write your review

```bash
upkeep mr:diff pathauto 191 --review
```

Opens the merge request in self-review. The desktop app opens a window; the browser
version prints an address to open. Either way you see the diff and can:

- **comment on a line, or select several lines** and comment on all of them;
- **suggest a change**: the replacement code, which the contributor can apply from
  GitLab with one click;
- **comment on a whole file**;
- **give each comment a category**, such as a question or a nit, which leads the comment
  when it is posted.

Press **Finish Review** when you are done. That saves the review and returns you to
upkeep, which prints the commands for the next step:

```
Review saved. See what would be posted, then post it:
  upkeep mr:comment pathauto 191 --dry-run
  upkeep mr:comment pathauto 191
```

The review is kept in the cockpit, at `reviews/pathauto/mr-191.xml`, which is where
`mr:comment` looks for it. To keep it somewhere else, add `--output <file>`; upkeep then
adds the `--from <file>` that finds it to the commands it prints.

Closing self-review without finishing saves nothing. Running `--review` again on the
same merge request opens the saved review, so you can come back to it.

upkeep fetches the merge request into a copy of the project under the cockpit
(`cache/review/`), without file contents: git fetches only the files the diff touches.
The first review of a project fetches its history; later ones fetch only the branch.

## 7. Post it

```bash
upkeep mr:comment pathauto 191 --dry-run
upkeep mr:comment pathauto 191
```

The dry run shows every comment exactly as it will be posted, and posts nothing. Then the
real run shows them again and asks before posting. Each comment lands on the line it is
about, as an inline comment on the merge request, and a suggestion arrives as one the
contributor can apply. [Review, merge and release](review-and-merge.md)
covers what is and is not posted.

**If the merge request has changed since you reviewed it**, `mr:comment` refuses, because
your line numbers may now point at other lines. Run step 6 again: it opens your review
against the new version, where you can move or drop the comments that no longer fit.

**If posting fails part way**, run the same command again. upkeep records each comment as
it lands, so a second run posts only what did not.

## 8. Decide

- **It needs work.** `upkeep mr:needs-work pathauto 191` posts the results from step 3 as a
  comment and opens the issue on drupal.org, where you set the status to Needs work.
  upkeep cannot set an issue's status: drupal.org's API is read-only.
- **It is ready.** A merge request the Project Update Bot opened, with green CI and green
  local checks, is offered by `upkeep mr:merge --fast-lane`, one approval at a time. Merge
  anything else on the merge request's page on drupal.org.
- **Either way**, the issue's status is set on drupal.org.

## Reviewing a patch

A patch has no merge request to comment on, so steps 6 and 7 do not apply:

```bash
upkeep patch:diff pathauto 3628857 --latest | delta
upkeep patch:check pathauto 3628857 --latest
```

Read it, check it, and comment on the issue on drupal.org. To turn it into a merge request
that can be reviewed line by line, see [Patch contributions](patches.md).

## With an agent

An agent can draft a review for you to edit rather than posting anything itself. It writes
self-review's format to the path step 6 uses, `<cockpit>/reviews/<module>/mr-<mr>.xml`,
and you then run step 6: self-review opens with the agent's comments in place, to keep,
change or delete before you finish and post. `mr:comment` is one of the commands the
[agent skill](agents.md) tells an agent not to run unasked.

Ask for a walkthrough guide too and the agent writes one next to the draft,
`mr-<mr>.guide.xml`. self-review then opens in guided mode, with the changed files grouped
in reading order and an overview of the change, and a Guided/Flat switch to go back to
the plain list. See [A walkthrough guide](agents.md#a-walkthrough-guide).
