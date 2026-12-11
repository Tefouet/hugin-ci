---
title: Quality gate configuration
description: The thresholds, coverage reports, ignored paths and budgets of the quality gate.
---

Set these keys in `.hugin-ci.yml` or in your user configuration. See [Configuration](/hugin-ci/docs/configuration/) for where each file lives.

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

## Keys

| Key | Meaning | Default |
|---|---|---|
| `quality.coverage` | Minimum % of changed lines covered; `0` turns the rule off | `80` |
| `quality.complexity` | Maximum cyclomatic complexity of a touched function; `0` turns the rule off | `12` |
| `quality.duplication` | Minimum duplicated block size, in tokens; `0` turns the rule off | `50` |
| `quality.deadcode` | `false` turns the rule off | `true` |
| `quality.coverage_reports` | Repo-relative paths of the coverage reports | the [usual locations](/hugin-ci/docs/quality-gate/#coverage-reports) |
| `quality.ignore` | Globs left out of the gate. Replaces the default list | `vendor/**`, `node_modules/**`, `**/testdata/**`, `**/*.min.js` |
| `budgets.tests` | Budget for the total duration of the language checks | none |
| `budgets.files` | Budgets on the summed size of the files matching a glob (`path`). `max` is an integer, optionally followed by `B`, `KB` or `MB` | none |

Because `quality.ignore` replaces the default list, add back the default globs you still want left out.

The `quality.*` thresholds and `quality.ignore` also apply to [`hugin-ci scan`](/hugin-ci/docs/scan/configuration/).

## Turn the gate off

- `disable: [quality]` turns the whole gate off.
- `HUGIN_CI_SKIP=1` skips it with the other checks (see [Bypass](/hugin-ci/docs/bypass/)).
