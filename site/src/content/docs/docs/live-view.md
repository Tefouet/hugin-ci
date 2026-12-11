---
title: Live view
description: Watch running checks in the terminal with hugin-ci watch, or follow a run's log.
---

`hugin-ci watch` refreshes the terminal every half second. It shows:

- the project, branch, kind and elapsed time of each running check suite;
- the state and timing of each check;
- the five most recently finished or interrupted runs.

The view omits unfinished runs older than 24 hours.

When output goes to a pipe or file, `watch` appends a timestamped line for each observed run or check transition.

Press Ctrl-C to stop.

## Options

| Option | Effect |
|---|---|
| `--project <text>` | Keeps projects whose names contain the text, ignoring case. |
| `--once` | Prints one snapshot and exits, including when output is redirected. |
| `--log [<id prefix>]` | Streams one run's log from the beginning. See below. |

Use `--log` and `--once` separately.

## Follow a log

```sh
hugin-ci watch --log          # the newest matching active run
hugin-ci watch --log 3f2a9c   # one run, by id prefix
```

- Without a prefix, `--log` follows the newest matching active run, then falls back to the most recent run.
- If there is no match yet, it waits for one to start.
- Each check's output appears when that check ends.

The command prints the result and returns the run's exit code, or 0 for a skipped or interrupted run. An unknown or ambiguous prefix or a removed log gives exit code 1.
