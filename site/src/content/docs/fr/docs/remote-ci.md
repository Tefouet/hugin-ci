---
title: hugin-ci et votre CI distante
description: Pourquoi hugin-ci passe avant GitHub Actions au lieu de le remplacer, et comment les deux travaillent ensemble, quelles que soient vos machines d’exécution.
---

hugin-ci ne remplace pas votre CI distante. Il lance le même genre de vérifications **plus tôt**, sur votre machine, pour qu’un push qui allait échouer n’en sorte jamais.

## Deux moments, deux rôles

| | hugin-ci | CI distante (GitHub Actions…) |
|---|---|---|
| Quand | Avant le commit et le push | Après le push |
| Où | Votre machine | Un serveur : les runners de GitHub, les vôtres, ou un service de runners hébergés |
| Ce qu’elle voit | Votre arbre de travail, tel que vous allez l’envoyer | Exactement ce qui a été poussé, sur une machine propre |
| Son point fort | Un retour rapide, des secrets hors de l’historique, aucune exécution gâchée | Des builds de référence, plusieurs systèmes et versions, le déploiement, les vérifications dont toute l’équipe dépend |
| Coût | Gratuit, rien ne quitte votre machine | Facturé à la minute sur des runners hébergés, ou le coût de vos propres serveurs |

Gardez les deux. Votre CI distante reste la référence : elle vérifie ce qui est vraiment arrivé dans le dépôt, dans un environnement que personne n’a touché. hugin-ci fait en sorte que moins de pushes cassés y arrivent.

## Ce que vous y gagnez

- **Moins d’exécutions en rouge.** Un test qui échoue ou une faute dans un workflow est repéré avant le push. L’exécution distante qui aurait échoué ne démarre jamais, et personne ne l’attend.
- **Moins de minutes payées.** Sur des runners hébergés, chaque exécution est facturée à la minute, celles qui échouent aussi. Un échec arrêté sur votre machine ne coûte rien.
- **Des secrets hors de l’historique.** Une clé repérée au commit n’arrive jamais dans le dépôt : il n’y a rien à révoquer.
- **Les erreurs de workflow avant que GitHub ne les voie.** Actionlint vérifie `.github/workflows` à chaque push, et [`hugin-ci act`](/fr/docs/run-workflows-locally/) exécute un workflow ou l’un de ses jobs sur votre machine.

## Runners plus rapides et hugin-ci

Les services qui exécutent GitHub Actions sur des machines plus rapides ou moins chères rendent chaque minute distante moins coûteuse. hugin-ci agit sur un autre levier : le nombre d’exécutions qui échouent pour une raison visible sur votre machine. Les deux s’additionnent, et hugin-ci n’a besoin d’aucun changement dans vos workflows pour fonctionner avec n’importe quel runner.

## Garder les deux alignés

- Les vérifications du push lancent les scripts de votre projet (`test`, `lint`, `build`…, voir [Ce qui s’exécute, et quand](/fr/docs/what-runs-when/)). Faites appeler les mêmes scripts par votre workflow : un push vert veut alors dire une exécution verte.
- Quand une vérification a besoin d’une autre commande en local, définissez-la sous `commands` dans [`.hugin-ci.yml`](/fr/docs/configuration/).
- Si la CI distante échoue sur quelque chose que hugin-ci n’a pas lancé, `hugin-ci doctor` vous dit quels outils manquent sur votre machine.
