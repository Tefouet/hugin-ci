---
title: Barrière qualité
description: Ce que la barrière qualité mesure sur les lignes modifiées par un push, et quand elle bloque.
---

Avant chaque push, une barrière qualité mesure **ce que le push change**, et non tout le projet. C’est le dernier contrôle de `git push` et de `hugin-ci verify`.

La dette déjà présente ne bloque jamais : une fonction déjà trop complexe qui n’empire pas passe, et un bloc déjà dupliqué aussi. Pour mesurer tout le projet, utilisez [`hugin-ci scan`](/hugin-ci/fr/docs/scan/).

## Règles

| Règle | Bloque quand | Défaut | Outil |
|---|---|---|---|
| Couverture | les lignes modifiées sont couvertes sous le seuil | 80 % | Go : intégré. Autres langages : un rapport de couverture existant (voir [Couverture](#couverture)) |
| Complexité | une fonction modifiée dépasse la complexité cyclomatique | 12 | Go : intégré. Autres langages : [lizard](https://github.com/terryyin/lizard) |
| Duplication | un bloc de code modifié en duplique un autre | 50 jetons | intégré |
| Code mort | une ligne modifiée tombe sur un élément inutilisé (Go : n’importe où dans le corps d’une fonction ou méthode inutilisée) | activé | Go : `deadcode`. JS/TS : `knip`, en dépendance de développement du projet. Python : `vulture` |
| Budgets | un budget de fichiers ou de durée des tests est dépassé | aucun | intégré |

Un échec indique `fichier:ligne`, le symbole, la valeur mesurée et le seuil, puis comment corriger ou lancer `hugin-ci accept` (voir [Accepter une dégradation](/hugin-ci/fr/docs/quality-gate/accepting/)). Les seuils se règlent dans la [configuration](/hugin-ci/fr/docs/quality-gate/configuration/).

## Couverture

En Go, la couverture est intégrée : hugin-ci ajoute `-coverprofile` à `go test`, dans un dossier temporaire hors du dépôt.

Pour les autres langages, hugin-ci lit un rapport existant. Il cherche :

- `coverage/lcov.info` ;
- `lcov.info` ;
- `coverage.xml` ;
- `cobertura.xml` ;
- `coverage/cobertura-coverage.xml` ;
- ou les fichiers listés dans `quality.coverage_reports`.

Un rapport n’est pas utilisé s’il est plus ancien que l’exécution, illisible, ou configuré mais absent. La couverture est alors *non exécutée*, avec ce rapport nommé, même si un autre rapport a été chargé.

### Nouveaux fichiers sans test

Un fichier source JS/TS ou Python modifié qu’aucun rapport de couverture chargé ne mentionne n’a jamais été mesuré. Ses lignes de code comptent comme non couvertes au lieu d’être ignorées par la barrière qualité.

Un fichier qu’un rapport nomme sans ligne instrumentée (TypeScript de types seuls, Python réduit à des docstrings) est connu, pas non testé. Les fichiers `.d.ts` ne comptent jamais.

La règle ne s’applique que si un rapport de ce langage est chargé et que tous les rapports le sont. Si un rapport est inutilisable (périmé, absent, illisible), elle est ignorée et ce rapport est nommé comme *non exécuté*.

Elle ne s’applique jamais :

- à Go, puisqu’un profil Go liste déjà les paquets sans test à 0 % ;
- aux fichiers de test : `*.test.*`, `*.spec.*`, `test_*.py`, `*_test.py`, ou un dossier `test`, `tests` ou `__tests__` ;
- aux chemins de `quality.ignore`.

Listez dans `quality.ignore` les fichiers qu’un outil de couverture exclut volontairement.

### Chemins relatifs dans les rapports

Un chemin relatif d’un rapport (un chemin `SF:` lcov ou une `<source>` Cobertura) est cherché dans le dossier du rapport, puis dans chaque dossier parent jusqu’à la racine du dépôt. Le premier où le fichier existe l’emporte ; à défaut, c’est la racine.

Ainsi, `web/coverage/lcov.info` écrit par Jest ou Vitest lancé dans `web/` (`SF:src/a.js`) mesure `web/src/a.js`.

## Code mort

En Go, une modification n’importe où dans une fonction ou une méthode inutilisée compte, pas seulement sur sa ligne de déclaration. Quelques limites :

- `deadcode` ne signale que les fonctions et les méthodes : les types, var et const Go inutilisés ne sont pas vérifiés.
- `deadcode` mesure ce qui est atteignable depuis une fonction `main`. Il ne s’applique donc qu’à un module qui a un `package main` (un fichier suivi, hors test et hors `testdata`). Dans une bibliothèque Go, la barrière qualité indique que le code mort Go n’est pas mesuré, sans le marquer *non exécuté* ni demander l’outil.
- Les éléments JS/TS et Python ne comptent que sur leur ligne de déclaration.
- Un élément devenu mort parce que son dernier appelant a été supprimé ailleurs n’est pas détecté, puisque l’élément lui-même n’a pas changé.

## Ce que « modifié » veut dire

Le diff va d’une base à l’**arbre de travail**. La base est la première de ces valeurs qui existe :

1. **Le sha que le dépôt distant possède déjà** pour la branche poussée, si ce commit existe en local et est un ancêtre de `HEAD`. `hugin-ci verify` et `hugin-ci accept` ne poussent rien : ils prennent sa copie locale, la branche de suivi distante que `git push` mettrait à jour (`@{push}`), sinon la branche amont (`@{upstream}`) si elle est un ancêtre de `HEAD`. Ils mesurent alors depuis la même base que le push, à la date de votre dernier fetch.
2. **Le merge-base de `HEAD`** avec `origin/HEAD`, puis `origin/main`, puis `origin/master` (le premier qui existe). Après un rebase suivi d’un force-push, l’ancien sommet distant n’est plus un ancêtre de `HEAD` : ce point de bifurcation est utilisé, et les commits de main ne sont pas comptés comme les vôtres.
3. **Le merge-base de `HEAD` avec ce sha distant**, s’il n’existe aucune référence `origin` à comparer.
4. **Aucune base** : les seuils absolus s’appliquent alors à tout le code.

Sur un push qui crée la branche sur le dépôt distant, comme le premier push vers un dépôt neuf et vide, le contrôle est ignoré à la place du cas 4 (« rien à comparer »), même avec `strict: true` : tout le projet n’est pas ce que le push change. Lancez `hugin-ci scan` pour le mesurer.

### Références poussées et fichiers écartés

La barrière ne s’applique qu’à la référence poussée qui correspond à `HEAD`. Toute autre référence poussée affiche « barrière qualité non exécutée : branche non extraite » et n’est jamais bloquée, même avec `strict: true`.

Les fichiers qui correspondent à `quality.ignore` sont écartés. Par défaut : `vendor/**`, `node_modules/**`, `**/testdata/**`, `**/*.min.js`.

## Outils facultatifs

hugin-ci n’installe ces outils que sur demande. `hugin-ci doctor` suggère ceux qui s’appliquent au dépôt :

| Outil | Commande suggérée |
|---|---|
| lizard | `pipx install lizard` |
| deadcode | `go install golang.org/x/tools/cmd/deadcode@latest` (seulement pour un module Go qui a un `package main`) |
| knip | `npm install --save-dev knip` |
| vulture | `pipx install vulture` |

`hugin-ci install --tools` installe les hooks, puis lizard, deadcode et vulture s’ils sont absents du `PATH`, avec pipx, ou uv si seul uv est installé. deadcode n’est installé que si Go l’est. knip appartient à chaque projet : la commande affiche la ligne qui l’ajoute avec le gestionnaire de paquets du projet. Dans l’application, l’écran Qualité a un bouton Installer à côté de chaque outil manquant.

### Outils de sécurité

Les outils de sécurité suivent les mêmes règles. `doctor` suggère ceux qui s’appliquent :

- gosec pour Go ;
- bandit pour Python ;
- hadolint pour un Dockerfile ;
- zizmor pour les workflows ;
- osv-scanner ou Trivy pour un fichier de verrouillage.

`install --tools` les installe après les outils de qualité :

- gosec et osv-scanner avec `go install` ;
- bandit et semgrep avec pipx ou uv ;
- Trivy, hadolint et zizmor avec Homebrew. Sans brew, il affiche le site de chaque outil.

Certains de ces outils peuvent aussi être téléchargés dans une version épinglée : voir [Outils téléchargés](/hugin-ci/fr/docs/downloaded-tools/).

## « Non exécuté » et `strict`

Un outil ou un rapport absent met la mesure concernée en *non exécuté*, avec la raison. Par exemple :

- pas de lizard pour un fichier Python ;
- pas de rapport de couverture ;
- un glob de budget qui ne correspond à rien.

Cela ne bloque pas, sauf avec `strict: true`. Les dégradations, elles, bloquent toujours.

Si la barrière elle-même échoue (fichier d’exceptions corrompu, erreur Git, ou `timeout` atteint), le push est bloqué.
