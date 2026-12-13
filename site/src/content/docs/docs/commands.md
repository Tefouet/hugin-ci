---
title: Commands
description: Every hugin-ci command and its options.
---

| Command | Role |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback] [--tools]` | Install the hooks; `--tools` also installs the missing quality and security tools. See [Install](/docs/install/). |
| `uninstall [--repo]` | Remove the hooks. See [Uninstall](/docs/uninstall/). |
| `doctor` | Check Git, the installed hooks, `core.hooksPath` conflicts, the tools each language needs and the optional quality tools; say what to fix. |
| `act <file> [--event EVENT] [--job ID] [--runner docker\|host] [--offline]` | Run a local workflow, or one job and the jobs it needs, and record its jobs. See [Run a workflow locally](/docs/run-workflows-locally/). |
| `act --purge-cache` | Empty the [package cache](/docs/run-workflows-locally/#package-cache) of the workflow runs. |
| `storage`, `storage purge <item>` | Show what hugin-ci and act keep between runs, and purge one item: `workflows`, `history`, `results` or `images`. See [the app's Storage screen](/docs/desktop-app/#storage). |
| `verify` | Run the push checks, quality gate included, without pushing. |
| `accept` | Record the current quality degradations in `.hugin-ci/accepted.json` (you commit it). See [Accepting a degradation](/docs/quality-gate/accepting/). |
| `scan [--profile quick\|full\|release] [--out DIR] [--open]` | Analyse the whole project and write a quality report; never blocks. See [Scan](/docs/scan/). |
| `history [--limit N] [--json]`, `logs <id>` | Browse the history and a log; `--json` adds what each run ran: commit, changed tree, tool versions, act images. See [History and logs](/docs/history-and-logs/). |
| `watch [--project <text>] [--once] [--log [<id>]]` | Watch local runs and checks or follow a log. See [Live view](/docs/live-view/). |
| `ui` | Open the [interactive screen](/docs/interactive-screen/) (also `hugin-ci` alone in a terminal). |
| `trust [--list] [--forget PATH]` | Approve the commands this repository makes the hooks run. See [Commands approval](/docs/commands-approval/). |
| `version` | Print the version. |

`doctor --verbose` and `scan --no-download` are described in [Downloaded tools](/docs/downloaded-tools/).
