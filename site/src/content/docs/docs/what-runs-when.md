---
title: What runs when
description: The checks hugin-ci runs before each commit and each push, and what blocks them.
---

## Checks per Git command

| When | What | Blocks on |
|---|---|---|
| `git commit` | Gitleaks on the staged content (`.gitleaks.toml` and `.gitleaksignore` are honoured). Secrets are redacted in the output. | any secret found |
| `git push` | Actionlint on `.github/workflows`, if present | any workflow issue |
| | **Node** (`package.json`): script `ci:local` if present, else `lint`, `typecheck`, `test`, `build` (those that exist), with the package manager of `packageManager` or of the lockfile (npm, pnpm, yarn, bun) | a failing script |
| | **Rust** (`Cargo.toml`): `cargo test --workspace` | a failure |
| | **Go** (`go.mod`): `go vet ./...`, `go test ./...` | a failure |
| | **Python** (`pyproject.toml`, `requirements.txt`, `setup.py`): `ruff check .` when Ruff is configured, then `pytest` when tests exist (the project's `.venv` first, then `PATH`) | a failure |
| `hugin-ci verify` | The push checks on the current repository, without pushing | (exit code 1) |

The push also runs the [quality gate](/hugin-ci/docs/quality-gate/) as its last check.

## How push checks run

Push checks run in parallel, with output grouped per check. They look at the **working tree**: if tracked files have uncommitted changes, a warning says so.

Pushes that only delete branches, and pushes from bare repositories, are not checked.

## Missing tools

When a tool is missing (no `cargo`, no `pytest`…), the check is shown as *not run*, with the reason. It does not block, unless `strict: true` (see [Configuration](/hugin-ci/docs/configuration/)).

## Cache

When the same working tree, configuration and hugin-ci version already passed every check, the push is let through at once ("already verified"). Only full passes are cached.

## Notifications

| Event | Notification |
|---|---|
| Push, checks passed | "Checks passed, push in progress" |
| Push, checks failed | "Checks failed, push blocked" |
| Commit blocked | "Secret detected, commit blocked" |

The success notification confirms the *checks*: a pre-push hook cannot know whether the server will accept the push.

## Failure summary

When a check or a workflow fails, hugin-ci prints a "Why it failed:" block after the summary: the first error lines of each failed check, step or job (at most six lines), taken from the output. The notification adds the first of them to its message. The same summary shows in the [desktop app](/hugin-ci/docs/desktop-app/).

It is a pointer, not a replacement: the log stays complete, and `hugin-ci logs <id>` prints it.

## Timeout and interruption

- **Timeout:** each check is stopped after 15 minutes by default (`timeout` in the [configuration](/hugin-ci/docs/configuration/)).
- **Ctrl-C** stops the running checks and blocks the push.
