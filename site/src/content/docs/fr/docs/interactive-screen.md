---
title: Interface interactive
description: L’écran au clavier qui s’ouvre quand vous lancez hugin-ci sans argument dans un terminal.
---

Lancez `hugin-ci` sans argument dans un terminal, ou `hugin-ci ui`, pour ouvrir un écran au clavier en cinq onglets.

Hors d’un terminal, ou si `CI` est défini, `hugin-ci` affiche l’aide comme avant.

## Onglets

| Onglet | Contenu |
|---|---|
| **Accueil** | Le corbeau du logo et les derniers runs du projet. |
| **Vérifier** | Entrée lance `hugin-ci verify` ; les contrôles et la sortie défilent en direct, puis *Pourquoi l’échec* liste les lignes en cause. |
| **Workflows** | Les fichiers de `.github/workflows`. |
| **Historique** | Les derniers runs. |
| **En direct** | L’écran de `hugin-ci watch` (voir [Vue en direct](/hugin-ci/fr/docs/live-view/)). |

## Touches

### Partout

| Touche | Action |
|---|---|
| `←` / `→`, `Tab` ou `1`–`5` | Changer d’onglet |
| `?` | Afficher les touches |
| `q` | Quitter, en demandant avant d’arrêter un run |
| `a` | Couper l’animation |

### Workflows

| Touche | Action |
|---|---|
| Entrée | Déplier un fichier et lancer un job, avec ceux dont il a besoin |
| `x` | Lancer tout le fichier |
| `e` | Changer l’événement |
| `r` | Basculer entre Docker et la machine |

### Historique

| Touche | Action |
|---|---|
| `/` | Filtrer par projet ou branche |
| `f` | Montrer tous les runs, les échecs ou les réussis |
| Entrée | Ouvrir un run et son résumé d’échec |
| `l` | Ouvrir son journal |

## Le corbeau

Le corbeau montre l’état :

- il cligne de l’œil au repos ;
- il se dresse en mesure pendant un run ;
- il saute quand c’est passé ;
- en cas d’échec, il devient rouge et l’étape du milieu de son pipeline s’éteint.

Le petit corbeau en haut des autres onglets change seulement de couleur et cligne de l’œil.

## Animation et couleurs

- `a` ou `HUGIN_CI_NO_ANIM=1` coupe l’animation.
- `NO_COLOR` retire les couleurs.
