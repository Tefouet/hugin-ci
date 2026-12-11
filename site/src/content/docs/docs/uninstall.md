---
title: Uninstall
description: Remove the hugin-ci hooks, then the binary and its data.
---

## Remove the hooks

```sh
hugin-ci uninstall          # global hooks; restores a previous core.hooksPath
hugin-ci uninstall --repo   # the hugin-ci lines added by install --repo
```

Run `hugin-ci uninstall --repo` in each repository where you ran `hugin-ci install --repo`.

## Remove the binary and data

Then delete the binary and, if you want, the data directory. Its location is listed in [History and logs](/hugin-ci/docs/history-and-logs/).
