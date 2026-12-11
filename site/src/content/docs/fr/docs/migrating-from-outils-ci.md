---
title: Migration depuis outils-ci
description: Remplacer les hooks outils-ci par ceux de hugin-ci, ou garder les deux.
---

`hugin-ci install` détecte les entrées `hook.outils-ci-*` de la configuration Git globale. Dans un terminal, il demande s’il faut les remplacer. Sinon, choisissez avec une option :

| Option | Effet |
|---|---|
| `--replace-legacy` | Retire les hooks outils-ci. |
| `--keep-legacy` | Garde les deux. Les contrôles s’exécutent alors deux fois, et `doctor` le signale. |

```sh
hugin-ci install --replace-legacy
```

## Ce qui n’est pas repris

- L’historique d’outils-ci n’est pas importé.
- L’application d’outils-ci ne reçoit plus de données une fois ses hooks remplacés.
