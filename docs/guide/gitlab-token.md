# GitLab token

Reading git.drupalcode.org needs no credential. A token is for writing — merging, commenting and publishing.

## GitLab token (PAT)

**A token is for writing, not for looking.** `dashboard`, `mr:check` and `mr:review`
read git.drupalcode.org anonymously when none is configured — public projects
serve their merge requests, refs and forks without one — and say so once.
Merging, commenting (`mr:needs-work`) and `issue:publish` need a real credential and
refuse without it. Two things anonymous reading costs: a *private* project
answers with "not found" rather than "not allowed", because GitLab hides
existence, so a module you can see while signed in reads as missing; and rate
limits are tighter.

Upkeep talks to the Drupal.org GitLab instance (git.drupalcode.org) for MR
listings, pipeline status, and fast-lane merges.

**Getting a token:** sign in at
[git.drupalcode.org](https://git.drupalcode.org) (use your Drupal.org
account), then go to **User Settings → Personal access tokens** and create
one. If GitLab only offers you the fine-grained flow, the permissions Upkeep
needs are: **Repository: read**, **Merge requests: read and write**, **CI/CD:
read**. On the classic scope picker, the `api` scope covers all of it.

**Configuring it** — Upkeep resolves the token in this order:

1. the `UPKEEP_GITLAB_TOKEN` environment variable, if non-empty;
2. the file `~/.config/upkeep/drupal-pat` (or
   `$XDG_CONFIG_HOME/upkeep/drupal-pat`), content trimmed.

For the file route:

```bash
mkdir -p ~/.config/upkeep
touch ~/.config/upkeep/drupal-pat
chmod 600 ~/.config/upkeep/drupal-pat
```

then paste the token into that file (a single line). Upkeep never prints the
token.

**The drupalorg-cli commands use the same token.** `issue:fork`,
`issue:get-access`, the assign family and the label family run
[drupalorg-cli](./install.md#requirements), and upkeep hands it the token it
resolved above as `DRUPALORG_GITLAB_TOKEN`, in that one process's environment:
never on the command line, and scrubbed from anything it prints. Those commands
post a comment on the issue's GitLab work item, so the token has to be allowed
to do that; the classic `api` scope covers it. If upkeep resolves no token,
drupalorg-cli falls back to `glab`'s configured one for git.drupalcode.org.
`issue:setup-remote`, `issue:fork-checkout` and `mr:logs` need no token.

Verify connectivity (also useful any time you want a quick look at a
module's open MRs and head pipeline):

```bash
upkeep api:probe conditions_helper
```

## Security issues

If you maintain a module covered by the Security Team, you may be invited to
private security issues. Each is worked in a private fork in the `security`
group, and **a token with the classic `api` scope reaches every private fork you
are invited to** — as does any agent or script that reads it from the places
above.

The Security Team's advice, in
[Working safely in a private security fork](https://classic.drupal.org/drupal-security-team/working-safely-in-a-private-security-fork),
is to keep the `security` group out of your everyday token and to work each
security issue with a separate fine-grained token for that fork alone. For
upkeep that means:

- **Use a fine-grained token for upkeep**, limited to the groups or projects you
  maintain, and leave the `security` group out of it.
- **Never put a security fork's token where upkeep reads it** — not in
  `UPKEEP_GITLAB_TOKEN`, not in `drupal-pat`. Enter it only when git asks for it,
  in your own terminal.

`upkeep security:checkout` is built that way: git asks for the fork's token during the
clone, and nothing stores it. upkeep refuses its public commands inside a security
checkout. See [Security issues](security-issues.md).
