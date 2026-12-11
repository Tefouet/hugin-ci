---
title: Configuration
description: Les fichiers de configuration de hugin-ci, leur priorité et les clés générales.
---

Tout fonctionne sans configuration. Deux fichiers facultatifs permettent de changer le comportement.

## Fichiers

| Fichier | Portée |
|---|---|
| `.hugin-ci.yml` à la racine d’un dépôt | ce dépôt |
| `<dossier de config>/hugin-ci/config.yml` | tous vos dépôts |

Le fichier du dépôt l’emporte sur le fichier utilisateur pour les mêmes clés.

Le dossier de config dépend du système :

| Système | Dossier de config |
|---|---|
| macOS | `~/Library/Application Support` |
| Windows | `%AppData%` |
| Linux | `$XDG_CONFIG_HOME`, ou `~/.config` |

## Clés générales

```yaml
lang: fr                # en ou fr ; par défaut : la langue du système
notify: always          # always (défaut), failures ou never
strict: false           # true : un outil absent bloque
timeout: 15m            # délai par contrôle
push:
  mode: worktree        # le seul mode pour l'instant
disable:                # contrôles à sauter
  - actionlint          # gitleaks, actionlint, node, rust, go, python, quality
commands:               # remplacer les commandes détectées d'un langage
  node:
    - npm run lint
    - npm test
```

| Clé | Défaut | Effet |
|---|---|---|
| `lang` | la langue du système | Langue de la sortie et des rapports : `en` ou `fr`. |
| `notify` | `always` | Notifications système : `always`, `failures` ou `never`. |
| `strict` | `false` | Avec `true`, un outil absent bloque au lieu d’être « non exécuté ». |
| `timeout` | `15m` | Délai par contrôle. |
| `push.mode` | `worktree` | Le seul mode pour l’instant. |
| `disable` | aucun | Contrôles à sauter, parmi `gitleaks`, `actionlint`, `node`, `rust`, `go`, `python`, `quality`. |
| `commands` | aucun | Remplace les commandes détectées d’un langage. |

`commands` ne s’applique qu’à un langage détecté, c’est-à-dire quand son fichier repère (`package.json`, `Cargo.toml`, `go.mod`, `pyproject.toml`…) existe.

## Autres clés

Les autres sections de la configuration sont décrites avec la fonctionnalité qu’elles règlent :

| Clé | Page |
|---|---|
| `quality`, `budgets` | [Configuration de la barrière qualité](/hugin-ci/fr/docs/quality-gate/configuration/) |
| `scan` | [Configuration du scan](/hugin-ci/fr/docs/scan/configuration/) |
| `tests.junit` | [Tests instables](/hugin-ci/fr/docs/scan/flaky-tests/) |
| `hooks.trust` (fichier utilisateur seulement) | [Approbation des commandes](/hugin-ci/fr/docs/commands-approval/) |
| `act.network` | [Exécuter un workflow en local](/hugin-ci/fr/docs/run-workflows-locally/) |
| `tools.download`, `security.offline` | [Outils téléchargés](/hugin-ci/fr/docs/downloaded-tools/) |
