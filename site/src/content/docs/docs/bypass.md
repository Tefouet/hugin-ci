---
title: Bypass
description: How to skip the hugin-ci checks for one commit or push.
---

A bypass is always explicit.

## Skip all hooks

```sh
git commit --no-verify
git push --no-verify
```

Git does not run any hook, so hugin-ci does not see it.

## Skip hugin-ci only

```sh
HUGIN_CI_SKIP=1 git push
```

hugin-ci skips its checks for this command and records the skip in the history (status `skipped`) and in the run's log.

To turn off one check for good instead, use `disable` in the [configuration](/hugin-ci/docs/configuration/).
