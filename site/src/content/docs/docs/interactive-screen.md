---
title: Interactive screen
description: The keyboard screen opened by hugin-ci with no arguments, its tabs and its keys.
---

Run `hugin-ci` with no arguments in a terminal, or `hugin-ci ui`, to open a keyboard screen with five tabs.

Outside a terminal or when `CI` is set, `hugin-ci` prints the help, as before.

## Tabs

| Tab | What it shows |
|---|---|
| **Home** | The logo raven and the project's latest runs. |
| **Verify** | Enter runs `hugin-ci verify`. The checks and the output follow live, then *Why it failed* lists the failing lines. |
| **Workflows** | The files of `.github/workflows`. Enter unfolds a file and runs one job (with the jobs it needs), `x` runs the whole file, `e` changes the event, `r` switches between Docker and the host. |
| **History** | The latest runs. `/` filters by project or branch, `f` shows all, failed or passed runs, Enter opens a run and its failure summary, `l` its log. |
| **Live** | The [`hugin-ci watch`](/hugin-ci/docs/live-view/) screen. |

## Keys

| Key | Action |
|---|---|
| `←` / `→`, `Tab` or `1`–`5` | Change tab |
| `?` | Show the keys |
| `q` | Quit (it asks before stopping a run) |
| `a` | Stop the animation |

## The raven

The raven shows the state:

- it blinks when idle;
- it stands up on the beat while a run goes;
- it hops when the run passed;
- when a run fails, it turns red and the middle step of its pipeline goes out.

The small raven at the top of the other tabs only changes colour and blinks.

## Environment variables

- `HUGIN_CI_NO_ANIM=1` stops the animation, like `a`.
- `NO_COLOR` removes the colours.
