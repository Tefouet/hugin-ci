---
title: Quality gate
description: How the quality gate measures what a push changes and when it blocks.
---

Before each push, a quality gate measures **what the push changes**, not the whole project. It is the last check of `git push` and of `hugin-ci verify`.

Debt that already exists never blocks: a function that was already too complex and does not get worse passes, and so does a block that was already duplicated. To measure the whole project, use [`hugin-ci scan`](/hugin-ci/docs/scan/).

## Rules

| Rule | Blocks when | Default | Tool |
|---|---|---|---|
| Coverage | the changed lines are covered below the threshold | 80 % | See [Coverage reports](#coverage-reports) |
| Complexity | a function you touched exceeds the cyclomatic complexity | 12 | Go: built in. Other languages: [lizard](https://github.com/terryyin/lizard) |
| Duplication | a block of changed code duplicates another one | 50 tokens | built in |
| Dead code | a changed line falls on an unused item (Go: anywhere in the body of an unused function or method) | on | Go: `deadcode`. JS/TS: `knip`, as a dev dependency of the project. Python: `vulture` |
| Budgets | a file budget or the test time budget is exceeded | none | built in |

A failure shows `file:line`, the symbol, the measured value and the threshold, then how to fix it or run [`hugin-ci accept`](/hugin-ci/docs/quality-gate/accepting/).

To change the thresholds, see [Quality gate configuration](/hugin-ci/docs/quality-gate/configuration/).

## Coverage reports

- **Go:** built in. hugin-ci adds `-coverprofile` to `go test`, in a temporary directory outside the repository.
- **Other languages:** an existing report at one of these locations, or the files of `quality.coverage_reports`:
  - `coverage/lcov.info`
  - `lcov.info`
  - `coverage.xml`
  - `cobertura.xml`
  - `coverage/cobertura-coverage.xml`

A report older than the run, unreadable, or configured but absent is not used. Coverage is then *not run* with that report named, even when another report loaded.

## Dead code

- **Go:** a change anywhere inside an unused function or method counts, not only on its declaration line. `deadcode` reports only functions and methods: unused Go types, vars and consts are not checked.
- **Go libraries:** `deadcode` measures what is reachable from a `main` function, so it applies only to a module with a `package main` (a tracked, non-test file outside `testdata`). In a Go library, the gate notes that Go dead code is not measured. It neither shows it as *not run* nor asks for the tool.
- **JS/TS and Python:** items count on their declaration line only.

An item that became dead because its last caller was removed elsewhere is not detected, since the item itself did not change.

## New files with no test

A changed JS/TS or Python source file that no loaded coverage report mentions was never measured. Its lines that hold code count as uncovered rather than being ignored.

A file a report names without any instrumented line (type-only TypeScript, docstring-only Python) is known, not untested. `.d.ts` files never count.

The rule applies only when a report of that language loaded and every report loaded. If any report is unusable (stale, missing, unreadable), the rule is skipped and that report is named as *not run*.

It never applies to:

- Go: a Go profile already lists packages without tests at 0 %;
- test files: `*.test.*`, `*.spec.*`, `test_*.py`, `*_test.py`, or a `test`, `tests` or `__tests__` directory;
- paths matched by `quality.ignore`.

List in `quality.ignore` the files a coverage tool leaves out on purpose.

### Relative paths in reports

A relative path in a report (an lcov `SF:` path, or a Cobertura `<source>`) is looked for in the report's directory, then in each parent directory up to the repository root. The first one where the file exists wins; if none matches, the root is used.

For example, `web/coverage/lcov.info` written by Jest or Vitest run in `web/` contains `SF:src/a.js`. That line measures `web/src/a.js`.

## What "changed" means

The diff goes from a base to the **working tree**. The base is the first of:

1. **The sha the remote already has for the pushed branch**, when that commit exists locally and is an ancestor of `HEAD`. `hugin-ci verify` and `hugin-ci accept` push nothing, so they use its local copy: the remote-tracking branch `git push` would update (`@{push}`), else the upstream branch (`@{upstream}`) when it is an ancestor of `HEAD`. They then measure from the same base as the push (as of your last fetch).
2. **The merge-base of `HEAD` with `origin/HEAD`**, then `origin/main`, then `origin/master` (the first that exists). After a rebase and force-push, the old remote tip is not an ancestor of `HEAD`, so this fork point is used and main's commits are not counted as yours.
3. **The merge-base of `HEAD` with that remote sha**, when there is no `origin` ref to compare with.
4. **No base:** the absolute thresholds then apply to all the code.

On a push that creates the branch on the remote, as the first push to a new, empty repository, the gate is skipped instead ("nothing to compare with"), even with `strict: true`: the whole project is not what the push changes. Run `hugin-ci scan` to measure it.

### Which refs are checked

The gate applies only to the pushed ref that matches `HEAD`. Any other pushed ref prints "quality gate not run: branch not checked out" and is never blocked, even with `strict: true`.

### Ignored files

Files matching `quality.ignore` are left out. The default list is:

- `vendor/**`
- `node_modules/**`
- `**/testdata/**`
- `**/*.min.js`

## Optional tools

hugin-ci installs them only when asked. `hugin-ci doctor` suggests the tools that apply to the repository:

| Tool | Install command |
|---|---|
| lizard | `pipx install lizard` |
| deadcode | `go install golang.org/x/tools/cmd/deadcode@latest` (only for a Go module with a `package main`) |
| knip | `npm install --save-dev knip` |
| vulture | `pipx install vulture` |

`hugin-ci install --tools` installs the hooks, then lizard, deadcode and vulture if they are missing from `PATH`: with pipx, or uv when only uv is installed; deadcode only when Go is. knip belongs to each project: the command prints the line to add it with the project's package manager.

In the app, the Quality screen has an Install button next to each missing tool.

### Security tools

The security tools follow the same rules. `doctor` suggests those that apply:

- gosec for Go;
- bandit for Python;
- hadolint for a Dockerfile;
- zizmor for workflows;
- osv-scanner or Trivy for a lockfile.

`install --tools` installs them after the quality tools:

- gosec and osv-scanner with `go install`;
- bandit and semgrep with pipx or uv;
- Trivy, hadolint and zizmor with Homebrew. Without brew, it prints each tool's site.

Some of these tools can also be downloaded by hugin-ci itself. See [Downloaded tools](/hugin-ci/docs/downloaded-tools/).

## "Not run" and `strict`

A missing tool or report sets that measure to *not run*, with the reason shown. For example: no lizard for a Python file, no coverage report, a budget glob that matches nothing. It does not block, unless `strict: true`.

Violations always block.

If the gate itself fails (a broken exceptions file, git errors, or the `timeout` is reached), the push is blocked.
