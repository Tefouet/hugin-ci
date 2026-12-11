---
title: Accepter une dégradation
description: Enregistrer une dégradation voulue dans .hugin-ci/accepted.json pour que la barrière qualité la laisse passer.
---

Quand une dégradation est voulue, enregistrez-la puis commitez le fichier produit :

```sh
hugin-ci accept
git add .hugin-ci/accepted.json
git commit -m "accepte la complexité de Classify"
```

`accept` lance les contrôles et écrit `.hugin-ci/accepted.json`. **Validez ce fichier avec un commit.** `accept` refuse d’écrire si un autre contrôle échoue.

## Contenu du fichier

Chaque entrée contient une règle, une clé et la valeur acceptée. La clé dépend de la règle :

| Règle | Clé |
|---|---|
| Complexité, code mort | `fichier#symbole` |
| Duplication | l’empreinte du bloc |
| Couverture, budgets | le contenu poussé (un hachage de l’arbre sans `accepted.json`) |

Pour la couverture et les budgets, l’exception ne vaut donc que pour ce contenu exact.

## Quand une exception cesse de s’appliquer

Une exception cesse de s’appliquer dès que la valeur mesurée est pire que la valeur acceptée.

Le budget de temps des tests fait exception, avec une marge de 10 % : un temps jusqu’à 10 % au-dessus de la valeur acceptée reste accepté, pour que la variation normale du temps ne bloque pas à nouveau le push.

`accept` retire les entrées qui ne s’appliquent plus. Il garde celles d’une règle que cette machine n’a pas pu mesurer, par exemple parce qu’un outil est absent.
