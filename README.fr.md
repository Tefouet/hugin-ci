# hugin-ci

*[English version](README.md)*

Une CI locale par des hooks Git globaux. Installez un binaire, lancez une
commande, et chaque commit et chaque push de tous vos dépôts est vérifié sur
votre machine, sans configurer chaque projet ni attendre la CI distante.

- **Avant chaque commit :** une recherche de secrets (Gitleaks, intégré) dans
  le contenu indexé.
- **Avant chaque push :** l'analyse des workflows GitHub Actions (Actionlint,
  intégré), puis les contrôles des langages détectés : Node, Rust, Go, Python.
- **Barrière qualité** au push : couverture, complexité, duplication, code
  mort et budgets, mesurés sur ce que le push change. Voir
  [Barrière qualité](#barrière-qualité).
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

## Barrière qualité

Avant chaque push, une barrière qualité mesure **ce que le push change**, et
non tout le projet. C'est le dernier contrôle de `git push` et de
`hugin-ci verify`. La dette déjà présente ne bloque jamais : une fonction
déjà trop complexe qui n'empire pas passe, et un bloc déjà dupliqué aussi.

| Règle | Bloque quand | Défaut | Outil |
|---|---|---|---|
| Couverture | les lignes modifiées sont couvertes sous le seuil | 80 % | Go : intégré (hugin-ci ajoute `-coverprofile` à `go test`, dans un dossier temporaire hors du dépôt). Autres langages : un rapport existant, `coverage/lcov.info`, `lcov.info`, `coverage.xml`, `cobertura.xml` ou `coverage/cobertura-coverage.xml`, ou les fichiers de `quality.coverage_reports`. Un rapport plus ancien que l'exécution, illisible, ou configuré mais absent n'est pas utilisé : la couverture est alors *non exécutée*, avec ce rapport nommé, même si un autre rapport a été chargé. |
| Complexité | une fonction modifiée dépasse la complexité cyclomatique | 12 | Go : intégré. Autres langages : [lizard](https://github.com/terryyin/lizard) |
| Duplication | un bloc de code modifié en duplique un autre | 50 jetons | intégré |
| Code mort | une ligne modifiée tombe sur un élément inutilisé (Go : n'importe où dans le corps d'une fonction ou méthode inutilisée) | activé | Go : `deadcode`. JS/TS : `knip`, en dépendance de développement du projet. Python : `vulture` |
| Budgets | un budget de fichiers ou de durée des tests est dépassé | aucun | intégré |

Un échec indique `fichier:ligne`, le symbole, la valeur mesurée et le seuil,
puis comment corriger ou lancer `hugin-ci accept`.

**Code mort.** En Go, une modification n'importe où dans une fonction ou une
méthode inutilisée compte, pas seulement sur sa ligne de déclaration.
`deadcode` ne signale que les fonctions et les méthodes : les types, var et
const Go inutilisés ne sont pas vérifiés. Il mesure ce qui est atteignable
depuis une fonction `main`, donc il ne s'applique qu'à un module qui a un
`package main` (un fichier suivi, hors test et hors `testdata`) ; dans une
bibliothèque Go, la barrière qualité indique que le code mort Go n'est pas
mesuré, sans le marquer *non exécuté* ni demander l'outil. Les éléments JS/TS et Python ne comptent que sur leur ligne
de déclaration. Un élément devenu mort parce que son dernier appelant a été
supprimé ailleurs n'est pas détecté, puisque l'élément lui-même n'a pas changé.

**Nouveaux fichiers sans test.** Un fichier source JS/TS ou Python modifié
qu'aucun rapport de couverture chargé ne mentionne n'a jamais été mesuré : ses
lignes de code comptent comme non couvertes au lieu d'être ignorées par la
barrière qualité. Un fichier qu'un rapport nomme sans ligne instrumentée
(TypeScript de types seuls, Python réduit à des docstrings) est connu, pas non
testé, et les fichiers `.d.ts` ne comptent jamais. La règle ne s'applique que
si un rapport de ce langage est chargé et que tous les rapports le sont : si
un rapport est inutilisable (périmé, absent, illisible), elle est ignorée et
ce rapport est nommé comme *non exécuté*. Elle ne s'applique jamais à Go (un
profil Go liste déjà les paquets sans test à 0 %), aux fichiers de test
(`*.test.*`, `*.spec.*`, `test_*.py`, `*_test.py`, ou un dossier `test`,
`tests` ou `__tests__`) ni aux chemins de `quality.ignore`. Listez dans
`quality.ignore` les fichiers qu'un outil de couverture exclut volontairement.
Un chemin relatif d'un rapport (un chemin `SF:` lcov ou une `<source>`
Cobertura) est cherché dans le dossier du rapport, puis dans chaque dossier
parent jusqu'à la racine du dépôt ; le premier où le fichier existe l'emporte,
et à défaut c'est la racine. Ainsi `web/coverage/lcov.info` écrit par Jest ou
Vitest lancé dans `web/` (`SF:src/a.js`) mesure `web/src/a.js`.

**Ce que « modifié » veut dire.** Le diff va d'une base à l'**arbre de
travail**. La base est la première de ces valeurs :

1. le sha que le dépôt distant possède déjà pour la branche poussée, si ce
   commit existe en local et est un ancêtre de `HEAD`. `hugin-ci verify` et `hugin-ci accept` ne poussent
   rien : ils prennent sa copie locale, la branche de suivi distante que
   `git push` mettrait à jour (`@{push}`), sinon la branche amont
   (`@{upstream}`) si elle est un ancêtre de `HEAD`. Ils mesurent alors depuis
   la même base que le push (à la date de votre dernier fetch) ;
2. le merge-base de `HEAD` avec `origin/HEAD`, puis `origin/main`, puis
   `origin/master` (le premier qui existe). Après un rebase suivi d'un
   force-push, l'ancien sommet distant n'est plus un ancêtre de `HEAD` : ce
   point de bifurcation est utilisé et les commits de main ne sont pas
   comptés comme les vôtres ;
3. le merge-base de `HEAD` avec ce sha distant, s'il n'existe aucune
   référence `origin` à comparer ;
4. aucune base : les seuils absolus s'appliquent alors à tout le code.

La barrière ne s'applique qu'à la référence poussée qui correspond à `HEAD`.
Toute autre référence poussée affiche « barrière qualité non exécutée :
branche non extraite » et n'est jamais bloquée, même avec `strict: true`. Les
fichiers qui correspondent à `quality.ignore` sont écartés (par défaut :
`vendor/**`, `node_modules/**`, `**/testdata/**`, `**/*.min.js`).

**Outils facultatifs.** hugin-ci n'installe rien. `hugin-ci doctor` suggère
les outils qui s'appliquent au dépôt : `pipx install lizard`,
`go install golang.org/x/tools/cmd/deadcode@latest` (seulement pour un module
Go qui a un `package main`),
`npm install --save-dev knip`, `pipx install vulture`.

**« Non exécuté » et `strict`.** Un outil ou un rapport absent (pas de lizard
pour un fichier Python, pas de rapport de couverture, un glob de budget qui ne
correspond à rien) met cette mesure en *non exécuté*, avec la raison. Cela ne
bloque pas, sauf avec `strict: true`. Les dégradations, elles, bloquent
toujours. Si la barrière elle-même échoue (fichier d'exceptions corrompu,
erreur Git, ou `timeout` atteint), le push est bloqué.

### Accepter une dégradation

Quand une dégradation est voulue, enregistrez-la :

```sh
hugin-ci accept
git add .hugin-ci/accepted.json
git commit -m "accepte la complexité de Classify"
```

`accept` lance les contrôles et écrit `.hugin-ci/accepted.json` ; **commitez-le
vous-même**, hugin-ci ne commite jamais. Chaque entrée contient une règle, une
clé et la valeur acceptée :

- complexité et code mort : `fichier#symbole` ;
- duplication : l'empreinte du bloc ;
- couverture et budgets : le contenu poussé (un hachage de l'arbre sans
  `accepted.json`), donc l'exception ne vaut que pour ce contenu exact.

Une exception cesse de s'appliquer dès que la valeur mesurée est pire que la
valeur acceptée (sauf le temps des tests, qui a une marge de 10 % : voir
plus bas). `accept` retire les entrées qui ne s'appliquent plus, mais
garde celles d'une règle que cette machine n'a pas pu mesurer (un outil
absent). Il refuse d'écrire si un autre contrôle échoue.

Le budget de temps des tests a une marge de 10 % : un temps jusqu'à 10 % au-dessus
de la valeur acceptée reste accepté, pour que la variation normale du temps ne
bloque pas à nouveau le push.

### Configuration

```yaml
quality:
  coverage: 80          # % des lignes modifiées ; 0 désactive la règle
  complexity: 12        # 0 désactive la règle
  duplication: 50       # taille minimale d'un bloc en jetons ; 0 désactive la règle
  deadcode: true        # false désactive la règle
  coverage_reports:     # chemins relatifs au dépôt ; défaut : les emplacements usuels
    - build/reports/lcov.info
  ignore:               # globs écartés de la barrière (remplace la liste par défaut)
    - generated/**
budgets:
  tests: 5m             # durée totale des contrôles de langage
  files:                # taille cumulée des fichiers correspondant à un glob
    - path: dist/*.js
      max: 500KB        # un entier, suivi éventuellement de B, KB ou MB
```

`disable: [quality]` désactive toute la barrière, et `HUGIN_CI_SKIP=1` la saute
avec les autres contrôles (voir Contournement).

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
  - actionlint          # gitleaks, actionlint, node, rust, go, python, quality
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
| `doctor` | Vérifier Git, les hooks installés, les conflits de `core.hooksPath`, les outils de chaque langage et les outils de qualité facultatifs ; dire quoi corriger |
| `verify` | Lancer les contrôles du push, barrière qualité comprise, sans pousser |
| `accept` | Enregistrer les dégradations de qualité actuelles dans `.hugin-ci/accepted.json` (vous le commitez) |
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
