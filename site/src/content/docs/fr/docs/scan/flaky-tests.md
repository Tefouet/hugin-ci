---
title: Tests instables
description: Comment hugin-ci repère les tests qui réussissent et échouent sur le même contenu, et comment lui fournir les résultats.
---

hugin-ci signale un test comme instable quand il a réussi et échoué pour une même clé. Pour que deux exécutions partagent une clé, ces éléments doivent être identiques :

- le projet ;
- le contrôle de langage ;
- le contenu de l’arbre de travail ;
- la configuration des contrôles.

Le hook pre-push, `verify` et les scans de profil `full` ou `release` enregistrent les résultats. Les tests ignorés ne comptent pas.

## Au push et avec `verify`

Lorsqu’un test échoue et que son historique contient les deux résultats pour une clé observée au cours des 90 derniers jours, le hook pre-push et `verify` affichent ses nombres d’échecs et de réussites.

Ils enregistrent d’abord le résultat courant. Un échec juste après une réussite peut donc déclencher le signalement.

**Un test instable ne débloque jamais un push.**

## Source des résultats par test

| Contrôle | Source des résultats par test |
|---|---|
| Go | `go test -json`. Les paquets dont le résultat provient du cache de Go ne comptent pas. |
| Python | hugin-ci lit les rapports JUnit du projet si la configuration de pytest définit ou désactive la sortie JUnit. Sinon, pytest écrit un rapport temporaire avec `--junitxml`. |
| Rust | hugin-ci lit le résultat de chaque test dans la sortie de `cargo test`. |
| Node ou tout contrôle redéfini dans `commands:` | La commande de test du projet écrit un fichier XML JUnit pendant l’exécution. |

### Jest

Avec `jest-junit` installé, intégrez ces réglages à `package.json` pour écrire `reports/junit.xml` :

```json
{
  "scripts": {"test": "jest --reporters=default --reporters=jest-junit"},
  "jest-junit": {"outputDirectory": "reports"}
}
```

### Vitest

Utilisez ce script de test pour écrire le même fichier :

```sh
vitest run --reporter=default --reporter=junit --outputFile.junit=reports/junit.xml
```

## Choisir les rapports JUnit

Par défaut, hugin-ci recherche `junit.xml`, `**/junit*.xml` et `test-results/**/*.xml`, en ignorant `node_modules`.

Pour choisir les rapports à lire, renseignez `tests.junit` dans `.hugin-ci.yml` avec des chemins ou des motifs relatifs à la racine du dépôt :

```yaml
tests:
  junit: [reports/junit.xml]
```

Si deux contrôles écrivent leurs rapports JUnit aux mêmes emplacements par défaut, attribuez à chaque rapport un chemin distinct et indiquez ces chemins dans `tests.junit`.

## Dans le rapport de scan

La section **Tests instables** du scan classe les tests par nombre d’échecs.

Dans `report.json` :

- `flaky` donne le nom du test, le contrôle, les nombres d’échecs et de réussites et la date de dernière observation. Seules les clés pour lesquelles le test a réussi et échoué entrent dans ces totaux.
- `flaky_checks` liste les contrôles qui ont réussi et échoué pour une même clé quand aucune des deux exécutions n’a fourni de noms de tests.
