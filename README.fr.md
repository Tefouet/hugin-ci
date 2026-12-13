<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/hugin-ci-logo-dark.svg">
  <img src="docs/brand/hugin-ci-logo.svg" alt="hugin-ci" width="320">
</picture>

# hugin-ci

*[English version](README.md)*

Site et documentation : <https://hugin-ci.huginmboa.com/fr/>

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

Sur macOS ou Linux, le script d'installation télécharge la dernière release,
vérifie son SHA-256 avec `checksums.txt` et place `hugin-ci` dans
`~/.local/bin` :

```sh
curl -fsSL https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.sh | sh
```

Sous Windows (PowerShell), il l'installe dans `%LOCALAPPDATA%\Programs\hugin-ci` :

```powershell
irm https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.ps1 | iex
```

Aucun des deux scripts ne modifie votre configuration Git. Vous pouvez aussi
télécharger l'archive de votre plateforme dans les
[releases](https://github.com/Tefouet/hugin-ci/releases) et placer `hugin-ci`
(ou `hugin-ci.exe`) dans votre `PATH` vous-même. Ensuite, quelle que soit la
méthode :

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
- **Résumé de l’échec :** quand un contrôle ou un workflow échoue, hugin-ci
  affiche, après le récapitulatif, un bloc « Pourquoi l’échec : » : les
  premières lignes d’erreur de chaque contrôle, étape ou job en échec (six
  lignes au plus), tirées de la sortie. La notification y ajoute la première.
  Le même résumé apparaît dans l’application de bureau (voir
  [Application de bureau](#application-de-bureau)). C’est un repère, pas un
  remplacement : le journal reste complet et `hugin-ci logs <id>` l’affiche.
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
   Sur un push qui crée la branche sur le dépôt distant, comme le premier
   push vers un dépôt neuf et vide, le contrôle est ignoré à la place (« rien
   à comparer »), même avec `strict: true` : tout le projet n'est pas ce que
   le push change. Lance `hugin-ci scan` pour le mesurer.

La barrière ne s'applique qu'à la référence poussée qui correspond à `HEAD`.
Toute autre référence poussée affiche « barrière qualité non exécutée :
branche non extraite » et n'est jamais bloquée, même avec `strict: true`. Les
fichiers qui correspondent à `quality.ignore` sont écartés (par défaut :
`vendor/**`, `node_modules/**`, `**/testdata/**`, `**/*.min.js`).

**Outils facultatifs.** hugin-ci ne les installe que sur demande.
`hugin-ci doctor` suggère les outils qui s'appliquent au dépôt :
`pipx install lizard`,
`go install golang.org/x/tools/cmd/deadcode@latest` (seulement pour un module
Go qui a un `package main`),
`npm install --save-dev knip`, `pipx install vulture`.
`hugin-ci install --tools` installe les hooks, puis lizard, deadcode et
vulture s'ils sont absents du PATH (avec pipx, ou uv si seul uv est installé ;
deadcode seulement si Go l'est). knip appartient à chaque projet : la commande
affiche la ligne qui l'ajoute avec le gestionnaire de paquets du projet. Dans
l'app, l'écran Qualité a un bouton Installer à côté de chaque outil manquant.
Les outils de sécurité suivent les mêmes règles : `doctor` suggère ceux qui
s'appliquent (gosec pour Go, bandit pour Python, hadolint pour un Dockerfile,
zizmor pour les workflows, osv-scanner ou Trivy pour un fichier de
verrouillage), et `install --tools` les installe après les outils de qualité :
gosec et osv-scanner avec `go install`, bandit et semgrep avec pipx ou uv,
Trivy, hadolint et zizmor avec Homebrew (sans brew, il affiche le site de
chaque outil).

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

`accept` lance les contrôles et écrit `.hugin-ci/accepted.json`.
**Validez ce fichier avec un commit.** Chaque entrée contient une règle, une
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

## Scan

```sh
hugin-ci scan                     # profil quick, rapport dans le dossier de données
hugin-ci scan --profile full      # lance aussi les contrôles du projet
hugin-ci scan --out ~/hugin-report --open   # rapport hors du dépôt, puis l'ouvrir
```

La barrière du push ne regarde que les lignes modifiées. `hugin-ci scan` en
est l'autre moitié : une vue à la demande de tout le projet (fichiers suivis,
moins `quality.ignore`), les fichiers les plus risqués d'abord, avec un score
de 0 à 100 et sa tendance.

**Il ne bloque jamais.** Aucun hook ne l'appelle, et ce qu'il trouve ne change
jamais son code de sortie : il sort avec 0, ou 1 seulement quand hugin-ci
lui-même échoue (profil inconnu, pas un dépôt Git, configuration invalide,
rapports impossibles à écrire). Il n'écrit rien dans le dépôt, hormis ce
qu'écrivent les commandes du projet lui-même en `full` et `release`.

### Profils

| Profil | Exécute |
|---|---|
| `quick` (défaut) | Les analyseurs intégrés, les outils d'analyse déjà installés (lizard, deadcode, knip, vulture), les rapports de couverture existants et l'historique Git. Ne lance jamais les commandes du projet. |
| `full` | `quick`, plus d'abord chaque étape de chaque contrôle de langage du pre-push (`commands` compris) et actionlint quand il y a des workflows. Une étape en échec n'arrête pas les autres. Les tests Go écrivent leur profil de couverture dans un dossier temporaire, que le scan lit. |
| `release` | `full`, plus les dépendances obsolètes via l'outil de chaque écosystème, s'il est présent : `npm outdated --json`, `go list -m -u -json all`, `pip list --outdated --format json` (dans le venv du projet s'il y en a un), `cargo outdated` s'il est installé. Chaque commande est limitée à 60 s. |

**Réseau.** Seul `release` utilise le réseau, pour les commandes de
dépendances obsolètes. Il affiche
`réseau : recherche de versions plus récentes dans les registres` avant tout
le reste.

Tout ce qui n'a pas pu être mesuré est listé sous « non exécuté », avec la
raison et le correctif (par exemple « installez lizard », ou « aucun rapport
de couverture : lancez les tests ou utilisez `--profile full` »). Une partie
non exécutée ne compte jamais comme un sous-score parfait. En `quick`, un
rapport de couverture de n'importe quel âge est utilisé, mais un rapport plus
ancien que le commit HEAD est signalé comme périmé.

### Résumé dans le terminal et rapports

Le résumé donne le score et sa tendance, les 5 premiers points chauds, un
compte par section (complexité, duplication, code mort, couverture,
TODO/FIXME, tests instables, plus les contrôles du projet et les dépendances obsolètes quand
ils ont tourné), les lignes « non exécuté », les rapports de couverture
périmés et le chemin du rapport. `--open` ouvre le rapport HTML avec `open`
(macOS), `xdg-open` (Linux) ou `rundll32 url.dll,FileProtocolHandler`
(Windows) ; en cas d'échec, seule une indication s'affiche.

Les rapports vont dans
`<dossier de données>/scans/<id du projet>/<horodatage UTC>-<profil>.html` et
`.json`, avec une copie dans `latest.html` et `latest.json`. L'id du projet
est le nom du dossier plus 8 caractères hexadécimaux d'une empreinte du chemin
du dépôt : deux clones ne partagent jamais une tendance. Les fichiers sont
privés à l'utilisateur. L'historique garde les 100 derniers scans par projet ;
l'élagage supprime aussi leurs fichiers, sauf `latest.*`.

Avec `--out DOSSIER`, le scan écrit `DOSSIER/report.html` et
`DOSSIER/report.json` à la place. Choisissez un `DOSSIER` hors du dépôt :
hugin-ci écrit là où `--out` pointe. Il est quand même enregistré pour la
tendance, sans chemin de fichier, et aucun `latest.*` n'est écrit. Si
l'historique est indisponible, le scan tourne quand même et indique « pas de
tendance ».

Le rapport HTML est un fichier unique au CSS intégré, lisible sans
JavaScript, dans la langue configurée. Le JSON a un champ `schema: 1`.

### Points chauds

Un point chaud est un fichier source à la fois complexe et souvent modifié :
sa valeur est `modifications × complexité`, où modifications est le nombre de
commits qui ont touché le fichier dans la période (6 mois par défaut,
renommages suivis, merges ignorés) et complexité la somme des complexités de
ses fonctions (1 pour un fichier mesuré sans fonction). Les fichiers sans
commit dans la période, et ceux dont le langage n'a pas pu être mesuré, ne
sont pas des points chauds. Le rapport liste les 10 premiers. Les points
chauds indiquent où travailler : ils n'entrent pas dans le score.

### Tests instables

hugin-ci signale un test comme instable quand il a réussi et échoué pour
une même clé. Le projet, le contrôle de langage, le contenu de l'arbre de
travail et la configuration des contrôles doivent être identiques. Le hook pre-push,
`verify` et les scans de profil `full` ou `release` enregistrent les
résultats. Les tests ignorés ne comptent pas.

Lorsqu'un test échoue et que son historique contient les deux résultats
pour une clé observée au cours des 90 derniers jours, le hook pre-push et
`verify` affichent ses nombres d'échecs et de réussites. Ils enregistrent
d'abord le résultat courant. Un échec juste après une réussite peut donc
déclencher le signalement. **Un test instable ne débloque jamais un push.**

| Contrôle | Source des résultats par test |
|---|---|
| Go | `go test -json`. Les paquets dont le résultat provient du cache de Go ne comptent pas. |
| Python | hugin-ci lit les rapports JUnit du projet si la configuration de pytest définit ou désactive la sortie JUnit. Sinon, pytest écrit un rapport temporaire avec `--junitxml`. |
| Rust | hugin-ci lit le résultat de chaque test dans la sortie de `cargo test`. |
| Node ou tout contrôle redéfini dans `commands:` | La commande de test du projet écrit un fichier XML JUnit pendant l'exécution. |

Pour Jest avec `jest-junit` installé, intégrez ces réglages à `package.json`
pour écrire `reports/junit.xml`.

```json
{
  "scripts": {"test": "jest --reporters=default --reporters=jest-junit"},
  "jest-junit": {"outputDirectory": "reports"}
}
```

Pour Vitest, utilisez ce script de test pour écrire le même fichier.

```sh
vitest run --reporter=default --reporter=junit --outputFile.junit=reports/junit.xml
```

Par défaut, hugin-ci recherche `junit.xml`, `**/junit*.xml` et
`test-results/**/*.xml`, en ignorant `node_modules`. Pour choisir les
rapports à lire, renseignez `tests.junit` dans `.hugin-ci.yml` avec des
chemins ou des motifs relatifs à la racine du dépôt.
Si deux contrôles écrivent leurs rapports JUnit aux mêmes emplacements par défaut, attribuez à chaque rapport un chemin distinct et indiquez ces chemins dans `tests.junit`.

```yaml
tests:
  junit: [reports/junit.xml]
```

La section **Tests instables** du scan classe les tests par nombre d'échecs.
Dans `report.json`, `flaky` donne le nom du test, le contrôle, les nombres
d'échecs et de réussites et la date de dernière observation. Seules les
clés pour lesquelles le test a réussi et échoué entrent dans ces totaux.
`flaky_checks` liste les contrôles qui ont réussi et échoué pour une même
clé quand aucune des deux exécutions n'a fourni de noms de tests.

### Score

Le score est une moyenne pondérée de sous-scores, chacun de 0 à 100 :

| Partie | Poids | Sous-score |
|---|---|---|
| Couverture | 30 | couverture globale des lignes, en % |
| Complexité | 20 | % de fonctions au plus à `quality.complexity` |
| Duplication | 15 | `100 − 5 × % de lignes dupliquées`, pas moins de 0 |
| Code mort | 10 | `100 − 10 × éléments inutilisés pour 1 000 lignes de code`, pas moins de 0 |
| Contrôles du projet | 15 | % d'étapes réussies (`full` et `release` seulement) |
| TODO/FIXME | 10 | `100 − 10 × marqueurs pour 1 000 lignes de code`, pas moins de 0 |

Une partie non exécutée est laissée de côté, et les autres poids sont
remis à l'échelle de 100. Une partie mesurée pour certains langages seulement
compte pour sa valeur sur ce qui a été mesuré, et le rapport le dit. La
tendance compare avec le scan précédent du même projet et du même profil, et
seulement quand les mêmes parties et les mêmes langages ont compté ; sinon le
rapport dit ce qui a changé (par exemple « complexity : js désormais
mesuré »). Si rien n'est mesuré, il n'y a pas de score.

### Configuration

```yaml
scan:
  period: 6mo           # fenêtre d'historique des points chauds : Nd, Nw, Nmo ou Ny
  hotspots: 10          # nombre de points chauds listés dans le rapport
  profile: quick        # profil par défaut : quick, full ou release
```

Les seuils `quality.*` et `quality.ignore` s'appliquent à `scan` comme à la
barrière. `quality.complexity: 0`, `quality.duplication: 0` ou
`quality.deadcode: false` laisse cette partie de côté. Avec
`quality.complexity: 0`, aucune fonction n'est listée comme trop complexe et
« non exécuté » le signale ; les points chauds utilisent toujours la complexité
mesurée.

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

## Approbation des commandes

Un push lance ce que le dépôt définit : les scripts de son `package.json`,
les `commands:` de `.hugin-ci.yml`, ses tests. Sur un dépôt qu'on vient de
cloner, c'est du code jamais lu. hugin-ci retient les commandes approuvées
pour chaque projet (dans son dossier de données, jamais dans le dépôt) et
signale quand elles changent. Le mode se règle dans le `config.yml`
utilisateur :

```yaml
hooks:
  trust: warn   # warn (par défaut) | ask | off
```

- `warn` : avant les contrôles, hugin-ci affiche les commandes nouvelles ou
  modifiées, puis les approuve. Rien ne bloque.
- `ask` : un push dont les commandes sont nouvelles ou modifiées est bloqué,
  avec leur liste. Approuve-les avec `hugin-ci trust` dans le projet, ou avec
  le bouton de l'exécution bloquée dans l'application. `verify` ne bloque
  jamais : c'est toi qui l'as lancé.
- `off` : aucun contrôle.

`hugin-ci trust --list` affiche les projets approuvés, `--forget <chemin>` en
retire un. Le `.hugin-ci.yml` d'un dépôt ne peut pas changer ce réglage.

Les journaux ne contiennent jamais de secret en clair : les valeurs des
variables d'environnement nommées comme `*TOKEN*`, `*SECRET*`, `*PASSWORD*`,
`*API_KEY*` ou `*AUTH*` deviennent `REDACTED(<NOM>)`, et ce que Gitleaks
reconnaît devient `REDACTED`, dans le terminal, l'historique, les étapes
d'act et l'application. `HUGIN_CI_NO_REDACT=1` désactive le masquage pour une
exécution, ce que le journal indique alors.

## Exécuter un workflow en local

Depuis le dépôt, indiquez le nom du fichier dans `.github/workflows/` et, si besoin, un événement.

```sh
hugin-ci act ci.yml
hugin-ci act ci.yml --event pull_request
hugin-ci act ci.yml --job build
```

L’événement par défaut est `push`. Vous pouvez aussi choisir `pull_request` ou `workflow_dispatch`.
`--job <id>` exécute un seul job du fichier. act exécute aussi les jobs dont
il a besoin : `--job deploy` lance `deploy` et tout ce que `deploy` requiert,
directement ou non ; le journal indique quels jobs s’y ajoutent. Les jobs
écartés sont enregistrés comme ignorés, et l’état de l’exécution suit les jobs
qui ont tourné. `<id>` est l’identifiant d’un job de ce fichier (pas d’un
workflow qu’il appelle) ; un identifiant inconnu est refusé, avec la liste des
identifiants.

La commande utilise le fichier `.actrc` du projet. Elle nécessite `act` dans le PATH et un moteur Docker en marche.
Sans aucun actrc, hugin-ci donne à act les images de runner `catthehacker/ubuntu`
épinglées par digest (`ubuntu-latest=catthehacker/ubuntu@sha256:…`) : un job
tourne toujours dans l'image avec laquelle hugin-ci a été publié, et un tag
déplacé sur Docker Hub ne change rien. Un actrc garde tes propres images ;
`hugin-ci doctor` indique lequel des deux s'applique.
Si un prérequis manque, la commande renvoie le code 2 et enregistre le motif pour chaque job.

### Cache de paquets

Avec Docker, act copie le projet sans ses dossiers ignorés par Git
(`node_modules`, `.venv`…) : l'étape d'installation du workflow retéléchargeait
donc toutes les dépendances à chaque exécution. hugin-ci monte un volume
Docker, `hugin-ci-packages`, dans les conteneurs des jobs et y dirige npm,
pnpm, Yarn, Go et pip (`npm_config_cache`, `npm_config_store_dir`,
`YARN_CACHE_FOLDER`, `GOMODCACHE`, `GOCACHE`, `PIP_CACHE_DIR`). La première
exécution le remplit, les suivantes installent depuis lui, avec ou sans
`actions/cache` (npm, pnpm, Yarn et Go aussi sans réseau une fois rempli ; pip
a toujours besoin de l'index). Il contient des builds Linux, dans Docker : rien
n'est écrit dans le projet. Rust et `--runner host` ne sont pas couverts, et une
exécution avec un job qui a son propre `container:` n'a pas de cache. Une
variable que le workflow définit dans `env:` garde sa valeur ; un actrc qui
définit `--container-options`, ou une image `runner-*` (pas root), désactive le
cache. `act: { package_cache: false }`
dans l'un des deux fichiers de configuration le désactive.
`hugin-ci act --purge-cache`, ou **Purger le cache de paquets** dans l'écran
Workflows de l'application (ou **Stockage**, qui purge aussi l'historique, le
cache des résultats et les images des runners), le vide ; la purge est refusée tant qu'un job en
cours l'utilise.

### Sans réseau

`hugin-ci act ci.yml --offline`, ou `act: { network: none }` dans
`.hugin-ci.yml` ou dans ton `config.yml` utilisateur, lance les conteneurs
des jobs avec `act --network none` : une étape ne peut ni télécharger une
dépendance ni envoyer quoi que ce soit dehors (les dépendances npm, pnpm, Yarn et Go
déjà dans le cache de paquets s'installent quand même). Chacun des deux fichiers peut
activer la coupure ; aucun ne peut la désactiver. L'application a le même
interrupteur par projet dans Workflows. La première ligne du journal indique
que le réseau est coupé, et un job qui échoue sur une erreur DNS ou de
connexion reçoit une indication qui le dit.

Ce que la coupure ne couvre pas :

- act lui-même utilise encore le réseau sur cette machine : il télécharge les
  images (une fois, puis le digest épinglé est en cache) et clone les actions
  qu'il n'a pas encore en cache (`--action-offline-mode` réutilise les autres).
- Un job avec `services:` tourne sur un réseau qu'act crée pour lui, et
  `container: options:` peut nommer son propre réseau : la coupure ne peut
  retirer ni l'un ni l'autre, donc une exécution qui sélectionne un tel job est
  refusée, avec son nom.
- Le socket Docker est monté dans le conteneur du job, comme act le fait
  toujours : une étape qui parle à Docker peut encore lancer un conteneur avec
  réseau.
- `--runner host` n'a pas de conteneur à isoler : l'exécution est refusée avec
  la raison, plutôt que lancée avec réseau.

Suivez les jobs avec `hugin-ci watch` et consultez leur sortie avec `hugin-ci logs <id>`.
Un job sans résultat est marqué comme non exécuté, même si le workflow se termine avec succès.
L’échec d’une variante de matrice entraîne celui du job. Un workflow en échec ou annulé renvoie le code 1.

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

## Vue en direct

`hugin-ci watch` actualise le terminal toutes les demi-secondes. Pour chaque
exécution en cours, la vue indique le projet, la branche, le type et le temps
écoulé, ainsi que l’état et la durée de chaque contrôle. Elle affiche aussi
les cinq dernières exécutions terminées ou interrompues. La vue exclut les
exécutions inachevées depuis plus de 24 heures. Quand la sortie est
redirigée vers un fichier ou un tube, chaque changement d’état observé donne
lieu à une ligne horodatée. Appuyez sur Ctrl-C pour quitter.

- `--project <texte>` garde les projets dont le nom contient le texte, sans
  distinction de casse.
- `--once` affiche un seul instantané et quitte, même si la sortie est redirigée.
- `--log [<préfixe>]` suit le journal d’une exécution depuis le début. Sans
  préfixe, la commande choisit l’exécution en cours la plus récente qui
  correspond au filtre, ou à défaut la dernière exécution. Si aucune ne
  correspond, elle attend la première. La sortie de chaque contrôle apparaît
  quand celui-ci se termine. La commande affiche le résultat et renvoie le
  code de sortie de l’exécution, ou 0 si elle a été ignorée ou interrompue.
  Un préfixe inconnu ou ambigu ou un journal supprimé donne le code 1.
  Utilisez `--log` et `--once` séparément.

## Interface interactive

Lancez `hugin-ci` sans argument dans un terminal (ou `hugin-ci ui`) pour ouvrir un écran au clavier, en cinq onglets :

- **Accueil** : le corbeau du logo et les derniers runs du projet.
- **Vérifier** : Entrée lance `hugin-ci verify` ; les contrôles et la sortie défilent en direct, puis *Pourquoi l’échec* liste les lignes en cause.
- **Workflows** : les fichiers de `.github/workflows` ; Entrée déplie un fichier et lance un job (avec ceux dont il a besoin), `x` lance tout le fichier, `e` change l’événement, `r` bascule entre Docker et la machine.
- **Historique** : les derniers runs ; `/` filtre par projet ou branche, `f` montre tous les runs, les échecs ou les réussis, Entrée ouvre un run et son résumé d’échec, `l` son journal.
- **En direct** : l’écran de `hugin-ci watch`.

Touches : `←`/`→`, `Tab` ou `1`–`5` changent d’onglet, `?` affiche les touches, `q` quitte (en demandant avant d’arrêter un run). Le corbeau montre l’état : il cligne de l’œil au repos, se dresse en mesure pendant un run et saute quand c’est passé ; en cas d’échec il devient rouge et l’étape du milieu de son pipeline s’éteint. Le petit corbeau en haut des autres onglets change seulement de couleur et cligne de l’œil. `a` ou `HUGIN_CI_NO_ANIM=1` coupe l’animation ; `NO_COLOR` retire les couleurs. Hors d’un terminal, ou si `CI` est défini, `hugin-ci` affiche l’aide comme avant.

## Application de bureau

La vue Direct affiche les contrôles en cours et les cinq derniers résultats.
Dans l’historique, filtrez les exécutions par résultat ou cherchez un projet ou
une branche, puis sélectionnez une exécution pour suivre son journal. Dans
Projets, ajoutez le dossier d’un dépôt et lancez une vérification pour exécuter
`hugin-ci verify`. L’application peut arrêter uniquement les vérifications
qu’elle a lancées. Cette action est encore indisponible sous Windows.

Dans **Workflows**, sélectionnez un fichier pour voir les dépendances entre
les jobs et les problèmes signalés par Actionlint. Sélectionnez un job pour
consulter ses étapes et ses diagnostics. Pour exécuter le workflow localement,
choisissez un événement, puis **Exécuter avec act**. Il faut que `act` soit
accessible dans le `PATH` et que le moteur Docker soit en cours d’exécution.
**Exécuter ce job** lance le job sélectionné et les jobs dont il a besoin,
comme `--job` ; une fois le job exécuté, **Relancer ce job** le répète.

Quand une exécution échoue, l’historique et la carte des Workflows affichent,
au-dessus du journal, un bloc **Résumé de l’échec** : les lignes d’erreur,
chacune avec son fichier source quand il est dans le projet (**Ouvrir**) et un
bouton **Copier**. Une étape en échec est titrée job · étape, et la
sélectionner l’ouvre. Le journal complet reste en dessous.

Dans **Qualité**, le graphique présente les 100 dernières analyses, avec une
courbe par profil. Une courbe s’interrompt lorsqu’un score manque ou que les
composantes ou les langages mesurés changent. Sous le graphique figurent le
détail du dernier score et le nombre de TODO/FIXME. Choisissez **Ouvrir le
rapport** pour consulter le rapport HTML s’il est disponible, ou **Lancer une
analyse** pour utiliser le profil configuré pour le projet.

L’application conserve les racines des dépôts dans le tableau `projects` du
fichier `desktop.json`, dans le répertoire de données. Le champ facultatif
`cli` accepte un chemin absolu vers l’exécutable `hugin-ci` et a priorité sur
la recherche dans le `PATH`.

Une fois Go, npm et la CLI Wails v3.0.0 installés, compilez l’application
depuis la racine du dépôt :

```sh
cd desktop
wails3 build
```

Sur macOS, l’exécutable se trouve dans `desktop/bin/hugin-ci-desktop`. Seule la
compilation sur macOS a été vérifiée.

## Commandes

| Commande | Rôle |
|---|---|
| `install [--repo] [--replace-legacy \| --keep-legacy] [--fallback] [--tools]` | Installer les hooks ; `--tools` installe aussi les outils de qualité et de sécurité manquants |
| `uninstall [--repo]` | Retirer les hooks |
| `doctor` | Vérifier Git, les hooks installés, les conflits de `core.hooksPath`, les outils de chaque langage et les outils de qualité facultatifs ; dire quoi corriger |
| `act <fichier> [--event ÉVÉNEMENT] [--job ID] [--runner docker\|host] [--offline]` | Exécuter un workflow en local, ou un job et ceux dont il a besoin, et enregistrer ses jobs |
| `act --purge-cache` | Vider le cache de paquets des exécutions de workflows |
| `storage`, `storage purge <élément>` | Afficher ce que hugin-ci et act gardent entre les exécutions ; purger `workflows`, `history`, `results` ou `images` |
| `verify` | Lancer les contrôles du push, barrière qualité comprise, sans pousser |
| `accept` | Enregistrer les dégradations de qualité actuelles dans `.hugin-ci/accepted.json`. Validez ce fichier avec un commit. |
| `scan [--profile quick\|full\|release] [--out DOSSIER] [--open]` | Analyser tout le projet et écrire un rapport qualité ; ne bloque jamais |
| `history [--limit N] [--json]`, `logs <id>` | Consulter l’historique et un journal ; `--json` ajoute ce que chaque exécution a lancé : commit, arbre modifié, versions des outils, images d’act |
| `watch [--project <texte>] [--once] [--log [<id>]]` | Suivre les exécutions locales, leurs contrôles ou un journal |
| `ui` | Ouvrir l’interface interactive (aussi `hugin-ci` seul dans un terminal) |
| `trust [--list] [--forget CHEMIN]` | Approuver les commandes que ce dépôt fait lancer aux hooks |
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

## Vérifier une version

Chaque version est signée et attestée. Depuis un dossier contenant l'archive,
`checksums.txt` et `checksums.txt.sigstore.json` :

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/Tefouet/hugin-ci/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
gh attestation verify <archive> --repo Tefouet/hugin-ci
```

La première commande vérifie que les sommes de contrôle ont été signées par le
workflow de publication de ce dépôt, la deuxième que votre archive y
correspond, la troisième la provenance du build. Sur macOS, remplacez la
deuxième commande par `shasum -a 256 --ignore-missing -c checksums.txt`. Chaque
archive est aussi livrée avec un SBOM (`*.sbom.json`, CycloneDX JSON).

## Outils téléchargés

Certaines vérifications utilisent des outils externes (OSV-Scanner, gosec,
Trivy, Hadolint). Quand l'un d'eux manque dans le projet et dans votre `PATH`,
hugin-ci peut télécharger la version épinglée depuis les releases GitHub de
l'outil. Le SHA-256 du binaire est vérifié à chaque exécution, et les outils
sont conservés dans le répertoire de données, sous `tools/`. Les hooks ne
téléchargent jamais. Si un outil ne peut pas être récupéré, la vérification est
signalée comme non exécutée.

Désactivez les téléchargements avec `tools.download: false` dans votre
configuration utilisateur, `security.offline`, ou `hugin-ci scan --no-download`.
`hugin-ci install --tools` les récupère à l'avance, et
`hugin-ci doctor --verbose` affiche la source, la licence, le SHA-256 et l'URL
de chacun. zizmor n'est pas téléchargé, car ses releases ne publient pas de
sommes de contrôle : installez-le avec Homebrew.

## Désinstallation

```sh
hugin-ci uninstall          # hooks globaux ; restaure un core.hooksPath antérieur
hugin-ci uninstall --repo   # les lignes hugin-ci ajoutées par install --repo
```

Supprimez ensuite le binaire et, si vous le souhaitez, le répertoire de
données.

## Licence

MIT, voir [LICENSE](LICENSE).
