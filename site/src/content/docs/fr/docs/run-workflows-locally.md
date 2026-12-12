---
title: Exécuter un workflow en local
description: Lancer un workflow GitHub Actions sur votre machine avec hugin-ci act, avec ou sans réseau.
---

Depuis le dépôt, indiquez le nom du fichier dans `.github/workflows/` et, si besoin, un événement :

```sh
hugin-ci act ci.yml
hugin-ci act ci.yml --event pull_request
hugin-ci act ci.yml --job build
```

## Prérequis

- `act` dans le `PATH` ;
- un moteur Docker en marche.

Si un prérequis manque, la commande renvoie le code 2 et enregistre le motif pour chaque job.

## Événement

L’événement par défaut est `push`. Vous pouvez aussi choisir `pull_request` ou `workflow_dispatch` avec `--event`.

## Un seul job

`--job <id>` exécute un seul job du fichier. act exécute aussi les jobs dont il a besoin : `--job deploy` lance `deploy` et tout ce que `deploy` requiert, directement ou non. Le journal indique quels jobs s’y ajoutent.

- Les jobs écartés sont enregistrés comme ignorés, et l’état de l’exécution suit les jobs qui ont tourné.
- `<id>` est l’identifiant d’un job de ce fichier, pas d’un workflow qu’il appelle.
- Un identifiant inconnu est refusé, avec la liste des identifiants.

## Images de runner

La commande utilise le fichier `.actrc` du projet.

Sans aucun actrc, hugin-ci donne à act les images de runner `catthehacker/ubuntu` épinglées par digest (`ubuntu-latest=catthehacker/ubuntu@sha256:…`). Un job tourne donc toujours dans l’image avec laquelle hugin-ci a été publié, et un tag déplacé sur Docker Hub ne change rien.

Un actrc garde vos propres images. `hugin-ci doctor` indique lequel des deux s’applique.

## Où tournent les jobs

`--runner` choisit où tournent les jobs :

- `docker` (défaut) : dans des conteneurs, comme sur GitHub ;
- `host` : sur cette machine, sans Docker, de façon moins fidèle.

## Cache de paquets

Avec Docker, act copie le projet dans des conteneurs Linux neufs, sans ses dossiers ignorés par Git (`node_modules`, `.venv`…), et l’étape d’installation du workflow (`npm ci`, `pnpm install`, `pip install`) retélécharge alors toutes les dépendances. Pour l’éviter, hugin-ci monte un volume Docker, `hugin-ci-packages`, dans les conteneurs des jobs et y dirige les gestionnaires de paquets :

| Outil | Variable |
|---|---|
| npm | `npm_config_cache` |
| pnpm | `npm_config_store_dir` |
| Yarn | `YARN_CACHE_FOLDER` |
| Go | `GOMODCACHE`, `GOCACHE` |
| pip | `PIP_CACHE_DIR` |

La première exécution remplit le cache ; les suivantes installent depuis lui, que le workflow utilise `actions/cache` ou non. Une fois rempli, npm, pnpm, Yarn et Go installent aussi depuis lui lors d’une [exécution sans réseau](#sans-réseau) ; pip interroge toujours l’index de paquets pour les versions, donc une installation pip a besoin du réseau.

Le volume vit dans Docker et contient des builds Linux : rien n’est écrit dans votre projet, et votre propre `node_modules` n’est jamais réutilisé (il a été construit pour votre machine, pas pour le conteneur).

- **Non couverts :** Rust (déplacer le dossier de Cargo casserait la toolchain de l’image du runner) et `--runner host` (les jobs utilisent les caches de votre machine).
- **Désactivé pour toute l’exécution :** quand un job sélectionné a son propre `container:`. act ignore le volume pour ce job mais lui donnerait quand même les variables, et un utilisateur qui ne peut pas créer le dossier échouerait alors à l’installation.
- **Vos réglages ont le dernier mot :** une variable que le workflow ou le job définit dans `env:` garde sa valeur. Un actrc qui définit `--container-options`, ou une image de runner qui tourne avec un autre utilisateur que root (les tags `runner-*` de catthehacker), désactive le cache.
- **Pour le désactiver :** `act: { package_cache: false }` dans `.hugin-ci.yml` ou dans votre `config.yml` utilisateur. Chacun des deux fichiers peut le désactiver ; aucun ne peut le réactiver.

### Purger le cache

```sh
hugin-ci act --purge-cache
```

Ou **Purger le cache de paquets** dans l’écran Workflows de l’application (un second clic confirme). La prochaine exécution retéléchargera les dépendances. La purge est refusée tant qu’un job en cours utilise le cache. `docker volume rm hugin-ci-packages` fait la même chose.

## Sans réseau

Pour couper le réseau des jobs, utilisez au choix :

```sh
hugin-ci act ci.yml --offline
```

ou, dans `.hugin-ci.yml` ou dans votre `config.yml` utilisateur :

```yaml
act:
  network: none
```

Les conteneurs des jobs sont alors lancés avec `act --network none` : une étape ne peut ni télécharger une dépendance ni envoyer quoi que ce soit dehors. Les dépendances npm, pnpm, Yarn et Go déjà dans le [cache de paquets](#cache-de-paquets) s’installent quand même.

- Chacun des deux fichiers peut activer la coupure ; aucun ne peut la désactiver.
- L’[application de bureau](/fr/docs/desktop-app/) a le même interrupteur par projet dans Workflows.
- La première ligne du journal indique que le réseau est coupé.
- Un job qui échoue sur une erreur DNS ou de connexion reçoit une indication qui le dit.

### Ce que la coupure ne couvre pas

- **act lui-même** utilise encore le réseau sur cette machine : il télécharge les images (une fois, puis le digest épinglé est en cache) et clone les actions qu’il n’a pas encore en cache (`--action-offline-mode` réutilise les autres).
- **Les réseaux propres à un job :** un job avec `services:` tourne sur un réseau qu’act crée pour lui, et `container: options:` peut nommer son propre réseau. La coupure ne peut retirer ni l’un ni l’autre : une exécution qui sélectionne un tel job est donc refusée, avec son nom.
- **Le socket Docker** est monté dans le conteneur du job, comme act le fait toujours : une étape qui parle à Docker peut encore lancer un conteneur avec réseau.
- **`--runner host`** n’a pas de conteneur à isoler : l’exécution est refusée avec la raison, plutôt que lancée avec réseau.

## Suivre et lire les résultats

Suivez les jobs avec `hugin-ci watch` (voir [Vue en direct](/fr/docs/live-view/)) et consultez leur sortie avec `hugin-ci logs <id>`.

- Un job sans résultat est marqué comme non exécuté, même si le workflow se termine avec succès.
- L’échec d’une variante de matrice entraîne celui du job.
- Un workflow en échec ou annulé renvoie le code 1.
