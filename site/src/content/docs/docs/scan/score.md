---
title: Score
description: How the scan computes its 0–100 score and its trend.
---

The score is a weighted average of sub-scores, each from 0 to 100.

| Part | Weight | Sub-score |
|---|---|---|
| Coverage | 30 | global line coverage, in % |
| Complexity | 20 | % of functions at or below `quality.complexity` |
| Duplication | 15 | `100 − 5 × duplicated-lines %`, not below 0 |
| Dead code | 10 | `100 − 10 × unused items per 1,000 code lines`, not below 0 |
| Project checks | 15 | % of steps that pass (`full` and `release` only) |
| TODO/FIXME | 10 | `100 − 10 × markers per 1,000 code lines`, not below 0 |

For example, with 4 % of duplicated lines, the duplication sub-score is `100 − 5 × 4 = 80`.

## Parts that did not run

- A part that did not run is left out, and the other weights are scaled up to 100. In `quick`, for example, the project checks do not run, so the other five parts share the full weight.
- A part measured for some languages only counts at its value over what was measured, and the report says so.
- With nothing measured, there is no score.

## Trend

The trend compares with the previous scan of the same project and profile, and only when the same parts and languages counted. Otherwise, the report says what changed, for example "complexity: js now measured".
