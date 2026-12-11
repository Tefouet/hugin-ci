---
title: Points chauds
description: Comment hugin-ci scan repère les fichiers à la fois complexes et souvent modifiés.
---

Un point chaud est un fichier source à la fois complexe et souvent modifié. Sa valeur est :

```text
modifications × complexité
```

- **modifications** est le nombre de commits qui ont touché le fichier dans la période (6 mois par défaut, renommages suivis, merges ignorés) ;
- **complexité** est la somme des complexités de ses fonctions (1 pour un fichier mesuré sans fonction).

Par exemple, un fichier modifié par 8 commits dont les fonctions totalisent une complexité de 30 vaut 240.

Ne sont pas des points chauds :

- les fichiers sans commit dans la période ;
- ceux dont le langage n’a pas pu être mesuré.

Le rapport liste les 10 premiers. Les points chauds indiquent où travailler : ils n’entrent pas dans le [score](/hugin-ci/fr/docs/scan/score/).

La période et le nombre de points chauds se règlent avec `scan.period` et `scan.hotspots` (voir [Configuration](/hugin-ci/fr/docs/scan/configuration/)).
