---
title: History and logs
description: Browse past runs and read their logs, and find where hugin-ci keeps its data.
---

```sh
hugin-ci history            # the 20 most recent runs
hugin-ci history --limit 50
hugin-ci logs 3f2a9c        # the log of a run, by id or id prefix
```

`hugin-ci history --json` adds what each run ran: commit, changed tree, tool versions, act images.

## Data directory

The history (SQLite) and the logs live in the data directory:

| OS | Data directory |
|---|---|
| macOS | `~/Library/Application Support/hugin-ci` |
| Windows | `%LOCALAPPDATA%\hugin-ci` |
| Linux | `$XDG_DATA_HOME/hugin-ci` (default `~/.local/share/hugin-ci`) |

Files are private to the user.

## Retention

- Each log keeps the first 1 MiB of output.
- The history keeps the 300 most recent runs, for 90 days at most.

If the history cannot be written, the checks still run and only a warning is printed.
