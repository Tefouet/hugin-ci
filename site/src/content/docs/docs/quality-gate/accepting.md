---
title: Accepting a degradation
description: Record a deliberate quality degradation so the quality gate lets the push through.
---

When a degradation is deliberate, record it with `hugin-ci accept`, then commit the file it writes:

```sh
hugin-ci accept
git add .hugin-ci/accepted.json
git commit -m "accept complexity of Classify"
```

`accept` runs the checks and writes `.hugin-ci/accepted.json`. **Commit it yourself**: hugin-ci never commits.

`accept` measures from the same base as a push, as of your last fetch. See [What "changed" means](/hugin-ci/docs/quality-gate/#what-changed-means).

## What an entry holds

Each entry holds a rule, a key and the accepted value. The key depends on the rule:

| Rule | Key |
|---|---|
| Complexity, dead code | `file#symbol` |
| Duplication | the fingerprint of the block |
| Coverage, budgets | the pushed content (a hash of the tree without `accepted.json`), so the exception holds for that exact content only |

## When an exception stops applying

An exception stops applying as soon as the measured value gets worse than the accepted one, except test time (see below).

The test-time budget has a 10 % margin: a test time up to 10 % above the accepted value stays waived, so normal timing jitter does not block the push again.

## How `accept` maintains the file

- It removes entries that no longer apply.
- It keeps the entries of a rule this machine could not measure (a missing tool).
- It refuses to write when another check fails.
