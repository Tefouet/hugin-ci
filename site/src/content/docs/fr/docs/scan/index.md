---
title: Scan
description: hugin-ci scan mesure tout le projet à la demande et écrit un rapport qualité, sans jamais bloquer.
---

La barrière du push ne regarde que les lignes modifiées. `hugin-ci scan` en est l’autre moitié : une vue à la demande de tout le projet (fichiers suivis, moins `quality.ignore`), les fichiers les plus risqués d’abord, avec un score de 0 à 100 et sa tendance.

```sh
hugin-ci scan                     # profil quick, rapport dans le dossier de données
hugin-ci scan --profile full      # lance aussi les contrôles du projet
hugin-ci scan --out ~/hugin-report --open   # rapport hors du dépôt, puis l'ouvrir
```

## Il ne bloque jamais

Aucun hook n’appelle `scan`, et ce qu’il trouve ne change jamais son code de sortie. Il sort avec 0, ou avec 1 seulement quand hugin-ci lui-même échoue :

- profil inconnu ;
- pas un dépôt Git ;
- configuration invalide ;
- rapports impossibles à écrire.

Il n’écrit rien dans le dépôt, hormis ce qu’écrivent les commandes du projet lui-même avec les profils `full` et `release`.

## Pour aller plus loin

- [Profils](/hugin-ci/fr/docs/scan/profiles/) : `quick`, `full` et `release`.
- [Résumé dans le terminal et rapports](/hugin-ci/fr/docs/scan/reports/) : ce qui s’affiche et où les rapports sont écrits.
- [Points chauds](/hugin-ci/fr/docs/scan/hotspots/) : les fichiers complexes et souvent modifiés.
- [Tests instables](/hugin-ci/fr/docs/scan/flaky-tests/) : les tests qui réussissent et échouent sur le même contenu.
- [Score](/hugin-ci/fr/docs/scan/score/) : le calcul et la tendance.
- [Configuration](/hugin-ci/fr/docs/scan/configuration/) : la clé `scan`.
