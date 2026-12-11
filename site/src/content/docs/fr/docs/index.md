---
title: Vue d’ensemble
description: hugin-ci vérifie chaque commit et chaque push sur votre machine grâce à des hooks Git globaux.
---

:::tip
Débutant avec Git, ou vous codez avec un assistant IA ? Commencez par [hugin-ci, simplement](/fr/docs/start/).
:::

hugin-ci est une CI locale qui passe par des hooks Git globaux. Installez un binaire, lancez une commande, et chaque commit et chaque push de tous vos dépôts est vérifié sur votre machine, sans configurer chaque projet ni attendre la CI distante.

## Ce qui est vérifié

- **Avant chaque commit :** une recherche de secrets (Gitleaks, intégré) dans le contenu indexé.
- **Avant chaque push :** l’analyse des workflows GitHub Actions (Actionlint, intégré), puis les contrôles des langages détectés : Node, Rust, Go, Python.
- **Barrière qualité** au push : couverture, complexité, duplication, code mort et budgets, mesurés sur ce que le push change. Voir [Barrière qualité](/fr/docs/quality-gate/).
- Un historique local avec les journaux, une notification système avec le résultat, et un cache qui saute un arbre déjà validé.

hugin-ci tourne sur macOS, Linux et Windows. C’est un seul binaire statique, sans CGO ni runtime.

## Garanties

hugin-ci se contente de laisser passer, ou de bloquer, le `git commit` ou le `git push` que vous avez lancé. Ainsi, il :

- ne pousse jamais ;
- ne commite jamais ;
- ne réécrit jamais l’historique ;
- n’écrit jamais dans un projet, sauf si vous y lancez `hugin-ci install --repo` ;
- n’envoie rien sur le réseau, et les hooks n’y accèdent jamais. Seul [`scan --profile release`](/fr/docs/scan/profiles/) interroge les registres pour trouver des versions plus récentes, et les outils d’analyse manquants peuvent être [téléchargés](/fr/docs/downloaded-tools/) en dehors des hooks.

## Pages principales

- [Installation](/fr/docs/install/) : installer le binaire et activer les hooks.
- [Ce qui s’exécute, et quand](/fr/docs/what-runs-when/) : les contrôles du commit et du push.
- [Barrière qualité](/fr/docs/quality-gate/) : ce qui est mesuré sur les lignes modifiées, et comment [accepter une dégradation](/fr/docs/quality-gate/accepting/).
- [Scan](/fr/docs/scan/) : un rapport qualité sur tout le projet, à la demande.
- [Exécuter un workflow en local](/fr/docs/run-workflows-locally/) : lancer un workflow GitHub Actions avec act.
- [Configuration](/fr/docs/configuration/) et [Commandes](/fr/docs/commands/) : la référence.
- [Désinstallation](/fr/docs/uninstall/).

## Licence

MIT, voir [LICENSE](https://github.com/Tefouet/hugin-ci/blob/main/LICENSE).
