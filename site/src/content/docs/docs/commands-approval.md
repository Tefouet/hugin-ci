---
title: Commands approval
description: How hugin-ci tracks the commands a repository makes the hooks run, and how it redacts secrets in logs.
---

A push runs what the repository defines: its `package.json` scripts, the `commands:` of `.hugin-ci.yml`, its tests. On a repository you just cloned, that is code you never read.

hugin-ci remembers the commands you approved for each project, in its data directory, never in the repository. It says when they change.

## Set the mode

Set the mode in your user `config.yml`:

```yaml
hooks:
  trust: warn   # warn (default) | ask | off
```

A repository's `.hugin-ci.yml` cannot change this setting.

| Mode | Behaviour |
|---|---|
| `warn` (default) | Before the checks, hugin-ci prints the commands that are new or changed, then approves them. Nothing blocks. |
| `ask` | A push whose commands are new or changed is blocked with the list. Approve them with `hugin-ci trust` in the project, or with the button of the blocked run in the app. `verify` never blocks: you started it. |
| `off` | No check. |

## Manage approvals

```sh
hugin-ci trust                  # approve the current commands of this project
hugin-ci trust --list           # show the approved projects
hugin-ci trust --forget <path>  # remove one
```

## Secrets in logs

Run logs never hold secrets in clear, in the terminal, the history, act's steps and the app:

- the values of environment variables named like `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*API_KEY*` or `*AUTH*` become `REDACTED(<NAME>)`;
- what Gitleaks recognises becomes `REDACTED`.

`HUGIN_CI_NO_REDACT=1` turns this off for one run, which the log then says.
