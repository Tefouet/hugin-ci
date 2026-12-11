---
title: Désinstallation
description: Retirer les hooks hugin-ci, puis le binaire et ses données.
---

## Retirer les hooks

```sh
hugin-ci uninstall          # hooks globaux ; restaure un core.hooksPath antérieur
hugin-ci uninstall --repo   # les lignes hugin-ci ajoutées par install --repo
```

- `hugin-ci uninstall` retire les hooks globaux et restaure le `core.hooksPath` qui existait avant l’installation.
- `hugin-ci uninstall --repo`, lancé dans un dépôt, retire les lignes hugin-ci que `install --repo` avait ajoutées à ses hooks.

## Supprimer le binaire et les données

Supprimez ensuite le binaire et, si vous le souhaitez, le répertoire de données. Son emplacement est donné dans [Historique et journaux](/hugin-ci/fr/docs/history-and-logs/#emplacement).
