---
title: Scan configuration
description: The scan keys of the configuration, and how the quality thresholds apply to the scan.
---

Set these keys in `.hugin-ci.yml` or in your user configuration (see [Configuration](/hugin-ci/docs/configuration/)).

```yaml
scan:
  period: 6mo           # hotspot history window: Nd, Nw, Nmo or Ny
  hotspots: 10          # how many hotspots the report lists
  profile: quick        # default profile: quick, full or release
```

| Key | Meaning | Default |
|---|---|---|
| `scan.period` | [Hotspot](/hugin-ci/docs/scan/hotspots/) history window: `Nd`, `Nw`, `Nmo` or `Ny` | `6mo` |
| `scan.hotspots` | How many hotspots the report lists | `10` |
| `scan.profile` | Default [profile](/hugin-ci/docs/scan/profiles/): `quick`, `full` or `release` | `quick` |

## Quality thresholds

The `quality.*` thresholds and `quality.ignore` apply to `scan` as they do to the [gate](/hugin-ci/docs/quality-gate/configuration/).

`quality.complexity: 0`, `quality.duplication: 0` or `quality.deadcode: false` leaves that part out of the scan and its [score](/hugin-ci/docs/scan/score/).

With `quality.complexity: 0`, no function is listed as too complex and "not run" says so. Hotspots still use the measured complexity.
