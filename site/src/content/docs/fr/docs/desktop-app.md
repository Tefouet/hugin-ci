---
title: Application de bureau
description: Suivre les exécutions, lancer des vérifications et des workflows, et consulter la qualité dans une fenêtre.
---

## Direct

La vue Direct affiche les contrôles en cours et les cinq derniers résultats.

## Historique

Dans l’historique, filtrez les exécutions par résultat ou cherchez un projet ou une branche, puis sélectionnez une exécution pour suivre son journal.

## Projets

Dans Projets, ajoutez le dossier d’un dépôt et lancez une vérification pour exécuter `hugin-ci verify`.

L’application peut arrêter uniquement les vérifications qu’elle a lancées. Cette action est encore indisponible sous Windows.

## Workflows

Dans **Workflows**, sélectionnez un fichier pour voir les dépendances entre les jobs et les problèmes signalés par Actionlint. Sélectionnez un job pour consulter ses étapes et ses diagnostics.

Pour exécuter le workflow localement :

1. Choisissez un événement.
2. Cliquez sur **Exécuter avec act**.

Il faut que `act` soit accessible dans le `PATH` et que le moteur Docker soit en cours d’exécution.

- **Exécuter ce job** lance le job sélectionné et les jobs dont il a besoin, comme `--job`.
- Une fois le job exécuté, **Relancer ce job** le répète.

Workflows a aussi, par projet, l’interrupteur qui coupe le réseau des jobs (voir [Sans réseau](/fr/docs/run-workflows-locally/#sans-réseau)), et un bouton **Purger le cache de paquets** qui vide les [dépendances gardées entre les exécutions](/fr/docs/run-workflows-locally/#cache-de-paquets) (un second clic confirme).

## Résumé de l’échec

Quand une exécution échoue, l’historique et la carte des Workflows affichent, au-dessus du journal, un bloc **Résumé de l’échec** :

- les lignes d’erreur, chacune avec son fichier source quand il est dans le projet (**Ouvrir**) et un bouton **Copier** ;
- une étape en échec est titrée job · étape, et la sélectionner l’ouvre.

Le journal complet reste en dessous.

## Qualité

Dans **Qualité**, le graphique présente les 100 dernières analyses, avec une courbe par profil. Une courbe s’interrompt lorsqu’un score manque ou que les composantes ou les langages mesurés changent.

Sous le graphique figurent le détail du dernier score et le nombre de TODO/FIXME.

- **Ouvrir le rapport** affiche le rapport HTML s’il est disponible.
- **Lancer une analyse** utilise le profil configuré pour le projet.

L’écran Qualité a aussi un bouton Installer à côté de chaque outil d’analyse manquant.

## Stockage

**Stockage** montre ce que hugin-ci et act gardent entre les exécutions, et purge chaque partie séparément (un second clic confirme). `hugin-ci storage` fait de même dans un terminal, avec `hugin-ci storage purge <élément>` :

- **Caches des workflows** : le [cache de paquets](/fr/docs/run-workflows-locally/#cache-de-paquets), le volume `act-toolcache` d’act, le stockage d’`actions/cache` et les actions téléchargées (`~/.cache/actcache` et `~/.cache/act`, ou sous `XDG_CACHE_HOME`). La prochaine exécution de workflow les retélécharge.
- **Historique et journaux** : toutes les exécutions terminées et leurs journaux, dans tous les projets. Une exécution en cours garde son enregistrement. C’est irréversible.
- **Cache des résultats** : les contrôles réussis dont hugin-ci se souvient pour sauter un contrôle sur un contenu déjà validé. Le prochain push relance tous les contrôles.
- **Images des runners** : les images de runner épinglées, environ 1 à 2 Go chacune. La prochaine exécution de workflow les retélécharge.

Les tailles couvrent les dossiers et l’historique ; Docker ne donne pas la taille d’un volume à moindre coût, l’écran nomme donc les volumes et les images. Les purges attendent la fin d’une exécution en cours, et un volume ou une image qu’un conteneur utilise encore (une exécution arrêtée peut en laisser un, voir `docker ps -a`) est signalé comme tel.

## Configuration

L’application conserve les racines des dépôts dans le tableau `projects` du fichier `desktop.json`, dans le [répertoire de données](/fr/docs/history-and-logs/#emplacement).

Le champ facultatif `cli` accepte un chemin absolu vers l’exécutable `hugin-ci` et a priorité sur la recherche dans le `PATH`.

```json
{
  "projects": ["/Users/vous/code/api"],
  "cli": "/Users/vous/.local/bin/hugin-ci"
}
```

## Compiler l’application

Une fois Go, npm et la CLI Wails v3.0.0 installés, compilez l’application depuis la racine du dépôt :

```sh
cd desktop
wails3 build
```

Sur macOS, l’exécutable se trouve dans `desktop/bin/hugin-ci-desktop`. Seule la compilation sur macOS a été vérifiée.
