---
title: Résumé dans le terminal et rapports
description: Ce que hugin-ci scan affiche, et où il écrit ses rapports HTML et JSON.
---

## Résumé dans le terminal

Le résumé donne :

- le score et sa tendance ;
- les 5 premiers [points chauds](/hugin-ci/fr/docs/scan/hotspots/) ;
- un compte par section : complexité, duplication, code mort, couverture, TODO/FIXME, tests instables, plus les contrôles du projet et les dépendances obsolètes quand ils ont tourné ;
- les lignes « non exécuté » ;
- les rapports de couverture périmés ;
- le chemin du rapport.

## Ouvrir le rapport

`--open` ouvre le rapport HTML avec :

- `open` sur macOS ;
- `xdg-open` sur Linux ;
- `rundll32 url.dll,FileProtocolHandler` sous Windows.

En cas d’échec, seule une indication s’affiche.

## Emplacement des rapports

Par défaut, les rapports vont dans le [dossier de données](/hugin-ci/fr/docs/history-and-logs/#emplacement) :

```text
<dossier de données>/scans/<id du projet>/<horodatage UTC>-<profil>.html
<dossier de données>/scans/<id du projet>/<horodatage UTC>-<profil>.json
```

Une copie est écrite dans `latest.html` et `latest.json`.

L’id du projet est le nom du dossier plus 8 caractères hexadécimaux d’une empreinte du chemin du dépôt : deux clones ne partagent jamais une tendance. Les fichiers sont privés à l’utilisateur.

L’historique garde les 100 derniers scans par projet. L’élagage supprime aussi leurs fichiers, sauf `latest.*`.

## Écrire ailleurs avec `--out`

Avec `--out DOSSIER`, le scan écrit `DOSSIER/report.html` et `DOSSIER/report.json` à la place.

Choisissez un `DOSSIER` hors du dépôt : hugin-ci écrit là où `--out` pointe.

Le scan est quand même enregistré pour la tendance, sans chemin de fichier, et aucun `latest.*` n’est écrit. Si l’historique est indisponible, le scan tourne quand même et indique « pas de tendance ».

## Formats

- Le rapport HTML est un fichier unique au CSS intégré, lisible sans JavaScript, dans la langue configurée.
- Le JSON a un champ `schema: 1`.
