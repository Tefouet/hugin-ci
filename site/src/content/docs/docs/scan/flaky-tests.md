---
title: Flaky tests
description: How hugin-ci detects tests that both passed and failed on the same code.
---

hugin-ci marks a test as flaky when it has both passed and failed on the same code key. The code key matches when the project, language check, working-tree content and check configuration are the same.

## What records results

Pre-push, `verify` and scans with the `full` or `release` [profile](/hugin-ci/docs/scan/profiles/) record results. Skipped tests do not count.

## Flaky hints on push

If a test fails and its history shows both outcomes on a code key seen in the last 90 days, pre-push and `verify` show its failure and pass counts.

They record the current result before looking up those counts, so a failure can trigger the hint immediately after a pass.

**A flaky test never unblocks a push.**

## Where test results come from

| Language check | Source of test results |
|---|---|
| Go | `go test -json`. Packages replayed from the Go test cache do not count. |
| Python | hugin-ci reads the project's JUnit reports when pytest configures or disables JUnit output. Otherwise, pytest writes a temporary report with `--junitxml`. |
| Rust | hugin-ci reads individual test results from the output of `cargo test`. |
| Node or any `commands:` override | The project's test command writes a JUnit XML file during the run. |

### Jest

For Jest with `jest-junit` installed, merge these settings into `package.json` to write `reports/junit.xml`:

```json
{
  "scripts": {"test": "jest --reporters=default --reporters=jest-junit"},
  "jest-junit": {"outputDirectory": "reports"}
}
```

### Vitest

For Vitest, use this test script to write the same file:

```sh
vitest run --reporter=default --reporter=junit --outputFile.junit=reports/junit.xml
```

### Choosing the JUnit reports

By default, hugin-ci looks for these files, skipping `node_modules`:

- `junit.xml`
- `**/junit*.xml`
- `test-results/**/*.xml`

To choose specific reports, set `tests.junit` in `.hugin-ci.yml` to repository-relative paths or globs:

```yaml
tests:
  junit: [reports/junit.xml]
```

If two checks write JUnit reports to the same default paths, give each report a distinct path and list those paths in `tests.junit`.

## In the scan report

The scan's **Flaky tests** section lists named tests by failure count.

In `report.json`:

- `flaky` gives the test, check, failures, passes and last seen time. Counts cover only keys on which the test both passed and failed.
- `flaky_checks` lists checks with both outcomes on the same key when neither run supplied test names.
