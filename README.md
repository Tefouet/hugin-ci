# hugin-ci

*[Version française](README.fr.md)*

Local CI through global Git hooks. Install one binary, run one command, and
every commit and push in all your repositories is checked on your machine,
with no per-project setup and no wait for the remote CI.

- **Before each commit:** a secret scan (Gitleaks, built in) of the staged
  content.
- **Before each push:** GitHub Actions workflow lint (Actionlint, built in),
  then the checks of the languages it detects: Node, Rust, Go, Python.
- A local history with logs, a desktop notification with the result, and a
  cache that skips a tree that already passed.

macOS, Linux and Windows. A single static binary (no CGO, no runtime).

**hugin-ci never pushes, never commits and never rewrites history.** It only
lets through, or blocks, the `git commit` or `git push` you started yourself.
It never writes inside a project unless you run `hugin-ci install --repo`
there, and it sends nothing over the network.

## Install

Download the archive for your platform from the
[releases](https://github.com/Tefouet/hugin-ci/releases), put `hugin-ci` (or
`hugin-ci.exe`) on your `PATH`, then:

```sh
hugin-ci install
hugin-ci doctor
```

Or build it with Go 1.26 or later:

```sh
go install github.com/Tefouet/hugin-ci/cmd/hugin-ci@latest
```

`install` changes your **global** Git configuration only:

- **Git 2.54 or later:** it declares the config-based hooks
  `hook.hugin-ci-commit` (pre-commit) and `hook.hugin-ci-push` (pre-push).
  They run in addition to each repository's own hooks (Husky, Lefthook,
  pre-commit, `.git/hooks`), never instead of them.
- **Older Git:** it sets a global `core.hooksPath` to a directory managed by
  hugin-ci. Each script runs hugin-ci, then chains to the repository's own
  hook, if any. A repository that sets its own local `core.hooksPath` (Husky,
  for example) overrides the global one, so hugin-ci does not run there:
  `doctor` reports it. Upgrade Git, or run `hugin-ci install --repo` in that
  repository to add a hugin-ci line to its hooks.
- `--fallback` forces the `core.hooksPath` mode even on recent Git.

The hooks call the binary by the absolute path it was started from (a package
manager's symlink is kept, so upgrades keep working). If the binary moves, run
`hugin-ci install` again; `doctor` reports a missing binary.

## What runs when

| When | What | Blocks on |
|---|---|---|
| `git commit` | Gitleaks on the staged content (`.gitleaks.toml` and `.gitleaksignore` are honoured). Secrets are redacted in the output. | any secret found |
| `git push` | Actionlint on `.github/workflows`, if present | any workflow issue |
| | **Node** (`package.json`): script `ci:local` if present, else `lint`, `typecheck`, `test`, `build` (those that exist), with the package manager of `packageManager` or of the lockfile (npm, pnpm, yarn, bun) | a failing script |
| | **Rust** (`Cargo.toml`): `cargo test --workspace` | a failure |
| | **Go** (`go.mod`): `go vet ./...`, `go test ./...` | a failure |
| | **Python** (`pyproject.toml`, `requirements.txt`, `setup.py`): `ruff check .` when Ruff is configured, then `pytest` when tests exist (the project's `.venv` first, then `PATH`) | a failure |
| `hugin-ci verify` | The push checks on the current repository, without pushing | (exit code 1) |

Push checks run in parallel, with output grouped per check, and look at the
**working tree**: if tracked files have uncommitted changes, a warning says
so. Pushes that only delete branches, and pushes from bare repositories, are
not checked.

- **Missing tool** (no `cargo`, no `pytest`…): the check is shown as *not
  run*, with the reason. It does not block, unless `strict: true`.
- **Cache:** when the same working tree, configuration and hugin-ci version
  already passed every check, the push is let through at once ("already
  verified"). Only full passes are cached.
- **Notifications:** "Checks passed, push in progress" or "Checks failed,
  push blocked" after a push, "Secret detected, commit blocked" after a
  blocked commit. The success notification confirms the *checks*: a pre-push
  hook cannot know whether the server will accept the push.
- **Timeout:** each check is stopped after 15 minutes by default.
- **Ctrl-C** stops the running checks and blocks the push.

## Configuration

Everything works without configuration. An optional `.hugin-ci.yml` at the
root of a repository overrides a user file with the same keys
(`<config dir>/hugin-ci/config.yml`, where the config dir is
`~/Library/Application Support` on macOS, `%AppData%` on Windows and
`$XDG_CONFIG_HOME` or `~/.config` on Linux).

```yaml
lang: fr                # en or fr; default: the system language
notify: always          # always (default), failures or never
strict: false           # true: a missing tool blocks
timeout: 15m            # per-check timeout
push:
  mode: worktree        # the only mode for now
disable:                # checks to skip
  - actionlint          # gitleaks, actionlint, node, rust, go, python
commands:               # replace the detected commands of a language
  node:
    - npm run lint
    - npm test
```

`commands` applies only to a detected language, i.e. when its marker file
(`package.json`, `Cargo.toml`, `go.mod`, `pyproject.toml`…) exists.

## Bypass

A bypass is always explicit:

- `git commit --no-verify` / `git push --no-verify`: Git does not run any
  hook, so hugin-ci does not see it.
- `HUGIN_CI_SKIP=1 git push`: hugin-ci skips its checks for this command and
  records the skip in the history (status `skipped`) and in the run's log.

## History and logs

```sh
hugin-ci history            # the 20 most recent runs
hugin-ci history --limit 50
hugin-ci logs 3f2a9c        # the log of a run, by id or id prefix
```

The history (SQLite) and the logs live in the data directory:
`~/Library/Application Support/hugin-ci` on macOS, `%LOCALAPPDATA%\hugin-ci`
on Windows, `$XDG_DATA_HOME/hugin-ci` (default `~/.local/share/hugin-ci`) on
Linux. Files are private to the user. Each log keeps the first 1 MiB of
output; the history keeps the 300 most recent runs, for 90 days at most. If
the history cannot be written, the checks still run and only a warning is
printed.

## Commands

| Command | Role |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback]` | Install the hooks |
| `uninstall [--repo]` | Remove the hooks |
| `doctor` | Check Git, the installed hooks, `core.hooksPath` conflicts and the tools each language needs; say what to fix |
| `verify` | Run the push checks without pushing |
| `history [--limit N]`, `logs <id>` | Browse the history and a log |
| `version` | Print the version |

## Migrating from outils-ci

`hugin-ci install` detects the `hook.outils-ci-*` entries of the global Git
configuration. In a terminal it asks whether to replace them; otherwise,
choose with a flag:

- `--replace-legacy` removes the outils-ci hooks;
- `--keep-legacy` keeps both. The checks then run twice, and `doctor` says so.

The outils-ci history is not imported, and the outils-ci app gets no new data
once its hooks are replaced.

## Uninstall

```sh
hugin-ci uninstall          # global hooks; restores a previous core.hooksPath
hugin-ci uninstall --repo   # the hugin-ci lines added by install --repo
```

Then delete the binary and, if you want, the data directory.

## License

MIT, see [LICENSE](LICENSE).
