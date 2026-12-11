---
title: Migrating from outils-ci
description: How hugin-ci install handles the hooks of an existing outils-ci setup.
---

`hugin-ci install` detects the `hook.outils-ci-*` entries of the global Git configuration. In a terminal, it asks whether to replace them. Otherwise, choose with a flag:

- `--replace-legacy` removes the outils-ci hooks.
- `--keep-legacy` keeps both. The checks then run twice, and `doctor` says so.

```sh
hugin-ci install --replace-legacy
```

## What is not carried over

- The outils-ci history is not imported.
- The outils-ci app gets no new data once its hooks are replaced.
