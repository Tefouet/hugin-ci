---
title: Configuration
description: The .hugin-ci.yml and user configuration files, and their general keys.
---

Everything works without configuration.

## Where the files live

- **User file:** `<config dir>/hugin-ci/config.yml`.
- **Repository file:** an optional `.hugin-ci.yml` at the root of a repository. It overrides the user file for the same keys.

| OS | Config dir |
|---|---|
| macOS | `~/Library/Application Support` |
| Windows | `%AppData%` |
| Linux | `$XDG_CONFIG_HOME` or `~/.config` |

`hooks.trust` is set in the user file: a repository's `.hugin-ci.yml` cannot change it (see [Commands approval](/hugin-ci/docs/commands-approval/)).

## General keys

```yaml
lang: fr                # en or fr; default: the system language
notify: always          # always (default), failures or never
strict: false           # true: a missing tool blocks
timeout: 15m            # per-check timeout
push:
  mode: worktree        # the only mode for now
disable:                # checks to skip
  - actionlint          # gitleaks, actionlint, node, rust, go, python, quality
commands:               # replace the detected commands of a language
  node:
    - npm run lint
    - npm test
```

| Key | Values | Default |
|---|---|---|
| `lang` | `en` or `fr` | the system language |
| `notify` | `always`, `failures` or `never` | `always` |
| `strict` | `true`: a missing tool blocks | `false` |
| `timeout` | Per-check timeout | `15m` |
| `push.mode` | `worktree`, the only mode for now | `worktree` |
| `disable` | Checks to skip: `gitleaks`, `actionlint`, `node`, `rust`, `go`, `python`, `quality` | none |
| `commands` | Replace the detected commands of a language | the detected commands |

`commands` applies only to a detected language, that is, when its marker file (`package.json`, `Cargo.toml`, `go.mod`, `pyproject.toml`…) exists.

## Other keys

| Keys | Page |
|---|---|
| `quality.*`, `budgets.*` | [Quality gate configuration](/hugin-ci/docs/quality-gate/configuration/) |
| `scan.*` | [Scan configuration](/hugin-ci/docs/scan/configuration/) |
| `tests.junit` | [Flaky tests](/hugin-ci/docs/scan/flaky-tests/#choosing-the-junit-reports) |
| `hooks.trust` (user file only) | [Commands approval](/hugin-ci/docs/commands-approval/) |
| `act.network` | [Run a workflow locally](/hugin-ci/docs/run-workflows-locally/#without-network) |
| `tools.download`, `security.offline` | [Downloaded tools](/hugin-ci/docs/downloaded-tools/) |
