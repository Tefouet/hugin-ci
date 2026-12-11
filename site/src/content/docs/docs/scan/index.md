---
title: Scan
description: hugin-ci scan gives an on-demand quality report on the whole project, and never blocks.
---

The push gate looks only at changed lines. `hugin-ci scan` is the other half: an on-demand view of the whole project (tracked files, minus `quality.ignore`), the riskiest files first, with a 0–100 score and its trend.

```sh
hugin-ci scan                     # quick profile, report in the data directory
hugin-ci scan --profile full      # also run the project's own checks
hugin-ci scan --out ~/hugin-report --open   # report outside the repository, then open it
```

## It never blocks

`scan` is never called from a hook, and what it finds never changes its exit code. It exits 0, or 1 only when hugin-ci itself fails:

- an unknown profile;
- not a Git repository;
- an invalid configuration;
- reports that cannot be written.

It writes nothing inside the repository, apart from what the project's own commands write in the `full` and `release` [profiles](/hugin-ci/docs/scan/profiles/).

## In this section

- [Profiles](/hugin-ci/docs/scan/profiles/): `quick`, `full` and `release`, and what each one runs.
- [Summary and reports](/hugin-ci/docs/scan/reports/): the terminal summary and the HTML and JSON reports.
- [Hotspots](/hugin-ci/docs/scan/hotspots/): files that are both complex and often changed.
- [Flaky tests](/hugin-ci/docs/scan/flaky-tests/): tests that both passed and failed on the same code.
- [Score](/hugin-ci/docs/scan/score/): how the 0–100 score is computed.
- [Configuration](/hugin-ci/docs/scan/configuration/): the `scan` keys.
