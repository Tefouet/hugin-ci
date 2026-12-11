---
title: Historique et journaux
description: Consulter les exécutions passées et leur journal, et savoir où hugin-ci les conserve.
---

```sh
hugin-ci history            # les 20 exécutions les plus récentes
hugin-ci history --limit 50
hugin-ci logs 3f2a9c        # le journal d'une exécution, par id ou début d'id
```

`hugin-ci history --json` ajoute ce que chaque exécution a lancé : commit, arbre modifié, versions des outils, images d’act.

## Emplacement

L’historique (SQLite) et les journaux sont dans le répertoire de données :

| Système | Répertoire de données |
|---|---|
| macOS | `~/Library/Application Support/hugin-ci` |
| Windows | `%LOCALAPPDATA%\hugin-ci` |
| Linux | `$XDG_DATA_HOME/hugin-ci`, par défaut `~/.local/share/hugin-ci` |

Les fichiers sont privés à l’utilisateur.

## Rétention

- Chaque journal garde le premier Mio de sortie.
- L’historique garde les 300 exécutions les plus récentes, sur 90 jours au plus.

Si l’historique ne peut pas être écrit, les contrôles s’exécutent quand même et seul un avertissement s’affiche.
