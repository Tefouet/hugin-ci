---
title: Vue en direct
description: Suivre les exécutions en cours et leur journal dans le terminal avec hugin-ci watch.
---

`hugin-ci watch` actualise le terminal toutes les demi-secondes. Appuyez sur Ctrl-C pour quitter.

## Ce que la vue affiche

- Pour chaque exécution en cours : le projet, la branche, le type et le temps écoulé, ainsi que l’état et la durée de chaque contrôle.
- Les cinq dernières exécutions terminées ou interrompues.

La vue exclut les exécutions inachevées depuis plus de 24 heures.

Quand la sortie est redirigée vers un fichier ou un tube, chaque changement d’état observé donne lieu à une ligne horodatée.

## Options

| Option | Effet |
|---|---|
| `--project <texte>` | Garde les projets dont le nom contient le texte, sans distinction de casse. |
| `--once` | Affiche un seul instantané et quitte, même si la sortie est redirigée. |
| `--log [<préfixe>]` | Suit le journal d’une exécution depuis le début (voir ci-dessous). |

Utilisez `--log` et `--once` séparément.

```sh
hugin-ci watch --project api --once
hugin-ci watch --log 3f2a9c
```

## Suivre un journal avec `--log`

- Sans préfixe, la commande choisit l’exécution en cours la plus récente qui correspond au filtre, ou à défaut la dernière exécution. Si aucune ne correspond, elle attend la première.
- La sortie de chaque contrôle apparaît quand celui-ci se termine.
- À la fin, la commande affiche le résultat et renvoie le code de sortie de l’exécution, ou 0 si elle a été ignorée ou interrompue.
- Un préfixe inconnu ou ambigu, ou un journal supprimé, donne le code 1.
