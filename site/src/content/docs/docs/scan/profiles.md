---
title: Profiles
description: The quick, full and release scan profiles, and what each one runs.
---

Choose a profile with `hugin-ci scan --profile <name>`, or set the default with `scan.profile` (see [Scan configuration](/hugin-ci/docs/scan/configuration/)).

| Profile | Runs |
|---|---|
| `quick` (default) | The built-in analyzers, the analysis tools already installed (lizard, deadcode, knip, vulture), the existing coverage reports and the Git history. Never runs the project's commands. |
| `full` | `quick`, plus first every step of every language check of the pre-push (`commands` included) and actionlint when workflows exist. A failing step does not stop the others. Go tests write their coverage profile into a temp dir, and the scan reads it. |
| `release` | `full`, plus outdated dependencies through each ecosystem's own tool, when present. Each command is limited to 60 s. |

## Outdated dependencies in `release`

| Ecosystem | Command |
|---|---|
| npm | `npm outdated --json` |
| Go | `go list -m -u -json all` |
| Python | `pip list --outdated --format json` (inside the project venv when there is one) |
| Rust | `cargo outdated`, if installed |

## Network

Only `release` uses the network, for the outdated dependency commands. It prints `network: checking registries for newer versions` before anything else.

## What could not be measured

Anything that could not be measured is listed under "not run", with the reason and the fix. For example, "install lizard", or "no coverage report: run the tests or use `--profile full`".

A part that did not run never counts as a perfect sub-score.

In `quick`, a coverage report of any age is used, but a report older than the HEAD commit is flagged as stale.
