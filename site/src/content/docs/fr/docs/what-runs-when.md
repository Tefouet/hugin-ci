---
title: Ce qui s’exécute, et quand
description: Les contrôles lancés au commit, au push et par hugin-ci verify, et ce qui les fait bloquer.
---

## Vue d’ensemble

| Quand | Quoi | Bloque si |
|---|---|---|
| `git commit` | Gitleaks sur le contenu indexé (`.gitleaks.toml` et `.gitleaksignore` sont respectés). Les secrets sont masqués dans la sortie. | un secret est trouvé |
| `git push` | Actionlint sur `.github/workflows`, s’il existe | un problème de workflow |
| | **Node** (`package.json`) : script `ci:local` s’il existe, sinon `lint`, `typecheck`, `test`, `build` (ceux qui existent), avec le gestionnaire de `packageManager` ou du fichier de verrouillage (npm, pnpm, yarn, bun) | un script échoue |
| | **Rust** (`Cargo.toml`) : `cargo test --workspace` | un échec |
| | **Go** (`go.mod`) : `go vet ./...`, `go test ./...` | un échec |
| | **Python** (`pyproject.toml`, `requirements.txt`, `setup.py`) : `ruff check .` si Ruff est configuré, puis `pytest` s’il y a des tests (le `.venv` du projet d’abord, puis le `PATH`) | un échec |
| `hugin-ci verify` | Les contrôles du push sur le dépôt courant, sans push | (code de sortie 1) |

Le dernier contrôle du push, et de `hugin-ci verify`, est la [barrière qualité](/hugin-ci/fr/docs/quality-gate/).

## Contrôles du push

Les contrôles du push s’exécutent en parallèle, avec une sortie regroupée par contrôle. Ils portent sur le **répertoire de travail** : si des fichiers suivis ont des modifications non commitées, un avertissement le dit.

Deux cas ne sont pas contrôlés :

- les pushs qui ne font que supprimer des branches ;
- les pushs depuis un dépôt bare.

## Outil absent

S’il manque un outil (pas de `cargo`, pas de `pytest`…), le contrôle est affiché « non exécuté », avec la raison. Il ne bloque pas, sauf avec `strict: true` (voir [Configuration](/hugin-ci/fr/docs/configuration/)).

## Cache

Quand le même répertoire de travail, avec la même configuration et la même version de hugin-ci, a déjà réussi tous les contrôles, le push passe aussitôt (« déjà vérifié »). Seules les réussites complètes sont mises en cache.

## Notifications

| Événement | Notification |
|---|---|
| Push dont les contrôles réussissent | « Contrôles réussis, push en cours » |
| Push dont un contrôle échoue | « Contrôles en échec, push bloqué » |
| Commit bloqué | « Secret détecté, commit bloqué » |

La notification de réussite confirme les *contrôles* : un hook pre-push ne peut pas savoir si le serveur acceptera le push.

## Résumé de l’échec

Quand un contrôle ou un workflow échoue, hugin-ci affiche, après le récapitulatif, un bloc « Pourquoi l’échec : ». Il contient les premières lignes d’erreur de chaque contrôle, étape ou job en échec (six lignes au plus), tirées de la sortie. La notification y ajoute la première.

Le même résumé apparaît dans l’[application de bureau](/hugin-ci/fr/docs/desktop-app/). C’est un repère, pas un remplacement : le journal reste complet et `hugin-ci logs <id>` l’affiche.

## Délai et interruption

- Chaque contrôle est arrêté après 15 minutes par défaut (réglage `timeout`).
- Ctrl-C arrête les contrôles en cours et bloque le push.
