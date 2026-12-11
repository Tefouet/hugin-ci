---
title: Configuration
description: Les seuils, rapports de couverture, exclusions et budgets de la barrière qualité.
---

La barrière qualité se règle avec les clés `quality` et `budgets`, dans `.hugin-ci.yml` ou dans le fichier utilisateur (voir [Configuration](/hugin-ci/fr/docs/configuration/)).

```yaml
quality:
  coverage: 80          # % des lignes modifiées ; 0 désactive la règle
  complexity: 12        # 0 désactive la règle
  duplication: 50       # taille minimale d'un bloc en jetons ; 0 désactive la règle
  deadcode: true        # false désactive la règle
  coverage_reports:     # chemins relatifs au dépôt ; défaut : les emplacements usuels
    - build/reports/lcov.info
  ignore:               # globs écartés de la barrière (remplace la liste par défaut)
    - generated/**
budgets:
  tests: 5m             # durée totale des contrôles de langage
  files:                # taille cumulée des fichiers correspondant à un glob
    - path: dist/*.js
      max: 500KB        # un entier, suivi éventuellement de B, KB ou MB
```

## Clés `quality`

| Clé | Défaut | Effet |
|---|---|---|
| `coverage` | `80` | Pourcentage minimal de lignes modifiées couvertes. `0` désactive la règle. |
| `complexity` | `12` | Complexité cyclomatique maximale d’une fonction modifiée. `0` désactive la règle. |
| `duplication` | `50` | Taille minimale d’un bloc dupliqué, en jetons. `0` désactive la règle. |
| `deadcode` | `true` | `false` désactive la règle. |
| `coverage_reports` | les emplacements usuels | Rapports de couverture à lire, relatifs au dépôt. |
| `ignore` | `vendor/**`, `node_modules/**`, `**/testdata/**`, `**/*.min.js` | Globs écartés de la barrière. Une liste fournie remplace celle par défaut. |

Les emplacements usuels des rapports de couverture sont listés dans [Couverture](/hugin-ci/fr/docs/quality-gate/#couverture). Ces seuils et `quality.ignore` s’appliquent aussi à [`hugin-ci scan`](/hugin-ci/fr/docs/scan/configuration/).

## Clés `budgets`

| Clé | Défaut | Effet |
|---|---|---|
| `tests` | aucun | Durée totale maximale des contrôles de langage, par exemple `5m`. |
| `files` | aucun | Liste de `path` (un glob) et `max` : taille cumulée maximale des fichiers qui correspondent au glob. `max` est un entier, suivi éventuellement de `B`, `KB` ou `MB`. |

## Désactiver la barrière

- `disable: [quality]` désactive toute la barrière.
- `HUGIN_CI_SKIP=1` la saute avec les autres contrôles (voir [Contournement](/hugin-ci/fr/docs/bypass/)).
