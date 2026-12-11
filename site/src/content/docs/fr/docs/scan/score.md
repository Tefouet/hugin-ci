---
title: Score
description: Comment hugin-ci scan calcule le score de 0 à 100 et sa tendance.
---

Le score est une moyenne pondérée de sous-scores, chacun de 0 à 100 :

| Partie | Poids | Sous-score |
|---|---|---|
| Couverture | 30 | couverture globale des lignes, en % |
| Complexité | 20 | % de fonctions au plus à `quality.complexity` |
| Duplication | 15 | `100 − 5 × % de lignes dupliquées`, pas moins de 0 |
| Code mort | 10 | `100 − 10 × éléments inutilisés pour 1 000 lignes de code`, pas moins de 0 |
| Contrôles du projet | 15 | % d’étapes réussies (`full` et `release` seulement) |
| TODO/FIXME | 10 | `100 − 10 × marqueurs pour 1 000 lignes de code`, pas moins de 0 |

Par exemple, 4 % de lignes dupliquées donnent un sous-score de duplication de 80.

## Parties manquantes

- Une partie non exécutée est laissée de côté, et les autres poids sont remis à l’échelle de 100.
- Une partie mesurée pour certains langages seulement compte pour sa valeur sur ce qui a été mesuré, et le rapport le dit.
- Si rien n’est mesuré, il n’y a pas de score.

En profil `quick`, par exemple, les contrôles du projet ne tournent pas : les cinq autres parties se partagent alors les 100 points.

## Tendance

La tendance compare avec le scan précédent du même projet et du même profil, et seulement quand les mêmes parties et les mêmes langages ont compté. Sinon, le rapport dit ce qui a changé, par exemple « complexity : js désormais mesuré ».
