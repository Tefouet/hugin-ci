---
title: Commandes
description: Les commandes de hugin-ci et leurs options.
---

| Commande | Rôle |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback] [--tools]` | Installer les hooks ; `--tools` installe aussi les outils de qualité et de sécurité manquants |
| `uninstall [--repo]` | Retirer les hooks |
| `doctor [--verbose]` | Vérifier Git, les hooks installés, les conflits de `core.hooksPath`, les outils de chaque langage et les outils de qualité facultatifs ; dire quoi corriger |
| `act <fichier> [--event ÉVÉNEMENT] [--job ID] [--runner docker\|host] [--offline]` | Exécuter un workflow en local, ou un job et ceux dont il a besoin, et enregistrer ses jobs |
| `act --purge-cache` | Vider le [cache de paquets](/fr/docs/run-workflows-locally/#cache-de-paquets) des exécutions de workflows. |
| `storage`, `storage purge <élément>` | Afficher ce que hugin-ci et act gardent entre les exécutions, et purger un élément : `workflows`, `history`, `results` ou `images`. Voir [l’écran Stockage de l’application](/fr/docs/desktop-app/#stockage). |
| `verify` | Lancer les contrôles du push, barrière qualité comprise, sans pousser |
| `accept` | Enregistrer les dégradations de qualité actuelles dans `.hugin-ci/accepted.json`. Validez ce fichier avec un commit. |
| `scan [--profile quick\|full\|release] [--out DOSSIER] [--open]` | Analyser tout le projet et écrire un rapport qualité ; ne bloque jamais |
| `history [--limit N] [--json]`, `logs <id>` | Consulter l’historique et un journal ; `--json` ajoute ce que chaque exécution a lancé : commit, arbre modifié, versions des outils, images d’act |
| `watch [--project <texte>] [--once] [--log [<id>]]` | Suivre les exécutions locales, leurs contrôles ou un journal |
| `ui` | Ouvrir l’interface interactive (aussi `hugin-ci` seul dans un terminal) |
| `trust [--list] [--forget CHEMIN]` | Approuver les commandes que ce dépôt fait lancer aux hooks |
| `version` | Afficher la version |

`hugin-ci <commande> --help` affiche toutes les options d’une commande.

## Détails par commande

| Commande | Page |
|---|---|
| `install`, `doctor` | [Installation](/fr/docs/install/) |
| `uninstall` | [Désinstallation](/fr/docs/uninstall/) |
| `install --replace-legacy`, `--keep-legacy` | [Migration depuis outils-ci](/fr/docs/migrating-from-outils-ci/) |
| `install --tools`, `doctor --verbose` | [Outils facultatifs](/fr/docs/quality-gate/#outils-facultatifs), [Outils téléchargés](/fr/docs/downloaded-tools/) |
| `verify` | [Ce qui s’exécute, et quand](/fr/docs/what-runs-when/) |
| `accept` | [Accepter une dégradation](/fr/docs/quality-gate/accepting/) |
| `scan` | [Scan](/fr/docs/scan/) |
| `act` | [Exécuter un workflow en local](/fr/docs/run-workflows-locally/) |
| `history`, `logs` | [Historique et journaux](/fr/docs/history-and-logs/) |
| `watch` | [Vue en direct](/fr/docs/live-view/) |
| `ui` | [Interface interactive](/fr/docs/interactive-screen/) |
| `trust` | [Approbation des commandes](/fr/docs/commands-approval/) |
