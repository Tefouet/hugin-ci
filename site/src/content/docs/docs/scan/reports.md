---
title: Terminal summary and reports
description: What the scan prints in the terminal and where it writes its HTML and JSON reports.
---

## Terminal summary

The summary gives:

- the score and its trend;
- the 5 top [hotspots](/hugin-ci/docs/scan/hotspots/);
- one count per section: complexity, duplication, dead code, coverage, TODO/FIXME, flaky tests, plus the project checks and outdated dependencies when they ran;
- the "not run" lines;
- the stale coverage reports;
- the report path.

### Open the report

`--open` opens the HTML report with:

- `open` on macOS;
- `xdg-open` on Linux;
- `rundll32 url.dll,FileProtocolHandler` on Windows.

If that fails, only a hint is printed.

## Where reports go

By default, the reports go to the [data directory](/hugin-ci/docs/history-and-logs/):

```
<data dir>/scans/<project id>/<UTC timestamp>-<profile>.html
<data dir>/scans/<project id>/<UTC timestamp>-<profile>.json
```

with a copy in `latest.html` and `latest.json`.

- The project id is the folder name plus 8 hex characters of a hash of the repository path, so two clones never share a trend.
- The files are private to the user.
- The history keeps the last 100 scans per project. Pruning also deletes their files, except `latest.*`.

### With `--out`

With `--out DIR`, the scan writes `DIR/report.html` and `DIR/report.json` instead.

Choose a `DIR` outside the repository: hugin-ci writes wherever `--out` points.

The scan is still recorded for the trend, without file paths, and no `latest.*` is written.

If the history is unavailable, the scan still runs and says "no trend".

## Report formats

- **HTML:** a single file with inline CSS, readable without JavaScript, in the configured language.
- **JSON:** has a `schema: 1` field.
