---
title: Contournement
description: Les deux façons explicites de passer les contrôles de hugin-ci.
---

Un contournement est toujours explicite. Il en existe deux.

## `--no-verify`

```sh
git commit --no-verify
git push --no-verify
```

Git n’exécute aucun hook : hugin-ci ne voit donc pas la commande, et rien n’est enregistré.

## `HUGIN_CI_SKIP=1`

```sh
HUGIN_CI_SKIP=1 git push
```

hugin-ci saute ses contrôles pour cette commande, [barrière qualité](/hugin-ci/fr/docs/quality-gate/) comprise. Il enregistre le contournement :

- dans l’historique, avec le statut `ignoré` ;
- dans le journal de l’exécution.
