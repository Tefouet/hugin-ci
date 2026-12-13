<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/hugin-ci-logo-dark.svg">
  <img src="docs/brand/hugin-ci-logo.svg" alt="hugin-ci" width="320">
</picture>

# hugin-ci

*[Version française](README.fr.md)*

Website and documentation: <https://hugin-ci.huginmboa.com/>

Local CI through global Git hooks. Install one binary, run one command, and
every commit and push in all your repositories is checked on your machine,
with no per-project setup and no wait for the remote CI.

- **Before each commit:** a secret scan (Gitleaks, built in) of the staged
  content.
- **Before each push:** GitHub Actions workflow lint (Actionlint, built in),
  then the checks of the languages it detects: Node, Rust, Go, Python.
- **Quality gate** on push: coverage, complexity, duplication, dead code and
  budgets, measured on what the push changes. See [Quality gate](#quality-gate).
- A local history with logs, a desktop notification with the result, and a
  cache that skips a tree that already passed.

macOS, Linux and Windows. A single static binary (no CGO, no runtime).

**hugin-ci never pushes, never commits and never rewrites history.** It only
lets through, or blocks, the `git commit` or `git push` you started yourself.
It never writes inside a project unless you run `hugin-ci install --repo`
there, and it sends nothing over the network.

## Install

On macOS or Linux, the install script downloads the latest release, checks its
SHA-256 against `checksums.txt` and puts `hugin-ci` in `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.sh | sh
```

On Windows (PowerShell), it goes to `%LOCALAPPDATA%\Programs\hugin-ci`:

```powershell
irm https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.ps1 | iex
```

Neither script changes your Git configuration. You can also download the
archive for your platform from the
[releases](https://github.com/Tefouet/hugin-ci/releases) and put `hugin-ci` (or
`hugin-ci.exe`) on your `PATH` yourself. Then, however you installed it:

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
- **Failure summary:** when a check or a workflow fails, hugin-ci prints a
  "Why it failed:" block after the summary: the first error lines of each
  failed check, step or job (at most six lines), taken from the output. The
  notification adds the first of them to its message. The same summary shows
  in the desktop app (see [Desktop app](#desktop-app)). It is a pointer, not a
  replacement: the log stays complete, and `hugin-ci logs <id>` prints it.
- **Timeout:** each check is stopped after 15 minutes by default.
- **Ctrl-C** stops the running checks and blocks the push.

## Quality gate

Before each push, a quality gate measures **what the push changes**, not the
whole project. It is the last check of `git push` and of `hugin-ci verify`.
Debt that already exists never blocks: a function that was already too
complex and does not get worse passes, and so does a block that was already
duplicated.

| Rule | Blocks when | Default | Tool |
|---|---|---|---|
| Coverage | the changed lines are covered below the threshold | 80 % | Go: built in (hugin-ci adds `-coverprofile` to `go test`, in a temporary directory outside the repository). Other languages: an existing report, `coverage/lcov.info`, `lcov.info`, `coverage.xml`, `cobertura.xml` or `coverage/cobertura-coverage.xml`, or the files of `quality.coverage_reports`. A report older than the run, unreadable, or configured but absent is not used, and coverage is then *not run* with that report named, even when another report loaded. |
| Complexity | a function you touched exceeds the cyclomatic complexity | 12 | Go: built in. Other languages: [lizard](https://github.com/terryyin/lizard) |
| Duplication | a block of changed code duplicates another one | 50 tokens | built in |
| Dead code | a changed line falls on an unused item (Go: anywhere in the body of an unused function or method) | on | Go: `deadcode`. JS/TS: `knip`, as a dev dependency of the project. Python: `vulture` |
| Budgets | a file budget or the test time budget is exceeded | none | built in |

A failure shows `file:line`, the symbol, the measured value and the
threshold, then how to fix it or run `hugin-ci accept`.

**Dead code.** For Go, a change anywhere inside an unused function or method
counts, not only on its declaration line. `deadcode` reports only functions
and methods: unused Go types, vars and consts are not checked. It measures
what is reachable from a `main` function, so it applies only to a module with
a `package main` (a tracked, non-test file outside `testdata`); in a Go
library the gate notes that Go dead code is not measured, and neither shows
it as *not run* nor asks for the tool. JS/TS and Python items count on
their declaration line only. An item that became dead because its last caller
was removed elsewhere is not detected, since the item itself did not change.

**New files with no test.** A changed JS/TS or Python source file that no
loaded coverage report mentions was never measured, so its lines that hold
code count as uncovered rather than being ignored. A file a report names
without any instrumented line (type-only TypeScript, docstring-only Python)
is known, not untested, and `.d.ts` files never count. The rule applies only
when a report of that language loaded and every report loaded: if any report
is unusable (stale, missing, unreadable) it is skipped and that report is
named as *not run*. It never applies to Go (a Go profile already lists
packages without tests at 0 %), to test files (`*.test.*`, `*.spec.*`,
`test_*.py`, `*_test.py`, or a `test`, `tests` or `__tests__` directory) or to
paths matched by `quality.ignore`. List in `quality.ignore` the files a
coverage tool leaves out on purpose. A relative path in a report (an lcov
`SF:` path, or a Cobertura `<source>`) is looked for in the report's
directory, then in each parent directory up to the repository root, and the
first one where the file exists wins; if none matches, the root is used. So
`web/coverage/lcov.info` written by Jest or Vitest run in `web/` (`SF:src/a.js`)
measures `web/src/a.js`.

**What "changed" means.** The diff goes from a base to the **working tree**.
The base is the first of:

1. the sha the remote already has for the pushed branch, when that commit
   exists locally and is an ancestor of `HEAD`. `hugin-ci verify` and `hugin-ci accept` push nothing, so
   they use its local copy: the remote-tracking branch `git push` would
   update (`@{push}`), else the upstream branch (`@{upstream}`) when it is an
   ancestor of `HEAD`. They then measure from the same base as the push
   (as of your last fetch);
2. the merge-base of `HEAD` with `origin/HEAD`, then `origin/main`, then
   `origin/master` (the first that exists). After a rebase and force-push the
   old remote tip is not an ancestor of `HEAD`, so this fork point is used
   and main's commits are not counted as yours;
3. the merge-base of `HEAD` with that remote sha, when there is no `origin`
   ref to compare with;
4. no base: the absolute thresholds then apply to all the code. On a push
   that creates the branch on the remote, as the first push to a new, empty
   repository, the gate is skipped instead ("nothing to compare with"), even
   with `strict: true`: the whole project is not what the push changes. Run
   `hugin-ci scan` to measure it.

The gate applies only to the pushed ref that matches `HEAD`. Any other pushed
ref prints "quality gate not run: branch not checked out" and is never
blocked, even with `strict: true`. Files matching `quality.ignore` are left
out (default: `vendor/**`, `node_modules/**`, `**/testdata/**`,
`**/*.min.js`).

**Optional tools.** hugin-ci installs them only when asked. `hugin-ci doctor`
suggests the tools that apply to the repository: `pipx install lizard`,
`go install golang.org/x/tools/cmd/deadcode@latest` (only for a Go module with
a `package main`),
`npm install --save-dev knip`, `pipx install vulture`.
`hugin-ci install --tools` installs the hooks, then lizard, deadcode and
vulture if they are missing from PATH (with pipx, or uv when only uv is
installed; deadcode only when Go is). knip belongs to each project: the
command prints the line to add it with the project's package manager. In the
app, the Quality screen has an Install button next to each missing tool.
The security tools follow the same rules: `doctor` suggests those that apply
(gosec for Go, bandit for Python, hadolint for a Dockerfile, zizmor for
workflows, osv-scanner or Trivy for a lockfile), and `install --tools`
installs them after the quality tools: gosec and osv-scanner with
`go install`, bandit and semgrep with pipx or uv, Trivy, hadolint and zizmor
with Homebrew (without brew, it prints each tool's site).

**"Not run" and `strict`.** A missing tool or report (no lizard for a Python
file, no coverage report, a budget glob that matches nothing) sets that
measure to *not run*, with the reason shown. It does not block, unless
`strict: true`. Violations always block. If the gate itself fails (a broken
exceptions file, git errors, or the `timeout` is reached), the push is
blocked.

### Accepting a degradation

When a degradation is deliberate, record it:

```sh
hugin-ci accept
git add .hugin-ci/accepted.json
git commit -m "accept complexity of Classify"
```

`accept` runs the checks and writes `.hugin-ci/accepted.json`; **commit it
yourself**, hugin-ci never commits. Each entry holds a rule, a key and the
accepted value:

- complexity and dead code: `file#symbol`;
- duplication: the fingerprint of the block;
- coverage and budgets: the pushed content (a hash of the tree without
  `accepted.json`), so the exception holds for that exact content only.

An exception stops applying as soon as the measured value gets worse than the
accepted one (except test time, which has a 10 % margin: see below). `accept` removes entries that no longer apply, but keeps those
of a rule this machine could not measure (a missing tool). It refuses to
write when another check fails.

The test-time budget has a 10 % margin: a test time up to 10 % above the
accepted value stays waived, so normal timing jitter does not block the push
again.

### Configuration

```yaml
quality:
  coverage: 80          # % of changed lines; 0 turns the rule off
  complexity: 12        # 0 turns the rule off
  duplication: 50       # minimum block size in tokens; 0 turns the rule off
  deadcode: true        # false turns the rule off
  coverage_reports:     # repo-relative paths; default: the usual locations
    - build/reports/lcov.info
  ignore:               # globs left out of the gate (replaces the default list)
    - generated/**
budgets:
  tests: 5m             # total duration of the language checks
  files:                # summed size of the files matching a glob
    - path: dist/*.js
      max: 500KB        # an integer, optionally followed by B, KB or MB
```

`disable: [quality]` turns the whole gate off, and `HUGIN_CI_SKIP=1` skips it
with the other checks (see Bypass).

## Scan

```sh
hugin-ci scan                     # quick profile, report in the data directory
hugin-ci scan --profile full      # also run the project's own checks
hugin-ci scan --out ~/hugin-report --open   # report outside the repository, then open it
```

The push gate looks only at changed lines. `hugin-ci scan` is the other half:
an on-demand view of the whole project (tracked files, minus
`quality.ignore`), the riskiest files first, with a 0–100 score and its trend.

**It never blocks.** It is never called from a hook, and what it finds never
changes its exit code: it exits 0, or 1 only when hugin-ci itself fails (an
unknown profile, not a Git repository, an invalid configuration, reports that
cannot be written). It writes nothing inside the repository, apart from what
the project's own commands write in `full` and `release`.

### Profiles

| Profile | Runs |
|---|---|
| `quick` (default) | The built-in analyzers, the analysis tools already installed (lizard, deadcode, knip, vulture), the existing coverage reports and the Git history. Never runs the project's commands. |
| `full` | `quick`, plus first every step of every language check of the pre-push (`commands` included) and actionlint when workflows exist. A failing step does not stop the others. Go tests write their coverage profile into a temp dir, and the scan reads it. |
| `release` | `full`, plus outdated dependencies through each ecosystem's own tool, when present: `npm outdated --json`, `go list -m -u -json all`, `pip list --outdated --format json` (inside the project venv when there is one), `cargo outdated` if installed. Each command is limited to 60 s. |

**Network.** Only `release` uses the network, for the outdated dependency
commands. It prints `network: checking registries for newer versions` before
anything else.

Anything that could not be measured is listed under "not run", with the reason
and the fix (for example "install lizard", or "no coverage report: run the
tests or use `--profile full`"). A part that did not run never counts as a
perfect sub-score. In `quick`, a coverage report of any age is used, but a
report older than the HEAD commit is flagged as stale.

### Terminal summary and reports

The summary gives the score and its trend, the 5 top hotspots, one count per
section (complexity, duplication, dead code, coverage, TODO/FIXME, flaky tests, plus the
project checks and outdated dependencies when they ran), the "not run" lines,
the stale coverage reports and the report path. `--open` opens the HTML
report with `open` (macOS), `xdg-open` (Linux) or
`rundll32 url.dll,FileProtocolHandler` (Windows); if that fails, only a hint
is printed.

The reports go to
`<data dir>/scans/<project id>/<UTC timestamp>-<profile>.html` and `.json`,
with a copy in `latest.html` and `latest.json`. The project id is the folder
name plus 8 hex characters of a hash of the repository path, so two clones
never share a trend. The files are private to the user. The history keeps the
last 100 scans per project; pruning also deletes their files, except
`latest.*`.

With `--out DIR`, the scan writes `DIR/report.html` and `DIR/report.json`
instead. Choose a `DIR` outside the repository: hugin-ci writes wherever
`--out` points. It is still recorded for the trend, without file paths, and no
`latest.*` is written. If the history is unavailable, the scan still runs and
says "no trend".

The HTML report is a single file with inline CSS, readable without
JavaScript, in the configured language. The JSON has a `schema: 1` field.

### Hotspots

A hotspot is a source file that is both complex and often changed: its value
is `changes × complexity`, where changes is the number of commits that touched
the file in the period (6 months by default, renames followed, merges skipped)
and complexity is the sum of its function complexities (1 for a measured file
with no function). Files with no commit in the period, and files whose
language could not be measured, are not hotspots. The report lists the top
10. Hotspots are a guide to where to work: they do not enter the score.

### Flaky tests

hugin-ci marks a test as flaky when it has both passed and failed on the same
code key. This means the project, language check, working-tree content and
check configuration match. Pre-push, `verify` and scans with the `full` or `release`
profile record results. Skipped tests do not count.

If a test fails and its history shows both outcomes on a code key seen in
the last 90 days, pre-push and `verify` show its failure and pass counts.
They record the current result before looking up those counts, so a failure
can trigger the hint immediately after a pass. **A flaky test never unblocks a push.**

| Language check | Source of test results |
|---|---|
| Go | `go test -json`. Packages replayed from the Go test cache do not count. |
| Python | hugin-ci reads the project's JUnit reports when pytest configures or disables JUnit output. Otherwise, pytest writes a temporary report with `--junitxml`. |
| Rust | hugin-ci reads individual test results from the output of `cargo test`. |
| Node or any `commands:` override | The project's test command writes a JUnit XML file during the run. |

For Jest with `jest-junit` installed, merge these settings into `package.json`
to write `reports/junit.xml`.

```json
{
  "scripts": {"test": "jest --reporters=default --reporters=jest-junit"},
  "jest-junit": {"outputDirectory": "reports"}
}
```

For Vitest, use this test script to write the same file.

```sh
vitest run --reporter=default --reporter=junit --outputFile.junit=reports/junit.xml
```

By default, hugin-ci looks for `junit.xml`, `**/junit*.xml` and
`test-results/**/*.xml`, skipping `node_modules`. To choose specific
reports, set `tests.junit` in `.hugin-ci.yml` to repository-relative paths or globs.
If two checks write JUnit reports to the same default paths, give each report a distinct path and list those paths in `tests.junit`.

```yaml
tests:
  junit: [reports/junit.xml]
```

The scan's **Flaky tests** section lists named tests by failure count.
In `report.json`, `flaky` gives the test, check, failures, passes and last
seen time. Counts cover only keys on which the test both passed and failed.
`flaky_checks` lists checks with both outcomes on the same key when neither
run supplied test names.

### Score

The score is a weighted average of sub-scores, each from 0 to 100:

| Part | Weight | Sub-score |
|---|---|---|
| Coverage | 30 | global line coverage, in % |
| Complexity | 20 | % of functions at or below `quality.complexity` |
| Duplication | 15 | `100 − 5 × duplicated-lines %`, not below 0 |
| Dead code | 10 | `100 − 10 × unused items per 1,000 code lines`, not below 0 |
| Project checks | 15 | % of steps that pass (`full` and `release` only) |
| TODO/FIXME | 10 | `100 − 10 × markers per 1,000 code lines`, not below 0 |

A part that did not run is left out, and the other weights are scaled up to
100. A part measured for some languages only counts at its value over what
was measured, and the report says so. The trend compares with the previous
scan of the same project and profile, and only when the same parts and
languages counted; otherwise the report says what changed (for example
"complexity: js now measured"). With nothing measured, there is no score.

### Configuration

```yaml
scan:
  period: 6mo           # hotspot history window: Nd, Nw, Nmo or Ny
  hotspots: 10          # how many hotspots the report lists
  profile: quick        # default profile: quick, full or release
```

The `quality.*` thresholds and `quality.ignore` apply to `scan` as they do to
the gate. `quality.complexity: 0`, `quality.duplication: 0` or
`quality.deadcode: false` leaves that part out. With `quality.complexity: 0`
no function is listed as too complex and "not run" says so; hotspots still
use the measured complexity.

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
  - actionlint          # gitleaks, actionlint, node, rust, go, python, quality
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

## Commands approval

A push runs what the repository defines: its `package.json` scripts, the
`commands:` of `.hugin-ci.yml`, its tests. On a repository you just cloned,
that is code you never read. hugin-ci remembers the commands you approved for
each project (in its data directory, never in the repository) and says when
they change. Set the mode in your user `config.yml`:

```yaml
hooks:
  trust: warn   # warn (default) | ask | off
```

- `warn`: before the checks, hugin-ci prints the commands that are new or
  changed, then approves them. Nothing blocks.
- `ask`: a push whose commands are new or changed is blocked with the list.
  Approve them with `hugin-ci trust` in the project, or with the button of
  the blocked run in the app. `verify` never blocks: you started it.
- `off`: no check.

`hugin-ci trust --list` shows the approved projects, `--forget <path>`
removes one. A repository's `.hugin-ci.yml` cannot change this setting.

Run logs never hold secrets in clear: the values of environment variables
named like `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*API_KEY*` or `*AUTH*`
become `REDACTED(<NAME>)`, and what Gitleaks recognises becomes `REDACTED`,
in the terminal, the history, act's steps and the app. `HUGIN_CI_NO_REDACT=1`
turns this off for one run, which the log then says.

## Run a workflow locally

From the repository, pass the filename from `.github/workflows/` and an optional event.

```sh
hugin-ci act ci.yml
hugin-ci act ci.yml --event pull_request
hugin-ci act ci.yml --job build
```

The default event is `push`. You can also select `pull_request` or `workflow_dispatch`.
`--job <id>` runs one job of the file. act also runs the jobs it needs, so
`--job deploy` runs `deploy` and everything `deploy` needs, directly or not;
the log says which jobs that adds. The jobs left out are recorded as skipped,
and the run's state follows the jobs that ran. `<id>` is a job ID of that file
(not of a workflow it calls); an unknown one is refused with the list of IDs.

The command uses the project's `.actrc` and needs `act` on PATH and a running Docker engine.
Without any actrc, hugin-ci gives act the `catthehacker/ubuntu` runner images
pinned by digest (`ubuntu-latest=catthehacker/ubuntu@sha256:…`): a job always
runs in the image hugin-ci was released with, and a tag moved on Docker Hub
changes nothing. An actrc keeps your own images; `hugin-ci doctor` says which
applies.
If either prerequisite is missing, the run exits with code 2 and records the reason for each job.

### Package cache

In Docker, act copies the project without its git-ignored folders
(`node_modules`, `.venv`…), so the workflow's install step downloaded every
dependency again on each run. hugin-ci mounts a Docker volume,
`hugin-ci-packages`, in the job containers and points npm, pnpm, Yarn, Go and
pip at it (`npm_config_cache`, `npm_config_store_dir`, `YARN_CACHE_FOLDER`,
`GOMODCACHE`, `GOCACHE`, `PIP_CACHE_DIR`). The first run fills it, the next
ones install from it, with or without `actions/cache` (npm, pnpm, Yarn and Go
also without network once filled; pip still needs the index). It holds Linux
builds inside Docker: nothing is written in the project. Rust and
`--runner host` are not covered, and a run with a job that has its own
`container:` gets no cache. A variable the workflow sets in `env:` keeps its
value; an actrc that sets `--container-options`, or a `runner-*` image (not
root), turns the cache off.
`act: { package_cache: false }` in either configuration file turns it off.
`hugin-ci act --purge-cache`, or **Purge package cache** in the app's
Workflows screen (or **Storage**, which also purges the history, the result
cache and the runner images), empties it; a purge is refused while a running job uses it.

### Without network

`hugin-ci act ci.yml --offline`, or `act: { network: none }` in
`.hugin-ci.yml` or your user `config.yml`, runs the job containers with
`act --network none`: a step cannot download a dependency nor send anything
out (npm, pnpm, Yarn and Go dependencies already in the package cache still
install). Either file can turn the cut-off on; neither can turn it back off. The
app has the same switch per project in Workflows. The log's first line says
the network is cut, and a job that fails on a DNS or connection error gets a
hint saying so.

What the cut-off does not cover:

- act itself still uses the network on this machine: it pulls the images
  (once, then the pinned digest is cached) and clones the actions it has not
  cached yet (`--action-offline-mode` reuses the cached ones).
- A job with `services:` runs on a network act creates for it, and
  `container: options:` can name a network of its own: the cut-off cannot
  remove either, so a run that selects such a job is refused with the job's
  name.
- The Docker socket is mounted in the job container, as act always does: a
  step that talks to Docker can still start a container with network.
- `--runner host` has no container to isolate: the run is refused with the
  reason, rather than run with network.

Follow jobs with `hugin-ci watch` and read their output with `hugin-ci logs <id>`.
A job with no reported result is recorded as not run, even if the workflow exits successfully.
A failed matrix variant fails the job. A failed or canceled workflow exits with code 1.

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

## Live view

`hugin-ci watch` refreshes the terminal every half second. It shows the
project, branch, kind and elapsed time of each running check suite, the
state and timing of each check, and the five most recently finished or
interrupted runs. The view omits unfinished runs older than 24 hours.
When output goes to a pipe or file, watch appends a
timestamped line for each observed run or check transition. Press Ctrl-C
to stop.

- `--project <text>` keeps projects whose names contain the text, ignoring case.
- `--once` prints one snapshot and exits, including when output is redirected.
- `--log [<id prefix>]` streams one run's log from the beginning. Without a
  prefix, it follows the newest matching active run, then falls back to the
  most recent run. If there is no match yet, it waits for one to start.
  Each check's output appears when that check ends. The command prints the
  result and returns the run's exit code, or 0 for a skipped or interrupted
  run. An unknown or ambiguous prefix or a removed log gives exit code 1.
  Use `--log` and `--once` separately.

## Interactive screen

Run `hugin-ci` with no arguments in a terminal (or `hugin-ci ui`) to open a keyboard screen with five tabs:

- **Home**: the logo raven and the project's latest runs.
- **Verify**: Enter runs `hugin-ci verify`; the checks and the output follow live, then *Why it failed* lists the failing lines.
- **Workflows**: the files of `.github/workflows`; Enter unfolds a file and runs one job (with the jobs it needs), `x` runs the whole file, `e` changes the event, `r` switches between Docker and the host.
- **History**: the latest runs; `/` filters by project or branch, `f` shows all, failed or passed runs, Enter opens a run and its failure summary, `l` its log.
- **Live**: the `hugin-ci watch` screen.

Keys: `←`/`→`, `Tab` or `1`–`5` change tab, `?` shows the keys, `q` quits (it asks before stopping a run). The raven shows the state: it blinks when idle, stands up on the beat while a run goes and hops when it passed; when a run fails it turns red and the middle step of its pipeline goes out. The small raven at the top of the other tabs only changes colour and blinks. `a` or `HUGIN_CI_NO_ANIM=1` stops the animation; `NO_COLOR` removes the colours. Outside a terminal or when `CI` is set, `hugin-ci` prints the help, as before.

## Desktop app

Live shows the checks in progress and the five most recent results. In History,
filter by result or search by project or branch, then select a run to follow
its log. In Projects, add a repository folder and choose **Run check** to start
`hugin-ci verify`. The app can stop only checks it started. The Stop action is
currently unavailable on Windows.

In **Workflows**, select a file to see its job dependencies and the problems
reported by Actionlint. Select a job for its steps and diagnostics. To run the
workflow locally, choose an event and select **Run with act**. This requires
`act` on your `PATH` and a running Docker engine. **Run this job** runs the
selected job and the jobs it needs, like `--job`; once a job has run, **Run
this job again** repeats it.

When a run fails, History and the Workflows card show a **Why it failed**
block above the log: the error lines, each with its source file when it is
inside the project (**Open**) and a **Copy** button. A failed step is titled
job · step, and selecting it opens that step. The full log stays below.

In **Quality**, the chart shows the last 100 scans, with a line for each
profile. Gaps mark missing scores or changes in the measured parts or languages.
Below the chart, inspect the latest scan’s score breakdown and TODO/FIXME count.
Choose **Open report** to read its HTML report when available, or **Run scan**
to start a scan with the project’s configured profile.

The app stores repository roots in the `projects` array of `desktop.json` in
the data directory. Set the optional `cli` field to an absolute path to the
`hugin-ci` executable to override lookup on `PATH`.

With Go, npm and the Wails v3.0.0 CLI installed, build from the repository root:

```sh
cd desktop
wails3 build
```

On macOS the executable is `desktop/bin/hugin-ci-desktop`. Only the macOS build has
been verified.

## Commands

| Command | Role |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback] [--tools]` | Install the hooks; `--tools` also installs the missing quality and security tools |
| `uninstall [--repo]` | Remove the hooks |
| `doctor` | Check Git, the installed hooks, `core.hooksPath` conflicts, the tools each language needs and the optional quality tools; say what to fix |
| `act <file> [--event EVENT] [--job ID] [--runner docker\|host] [--offline]` | Run a local workflow, or one job and the jobs it needs, and record its jobs |
| `act --purge-cache` | Empty the package cache of the workflow runs |
| `storage`, `storage purge <item>` | Show what hugin-ci and act keep between runs; purge `workflows`, `history`, `results` or `images` |
| `verify` | Run the push checks, quality gate included, without pushing |
| `accept` | Record the current quality degradations in `.hugin-ci/accepted.json` (you commit it) |
| `scan [--profile quick\|full\|release] [--out DIR] [--open]` | Analyse the whole project and write a quality report; never blocks |
| `history [--limit N] [--json]`, `logs <id>` | Browse the history and a log; `--json` adds what each run ran: commit, changed tree, tool versions, act images |
| `watch [--project <text>] [--once] [--log [<id>]]` | Watch local runs and checks or follow a log |
| `ui` | Open the interactive screen (also `hugin-ci` alone in a terminal) |
| `trust [--list] [--forget PATH]` | Approve the commands this repository makes the hooks run |
| `version` | Print the version |

## Migrating from outils-ci

`hugin-ci install` detects the `hook.outils-ci-*` entries of the global Git
configuration. In a terminal it asks whether to replace them; otherwise,
choose with a flag:

- `--replace-legacy` removes the outils-ci hooks;
- `--keep-legacy` keeps both. The checks then run twice, and `doctor` says so.

The outils-ci history is not imported, and the outils-ci app gets no new data
once its hooks are replaced.

## Verify a release

Each release is signed and attested. From a directory holding the archive,
`checksums.txt` and `checksums.txt.sigstore.json`:

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/Tefouet/hugin-ci/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
gh attestation verify <archive> --repo Tefouet/hugin-ci
```

The first command checks that the checksums were signed by this repository's
release workflow, the second that your archive matches them, the third the
build provenance. On macOS, replace the second command with
`shasum -a 256 --ignore-missing -c checksums.txt`. Each archive also comes with
an SBOM (`*.sbom.json`, CycloneDX JSON).

## Downloaded tools

Some checks use external tools (OSV-Scanner, gosec, Trivy, Hadolint). When one
is missing from the project and from your `PATH`, hugin-ci can download the
pinned version from the tool's GitHub releases. The SHA-256 of the binary is
checked on every run, and the tools are kept in the data directory, under
`tools/`. Hooks never download. If a tool cannot be fetched, the check is
reported as not run.

Turn downloads off with `tools.download: false` in your user configuration,
`security.offline`, or `hugin-ci scan --no-download`. `hugin-ci install --tools`
fetches them ahead of time, and `hugin-ci doctor --verbose` shows the source,
license, SHA-256 and URL of each one. zizmor is not downloaded, because its
releases publish no checksums: install it with Homebrew.

## Uninstall

```sh
hugin-ci uninstall          # global hooks; restores a previous core.hooksPath
hugin-ci uninstall --repo   # the hugin-ci lines added by install --repo
```

Then delete the binary and, if you want, the data directory.

## License

MIT, see [LICENSE](LICENSE).
