---
title: Profils
description: Ce que lancent les profils quick, full et release de hugin-ci scan.
---

Choisissez le profil avec `--profile`, ou par défaut avec `scan.profile` (voir [Configuration](/hugin-ci/fr/docs/scan/configuration/)).

| Profil | Exécute |
|---|---|
| `quick` (défaut) | Les analyseurs intégrés, les outils d’analyse déjà installés (lizard, deadcode, knip, vulture), les rapports de couverture existants et l’historique Git. Ne lance jamais les commandes du projet. |
| `full` | `quick`, plus d’abord chaque étape de chaque contrôle de langage du pre-push (`commands` compris) et actionlint quand il y a des workflows. Une étape en échec n’arrête pas les autres. Les tests Go écrivent leur profil de couverture dans un dossier temporaire, que le scan lit. |
| `release` | `full`, plus les dépendances obsolètes via l’outil de chaque écosystème, s’il est présent (voir ci-dessous). Chaque commande est limitée à 60 s. |

## Dépendances obsolètes (`release`)

| Écosystème | Commande |
|---|---|
| Node | `npm outdated --json` |
| Go | `go list -m -u -json all` |
| Python | `pip list --outdated --format json`, dans le venv du projet s’il y en a un |
| Rust | `cargo outdated`, s’il est installé |

## Réseau

Seul `release` utilise le réseau, pour les commandes de dépendances obsolètes. Il affiche `réseau : recherche de versions plus récentes dans les registres` avant tout le reste.

## Ce qui n’a pas pu être mesuré

Tout ce qui n’a pas pu être mesuré est listé sous « non exécuté », avec la raison et le correctif. Par exemple « installez lizard », ou « aucun rapport de couverture : lancez les tests ou utilisez `--profile full` ».

Une partie non exécutée ne compte jamais comme un sous-score parfait.

En `quick`, un rapport de couverture de n’importe quel âge est utilisé, mais un rapport plus ancien que le commit `HEAD` est signalé comme périmé.
