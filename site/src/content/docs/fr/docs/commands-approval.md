---
title: Approbation des commandes
description: Comment hugin-ci signale ou bloque les commandes nouvelles ou modifiées qu’un dépôt fait lancer au push, et comment il masque les secrets.
---

Un push lance ce que le dépôt définit : les scripts de son `package.json`, les `commands:` de `.hugin-ci.yml`, ses tests. Sur un dépôt que vous venez de cloner, c’est du code jamais lu.

hugin-ci retient les commandes approuvées pour chaque projet, dans son dossier de données et jamais dans le dépôt, et signale quand elles changent.

## Choisir le mode

Le mode se règle dans le `config.yml` utilisateur (voir [Configuration](/hugin-ci/fr/docs/configuration/)) :

```yaml
hooks:
  trust: warn   # warn (par défaut) | ask | off
```

| Mode | Comportement |
|---|---|
| `warn` (défaut) | Avant les contrôles, hugin-ci affiche les commandes nouvelles ou modifiées, puis les approuve. Rien ne bloque. |
| `ask` | Un push dont les commandes sont nouvelles ou modifiées est bloqué, avec leur liste. |
| `off` | Aucun contrôle. |

Le `.hugin-ci.yml` d’un dépôt ne peut pas changer ce réglage.

## Approuver les commandes

En mode `ask`, approuvez les commandes d’un push bloqué :

- avec `hugin-ci trust` dans le projet ;
- ou avec le bouton de l’exécution bloquée dans l’[application de bureau](/hugin-ci/fr/docs/desktop-app/).

`verify` ne bloque jamais : c’est vous qui l’avez lancé.

Pour gérer les projets approuvés :

```sh
hugin-ci trust --list              # affiche les projets approuvés
hugin-ci trust --forget <chemin>   # retire un projet
```

## Masquage des secrets

Les journaux ne contiennent jamais de secret en clair :

- les valeurs des variables d’environnement nommées comme `*TOKEN*`, `*SECRET*`, `*PASSWORD*`, `*API_KEY*` ou `*AUTH*` deviennent `REDACTED(<NOM>)` ;
- ce que Gitleaks reconnaît devient `REDACTED`.

Le masquage s’applique dans le terminal, l’historique, les étapes d’act et l’application.

`HUGIN_CI_NO_REDACT=1` désactive le masquage pour une exécution, ce que le journal indique alors.
