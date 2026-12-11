---
title: Configuration
description: La clé scan et les réglages quality qui s’appliquent aussi à hugin-ci scan.
---

```yaml
scan:
  period: 6mo           # fenêtre d'historique des points chauds : Nd, Nw, Nmo ou Ny
  hotspots: 10          # nombre de points chauds listés dans le rapport
  profile: quick        # profil par défaut : quick, full ou release
```

| Clé | Défaut | Effet |
|---|---|---|
| `period` | `6mo` | Fenêtre d’historique des [points chauds](/hugin-ci/fr/docs/scan/hotspots/), sous la forme `Nd`, `Nw`, `Nmo` ou `Ny`. |
| `hotspots` | `10` | Nombre de points chauds listés dans le rapport. |
| `profile` | `quick` | [Profil](/hugin-ci/fr/docs/scan/profiles/) par défaut : `quick`, `full` ou `release`. |

## Réglages `quality` partagés avec la barrière

Les seuils `quality.*` et `quality.ignore` s’appliquent à `scan` comme à la [barrière qualité](/hugin-ci/fr/docs/quality-gate/configuration/).

`quality.complexity: 0`, `quality.duplication: 0` ou `quality.deadcode: false` laisse cette partie de côté dans le [score](/hugin-ci/fr/docs/scan/score/).

Avec `quality.complexity: 0`, aucune fonction n’est listée comme trop complexe et « non exécuté » le signale. Les points chauds utilisent toujours la complexité mesurée.
