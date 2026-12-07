# hugin-ci

*[English version](README.md)*

Une CI locale par des hooks Git globaux. Installez un binaire, lancez une
commande, et chaque commit et chaque push de tous vos dépôts est vérifié sur
votre machine, sans configurer chaque projet ni attendre la CI distante.

- **Avant chaque commit :** une recherche de secrets (Gitleaks, intégré) dans
  le contenu indexé.
- **Avant chaque push :** l'analyse des workflows GitHub Actions (Actionlint,
  intégré), puis les contrôles des langages détectés : Node, Rust, Go, Python.
- Un historique local avec les journaux, une notification système avec le
  résultat, et un cache qui saute un arbre déjà validé.

macOS, Linux et Windows. Un seul binaire statique (sans CGO, sans runtime).

**hugin-ci ne pousse jamais, ne commite jamais et ne réécrit jamais
l'historique.** Il se contente de laisser passer, ou de bloquer, le
`git commit` ou le `git push` que vous avez lancé. Il n'écrit jamais dans un
projet sauf si vous y lancez `hugin-ci install --repo`, et il n'envoie rien
sur le réseau.

## Installation

Téléchargez l'archive de votre plateforme dans les
[releases](https://github.com/Tefouet/hugin-ci/releases), placez `hugin-ci`
(ou `hugin-ci.exe`) dans votre `PATH`, puis :

```sh
hugin-ci install
hugin-ci doctor
```

Ou compilez-le avec Go 1.26 ou plus récent :

```sh
go install github.com/Tefouet/hugin-ci/cmd/hugin-ci@latest
```

`install` ne modifie que votre configuration Git **globale** :

- **Git 2.54 ou plus récent :** il déclare les hooks de configuration
  `hook.hugin-ci-commit` (pre-commit) et `hook.hugin-ci-push` (pre-push). Ils
  s'exécutent en plus des hooks propres à chaque dépôt (Husky, Lefthook,
  pre-commit, `.git/hooks`), jamais à leur place.
- **Git plus ancien :** il définit un `core.hooksPath` global vers un dossier
  géré par hugin-ci. Chaque script lance hugin-ci, puis enchaîne sur le hook
  du dépôt s'il existe. Un dépôt qui définit son propre `core.hooksPath` local
  (Husky, par exemple) l'emporte sur le global : hugin-ci ne s'y exécute pas,
  et `doctor` le signale. Mettez Git à jour, ou lancez
  `hugin-ci install --repo` dans ce dépôt pour ajouter une ligne hugin-ci à
  ses hooks.
- `--fallback` force le mode `core.hooksPath` même avec un Git récent.

Les hooks appellent le binaire par le chemin absolu depuis lequel il a été
lancé (le lien symbolique d'un gestionnaire de paquets est conservé : les mises
à jour continuent de fonctionner). Si le binaire est déplacé, relancez
`hugin-ci install` ; `doctor` signale un binaire introuvable.

## Ce qui s'exécute, et quand

| Quand | Quoi | Bloque si |
|---|---|---|
| `git commit` | Gitleaks sur le contenu indexé (`.gitleaks.toml` et `.gitleaksignore` sont respectés). Les secrets sont masqués dans la sortie. | un secret est trouvé |
| `git push` | Actionlint sur `.github/workflows`, s'il existe | un problème de workflow |
| | **Node** (`package.json`) : script `ci:local` s'il existe, sinon `lint`, `typecheck`, `test`, `build` (ceux qui existent), avec le gestionnaire de `packageManager` ou du fichier de verrouillage (npm, pnpm, yarn, bun) | un script échoue |
| | **Rust** (`Cargo.toml`) : `cargo test --workspace` | un échec |
| | **Go** (`go.mod`) : `go vet ./...`, `go test ./...` | un échec |
| | **Python** (`pyproject.toml`, `requirements.txt`, `setup.py`) : `ruff check .` si Ruff est configuré, puis `pytest` s'il y a des tests (le `.venv` du projet d'abord, puis le `PATH`) | un échec |
| `hugin-ci verify` | Les contrôles du push sur le dépôt courant, sans push | (code de sortie 1) |

Les contrôles du push s'exécutent en parallèle, avec une sortie regroupée par
contrôle, et portent sur le **répertoire de travail** : si des fichiers suivis
ont des modifications non commitées, un avertissement le dit. Les pushs qui ne
font que supprimer des branches, et les pushs depuis un dépôt bare, ne sont
pas contrôlés.

- **Outil absent** (pas de `cargo`, pas de `pytest`…) : le contrôle est
  affiché « non exécuté », avec la raison. Il ne bloque pas, sauf avec
  `strict: true`.
- **Cache :** quand le même répertoire de travail, avec la même configuration
  et la même version de hugin-ci, a déjà réussi tous les contrôles, le push
  passe aussitôt (« déjà vérifié »). Seules les réussites complètes sont mises
  en cache.
- **Notifications :** « Contrôles réussis, push en cours » ou « Contrôles en
  échec, push bloqué » après un push, « Secret détecté, commit bloqué » après
  un commit bloqué. La notification de réussite confirme les *contrôles* : un
  hook pre-push ne peut pas savoir si le serveur acceptera le push.
- **Délai :** chaque contrôle est arrêté après 15 minutes par défaut.
- **Ctrl-C** arrête les contrôles en cours et bloque le push.

## Configuration

Tout fonctionne sans configuration. Un fichier `.hugin-ci.yml` facultatif à
la racine d'un dépôt l'emporte sur un fichier utilisateur aux mêmes clés
(`<dossier de config>/hugin-ci/config.yml`, où le dossier de config est
`~/Library/Application Support` sur macOS, `%AppData%` sur Windows et
`$XDG_CONFIG_HOME` ou `~/.config` sur Linux).

```yaml
lang: fr                # en ou fr ; par défaut : la langue du système
notify: always          # always (défaut), failures ou never
strict: false           # true : un outil absent bloque
timeout: 15m            # délai par contrôle
push:
  mode: worktree        # le seul mode pour l'instant
disable:                # contrôles à sauter
  - actionlint          # gitleaks, actionlint, node, rust, go, python
commands:               # remplacer les commandes détectées d'un langage
  node:
    - npm run lint
    - npm test
```

`commands` ne s'applique qu'à un langage détecté, c'est-à-dire quand son
fichier repère (`package.json`, `Cargo.toml`, `go.mod`, `pyproject.toml`…)
existe.

## Contournement

Un contournement est toujours explicite :

- `git commit --no-verify` / `git push --no-verify` : Git n'exécute aucun
  hook, hugin-ci ne le voit donc pas.
- `HUGIN_CI_SKIP=1 git push` : hugin-ci saute ses contrôles pour cette
  commande et enregistre le contournement dans l'historique (statut `ignoré`)
  et dans le journal de l'exécution.

## Historique et journaux

```sh
hugin-ci history            # les 20 exécutions les plus récentes
hugin-ci history --limit 50
hugin-ci logs 3f2a9c        # le journal d'une exécution, par id ou début d'id
```

L'historique (SQLite) et les journaux sont dans le répertoire de données :
`~/Library/Application Support/hugin-ci` sur macOS,
`%LOCALAPPDATA%\hugin-ci` sur Windows, `$XDG_DATA_HOME/hugin-ci` (par défaut
`~/.local/share/hugin-ci`) sur Linux. Les fichiers sont privés à
l'utilisateur. Chaque journal garde le premier Mio de sortie ; l'historique
garde les 300 exécutions les plus récentes, sur 90 jours au plus. Si
l'historique ne peut pas être écrit, les contrôles s'exécutent quand même et
seul un avertissement s'affiche.

## Commandes

| Commande | Rôle |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback]` | Installer les hooks |
| `uninstall [--repo]` | Retirer les hooks |
| `doctor` | Vérifier Git, les hooks installés, les conflits de `core.hooksPath` et les outils de chaque langage ; dire quoi corriger |
| `verify` | Lancer les contrôles du push sans pousser |
| `history [--limit N]`, `logs <id>` | Consulter l'historique et un journal |
| `version` | Afficher la version |

## Migration depuis outils-ci

`hugin-ci install` détecte les entrées `hook.outils-ci-*` de la configuration
Git globale. Dans un terminal, il demande s'il faut les remplacer ; sinon,
choisissez avec une option :

- `--replace-legacy` retire les hooks outils-ci ;
- `--keep-legacy` garde les deux. Les contrôles s'exécutent alors deux fois,
  et `doctor` le signale.

L'historique d'outils-ci n'est pas importé, et l'app d'outils-ci ne reçoit
plus de données une fois ses hooks remplacés.

## Désinstallation

```sh
hugin-ci uninstall          # hooks globaux ; restaure un core.hooksPath antérieur
hugin-ci uninstall --repo   # les lignes hugin-ci ajoutées par install --repo
```

Supprimez ensuite le binaire et, si vous le souhaitez, le répertoire de
données.

## Licence

MIT, voir [LICENSE](LICENSE).
