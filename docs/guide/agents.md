# Agents

Letting an AI agent drive upkeep, and where to make it stop.

upkeep happens to suit this better than most CLIs, for reasons that were not
designed for it. Exit codes are a three-value contract, so an agent can tell
*your work failed* from *you used the tool wrong*. Refusals name the command to
run. Every dashboard row ends in a next command. Reading needs no credential,
so an agent can triage without being trusted with anything.

What it needed adding was structured output and a published skill.

## Installing the skill

```bash
npx skills add owenbush/upkeep
```

That is the route, whatever you use. The [skills CLI](https://skills.sh) knows
where each of seventy-odd harnesses keeps its skills, detects which ones you
have installed, and takes `--agent` if you want to choose. upkeep deliberately
does not try to do that job: it would mean carrying a table of directories for
every agent on the market and keeping it current.

Check what a repository offers before installing anything:

```bash
npx skills add owenbush/upkeep --list
```

**Without Node, or offline**, the skill ships inside the release archive at
`skills/upkeep/SKILL.md`. Copy it to wherever your agent reads skills from —
your harness's own documentation is the authority on that path, and the skills
CLI's [agents table](https://github.com/vercel-labs/skills/blob/main/docs/agents.md)
lists them if you would rather look it up.

The file is also in the repository at the same path, so a clone has it too.

## What the skill tells it

The command list is already in [Which command do I want?](./which-command.md).
The skill carries the judgement that is not in any help text:

- **Stop before anything that writes to drupal.org.** `issue:publish`, `mr:needs-work`
  and `mr:merge` act in public under your name. Prepare the work, report the
  command, let a person run it.
- **Which branches survive.** `mr:check`, `mr:review`, `patch:apply` and
  `patch:check` force-update the branch they own, so a commit there is a commit
  waiting to be destroyed. `issue:start` and `mr:checkout` give branches upkeep never
  resets.
- **Exit 2 is your own mistake** — never retry it unchanged.
- **Checks cost minutes.** Read the JSON you have rather than running it again.
- **A green drupal.org pipeline does not mean CI found nothing**, and **CI tests
  the merge ref rather than the branch**. Both are things an agent otherwise
  reports wrongly and confidently.

## The guard is in the binary, not only in the skill

A skill is instructions, and instructions can be misread. So the two commands
an agent could most damagingly reach refuse on their own:

```bash
echo | upkeep issue:publish pathauto 3223746
# Error: publishing pushes your branch and opens a merge request on
# drupal.org under your name, and there is no terminal here to confirm at.
# Re-run with --yes if that is what you meant
```

`mr:merge` refuses outright, with no flag to pass: the approval it consumes is one
only a human can give. `issue:publish` and `mr:needs-work` take `--yes`, because
deliberate scripted publishing is a reasonable thing to want. So do the eight
`issue:` commands that post on drupal.org (`issue:fork`, `issue:get-access`,
and the assign and label families): they refuse the same way without a
terminal.

If an agent passes `--yes` to get past one of those without being asked to,
that is the agent doing something wrong, not the gate being inconvenient.

## Security issues

Security issues are worked in a private fork per issue, in the `security` group on
git.drupalcode.org, and nothing from one goes public before the coordinated release.
The Security Team's advice for agents is in
[Working safely in a private security fork](https://classic.drupal.org/drupal-security-team/working-safely-in-a-private-security-fork):
the agent works on files in the checkout, and you fetch, push and comment yourself.

upkeep holds to that in two places:

- **Every command that acts in public refuses inside a security checkout** — anything
  whose remote is in `security/` or `drupal-security/`. That is `issue:publish`,
  `mr:needs-work`, `mr:comment`, `mr:merge`, `release`, `issue:create` and the `issue:`
  commands that post. There is no `--yes` to get past it: the refusal is not asking
  whether you are sure, it is saying the action must not happen. Dry runs are refused
  too. Run the command from outside the checkout if it is for other work.
- **`issue:publish` refuses a module working copy that has a security fork as a
  remote**, because any branch in it might hold the unreleased fix.

For testing the fix, `upkeep security:checkout <fork-url>` clones the fork into an
environment of its own, and `upkeep security:check`, run from inside that checkout,
runs the checks there. The first needs you at a terminal to type the token, so an agent
cannot run it; the second needs no token and caches nothing, so an agent can.
`upkeep security:release` publishes the fix once the Security Team says go, and needs
you at a terminal too. See [Security issues](security-issues.md).

The skill tells an agent the same, and to hand you the command rather than fetch or
push itself. None of this is the real protection: the token that reaches the fork is.
Keep it out of reach of agents, and keep the `security` group out of the token upkeep
uses. See [GitLab token](gitlab-token.md#security-issues).

## Drafting a review

An agent can prepare a review of a merge request without posting anything: it writes
its comments in [self-review](https://github.com/e0ipso/self-review)'s format to
`<cockpit>/reviews/<module>/mr-<mr>.xml`, the path `upkeep mr:diff <module> <mr> --review`
opens. When you run that, self-review opens with the agent's comments in place, to keep,
change or delete, and finishing the review records the exact commits it was of. Then
`mr:comment` posts it, which is yours to run. See [Review a merge request](reviewing-an-mr.md).

A minimal draft:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<review xmlns="urn:self-review:v3" timestamp="2026-12-10T12:00:00Z">
  <file path="src/AliasCleaner.php" change-type="modified" viewed="false">
    <comment new-line-start="204" new-line-end="204" severity="minor" confidence="medium">
      <body>Is this regex safe for multibyte input?</body>
      <category>question</category>
    </comment>
  </file>
</review>
```

Line numbers count lines of the new file (`new-line-*`), or of the old file for a removed
line (`old-line-*`), as `upkeep mr:diff` shows them.

### A walkthrough guide

An agent can also write a walkthrough guide next to the draft, at
`<cockpit>/reviews/<module>/mr-<mr>.guide.xml`. self-review then opens in guided mode: the
changed files in named groups, in the order to read them, each with a one-line note on
its role in the change, and an overview before the first file. A Guided/Flat switch in
self-review goes back to the plain list at any time; it appears only when a guide was
found. Nothing is hidden either way.

Ask your agent for one ("review MR 191 on pathauto, with a walkthrough guide"). The
upkeep skill tells it where to write the guide and what goes in it; self-review's own
[`self-review-guide`](https://github.com/e0ipso/self-review/tree/main/.agents/skills/self-review-guide)
skill writes one too, given `--guide-output` and that path. self-review reads the guide
when it starts, so write it before running `--review`. An invalid guide is ignored, with
the reason in the terminal, and the review opens flat.

## Reading the output

Use `--json` and never parse the tables. See
[Structured output](../reference/json.md) for the envelope, the `warnings`
field — which means the lists are lower bounds — and the exit-code contract.

```bash
upkeep dashboard --json
upkeep mr:check pathauto 183 --version=12 --json
```
