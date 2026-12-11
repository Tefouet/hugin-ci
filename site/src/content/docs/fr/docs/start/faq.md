---
title: FAQ
description: Des réponses courtes aux questions qu’on se pose avant et après avoir installé hugin-ci.
---

## C’est gratuit ?

Oui. hugin-ci est open source, sous licence MIT. Pas de compte, pas d’abonnement, pas de limite d’usage.

## Est-ce qu’il envoie mon code quelque part ?

Non. Les vérifications tournent sur votre ordinateur et les hooks n’utilisent jamais le réseau. Les seules commandes qui peuvent aller en ligne sont celles que vous lancez vous-même : [`scan --profile release`](/fr/docs/scan/profiles/) cherche des versions plus récentes de vos dépendances, et les outils d’analyse manquants peuvent être [téléchargés](/fr/docs/downloaded-tools/).

## Faut-il le configurer dans chaque projet ?

Non. `hugin-ci install` l’active une fois pour tous les dépôts de votre ordinateur, actuels et futurs. Rien n’est ajouté à vos projets. Le seul fichier que vous pourriez ajouter est [`AGENTS.md`](/fr/docs/start/ai-assistants/), pour votre assistant IA.

## Je crée dans Lovable, Bolt, v0 ou Replit. Ça marche ?

Seulement pour les commits faits sur votre ordinateur. Ces outils font leurs commits depuis leurs propres serveurs, où hugin-ci ne tourne pas. Si votre projet est synchronisé avec GitHub, vous pouvez le [cloner](https://docs.github.com/fr/repositories/creating-and-managing-repositories/cloning-a-repository) sur votre ordinateur, l’ouvrir dans un éditeur local (Cursor, VS Code…) et faire vos commits depuis là : hugin-ci vérifie alors chaque modification.

## Quels langages sont pris en charge ?

- **Tous les projets :** la recherche de secrets à chaque commit, et la vérification des workflows GitHub Actions à chaque push.
- **Node (JavaScript, TypeScript), Rust, Go et Python :** vos tests, votre lint et votre build tournent à chaque push. Voir [Ce qui s’exécute, et quand](/fr/docs/what-runs-when/).
- **Barrière qualité :** intégrée pour Go. Les autres langages passent par des outils courants (lizard pour la complexité, un rapport de couverture de votre outil de test, knip ou vulture pour le code mort). `hugin-ci doctor` vous dit ce qui manque. Voir [Barrière qualité](/fr/docs/quality-gate/).

Un projet dans un autre langage a quand même la recherche de secrets et la vérification des workflows.

## Mon projet n’a pas de tests. Est-ce utile quand même ?

Oui : la recherche de secrets, la vérification des workflows, et le lint et le build quand votre projet en a. Mais ce sont les tests qui repèrent une modification qui casse quelque chose qui marchait. Demandez à votre assistant : « Ajoute des tests pour les fonctionnalités principales, pour que hugin-ci puisse les vérifier à chaque push. »

## Est-ce que ça va me ralentir ?

La vérification du commit ne lit que ce que vous allez enregistrer, et prend une fraction de seconde. Celle du push lance vos tests : elle dure le temps qu’ils durent. Quand le même code est déjà passé, le push part tout de suite.

## Peut-on le désactiver pour un projet ?

Oui. Ajoutez un fichier `.hugin-ci.yml` à la racine du projet et listez les vérifications à sauter sous `disable`. Voir [Configuration](/fr/docs/configuration/). Pour sauter les vérifications d’un seul push, utilisez `HUGIN_CI_SKIP=1 git push` ([Contournement](/fr/docs/bypass/)).

## Est-ce qu’il remplace GitHub Actions ?

Non. Il lance le même genre de vérifications plus tôt, sur votre ordinateur, pour que les problèmes soient repérés avant d’arriver sur GitHub. Gardez votre CI distante : elle vérifie ce qui a vraiment été poussé, sur une machine propre. Voir [hugin-ci et votre CI distante](/fr/docs/remote-ci/).

## J’utilise déjà Husky, Lefthook ou pre-commit. Est-ce un problème ?

Non. hugin-ci tourne en plus des hooks de votre projet, pas à leur place. Avec un Git antérieur à 2.54, un projet qui définit son propre dossier de hooks (c’est le cas de Husky) peut masquer hugin-ci : `hugin-ci doctor` vous le dit, et l’[installation](/fr/docs/install/#activer-les-hooks) explique quoi faire.

## Comment voir ce qui s’est passé ?

`hugin-ci history` liste les dernières exécutions et `hugin-ci logs <id>` affiche le journal complet d’une exécution. Voir [Historique et journaux](/fr/docs/history-and-logs/). Sur macOS, l’[application de bureau](/fr/docs/desktop-app/) montre la même chose dans une fenêtre.

## Comment le retirer ?

`hugin-ci uninstall` retire les hooks et remet votre configuration Git comme avant. Voir [Désinstallation](/fr/docs/uninstall/).
