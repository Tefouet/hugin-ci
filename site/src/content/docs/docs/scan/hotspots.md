---
title: Hotspots
description: How the scan finds files that are both complex and often changed.
---

A hotspot is a source file that is both complex and often changed. Its value is:

```
changes × complexity
```

- **changes** is the number of commits that touched the file in the period: 6 months by default, renames followed, merges skipped. Set the period with `scan.period`.
- **complexity** is the sum of its function complexities (1 for a measured file with no function).

For example, a file touched by 8 commits in the period, whose functions add up to a complexity of 30, has a value of 240.

Files with no commit in the period, and files whose language could not be measured, are not hotspots.

The report lists the top 10 (set with `scan.hotspots`, see [Scan configuration](/hugin-ci/docs/scan/configuration/)). The terminal summary shows the top 5.

Hotspots are a guide to where to work: they do not enter the [score](/hugin-ci/docs/scan/score/).
