# Site vitrine et doc hugin-ci : plan d'implémentation

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Un site Astro bilingue (EN racine, FR sous `/fr/`) dans `site/` : une page d'accueil immersive qui pousse à installer la CLI, une doc Starlight complète, des scripts d'installation en une commande et un déploiement GitHub Pages.

**Architecture:** Un seul projet Astro. Les pages d'accueil custom vivent dans `src/pages/index.astro` et `src/pages/fr/index.astro`. Starlight sert la doc depuis `src/content/docs/docs/**` (EN) et `src/content/docs/fr/docs/**` (FR), ce qui donne les URLs `/docs/…` et `/fr/docs/…`. Les composants de l'accueil prennent une prop `locale` et lisent leurs textes dans un dictionnaire par langue. Le JS se limite à deux îlots vanilla : le terminal et le bouton copier. `install.sh` et `install.ps1` sont à la racine du repo et testés par `go test` dans le module principal.

**Tech Stack:** pnpm 10, Astro 7.5, @astrojs/starlight 0.43, TypeScript, CSS natif (pas de Tailwind), node:test pour les tests unitaires du site, Go 1.26 pour tester les scripts d'installation, Playwright (MCP) pour la vérification visuelle.

**Spec:** `docs/superpowers/specs/2026-12-11-site-vitrine-design.md`

## Global Constraints

- Gestionnaire de paquets : **pnpm** (demande de l'utilisateur). Le lockfile `site/pnpm-lock.yaml` est commité. Dans le sandbox, préfixer avec `npm_config_cache=$TMPDIR/npm-cache` si le cache est refusé.
- `astro.config.mjs` : `site: 'https://tefouet.github.io'`, `base: '/hugin-ci'`. Tout lien interne passe par `import.meta.env.BASE_URL` : aucun `href="/…"` en dur.
- Locales Starlight : `root: { label: 'English', lang: 'en' }`, `fr: { label: 'Français', lang: 'fr' }`.
- Couleurs de marque exactes : Green `#14805e`, Mint `#6fd0a6`, Raven `#0c1d15`, Ink `#17201d`, Paper `#e9eeea`. Pas de nouveau logo, pas d'œil recoloré, pas d'ombre ni de dégradé sur le logo. Les SVG viennent de `docs/brand/` et sont copiés, pas redessinés.
- Polices auto-hébergées : Go Mono (TTF BSD de `golang.org/x/image/font/gofont/ttfs`, copiés dans `site/src/assets/fonts/` avec leur licence) pour le code, le terminal et les accents. La police de texte est au choix du builder (skill frontend-design), servie par l'API fonts d'Astro.
- Aucune affirmation absente du README. Pas de faux témoignage, de logo client ni de chiffre inventé (unslop DEC-5).
- Le contenu est lisible sans JS. Avec `prefers-reduced-motion: reduce`, aucune animation et le terminal est affiché complet. Pas d'animation au premier rendu du hero (unslop KR-15).
- Commande du hero : `curl -fsSL https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.sh | sh`. Windows : `irm https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.ps1 | iex`. Go : `go install github.com/Tefouet/hugin-ci/cmd/hugin-ci@latest`.
- Bouton app desktop : libellé « macOS · build from source » / « macOS · build depuis les sources ». Il mène à `docs/desktop-app/`. Il est défini une seule fois, dans `site/src/data/links.ts`.
- Les scripts d'installation ne lancent jamais `hugin-ci install` : ils affichent `hugin-ci install` et `hugin-ci doctor` comme étapes suivantes.
- Les actions GitHub sont épinglées par SHA avec la version en commentaire, comme dans `.github/workflows/ci.yml`.
- Messages de commit : Conventional Commits en anglais, comme l'historique (`feat(site): …`, `feat(install): …`).

## Review Focus

1. **Liens sous `/hugin-ci`** : un `href="/docs/…"` en dur marche en dev mais casse sur Pages. Couvert par `site/scripts/check-links.mjs` (Task 1), lancé sur `dist/`.
2. **Script d'install sans release publiée** (le cas actuel) : `install.sh` doit échouer avec un message clair (« no release published yet »), pas avec une erreur de `tar`. Testé dans Task 2.
3. **macOS sans `sha256sum`** : macOS n'a que `shasum -a 256`. Le script doit utiliser l'un ou l'autre. Testé dans Task 2 (PATH réduit).
4. **Terminal sur mobile (360 px)** : les longues lignes de sortie ne doivent pas élargir la page. Elles défilent dans le terminal. Vérifié dans Task 6.
5. **Bascule de langue** : depuis `/fr/` on revient sur `/`, depuis `/docs/x/` on va sur `/fr/docs/x/`. Testé par `check-links.mjs` (chaque page EN a sa jumelle FR) dans Task 8.

---

### Task 1: Ossature du site, thème et contrôle des liens

**Files:**
- Create: `site/package.json`, `site/astro.config.mjs`, `site/tsconfig.json`, `site/.gitignore`
- Create: `site/src/styles/tokens.css` (variables de marque), `site/src/styles/starlight.css` (habillage Starlight)
- Create: `site/public/favicon.svg` (copie de `docs/brand/hugin-ci-small.svg`), `site/src/assets/brand/*.svg` (copies de `docs/brand/`)
- Create: `site/src/assets/fonts/Go-Mono*.ttf`, `site/src/assets/fonts/LICENSE-gofont`
- Create: `site/src/content.config.ts`, `site/src/content/docs/docs/index.md`, `site/src/content/docs/fr/docs/index.md` (pages minimales)
- Create: `site/src/pages/index.astro`, `site/src/pages/fr/index.astro` (squelettes)
- Create: `site/scripts/check-links.mjs`, `site/tests/check-links.test.mjs`

**Interfaces:**
- Produces : les scripts pnpm `dev`, `build`, `test` (`node --test tests/`) et `check` (`astro check && node scripts/check-links.mjs dist`).
- Produces : les variables CSS `--c-green`, `--c-mint`, `--c-raven`, `--c-ink`, `--c-paper`, `--font-mono`, `--font-sans`.
- Produces : `checkLinks(distDir: string, base: string): { broken: Array<{from: string, href: string}>, missingTwins: string[] }`, exporté par `check-links.mjs` et appelé par son `main`, qui sort en code 1 si l'une des listes n'est pas vide.

- [ ] **Step 1: Write the failing tests** in `site/tests/check-links.test.mjs`, sur un `dist` factice créé dans un dossier temporaire :
  - `checkLinks` signale `{from:'index.html', href:'/hugin-ci/docs/nope/'}` quand la cible n'existe pas ;
  - il ignore les `http(s)://`, `mailto:` et les ancres `#…` seules ;
  - il signale un `href="/docs/x/"` sans le base (absent de `dist/docs/x/`) ;
  - `missingTwins` contient `docs/a/` quand `dist/docs/a/index.html` existe mais pas `dist/fr/docs/a/index.html`, et inversement.
- [ ] **Step 2:** `cd site && pnpm test`. Résultat attendu : FAIL (module absent).
- [ ] **Step 3:** Initialiser le projet avec pnpm, astro@7.5 et @astrojs/starlight@0.43. Écrire la config (site, base, locales, `customCss`, polices Go Mono en local, police de texte), les tokens et `check-links.mjs`, qui parse les `href`/`src` des `.html` avec une regex. Starlight : `title: 'hugin-ci'`, `logo` avec les SVG clair/sombre de la marque, accent sur Green/Mint, et un lien social GitHub vers `https://github.com/Tefouet/hugin-ci`.
- [ ] **Step 4:** `pnpm test && pnpm build && pnpm check`. Résultat attendu : tout passe, et `dist/hugin-ci/` n'existe pas (Astro écrit `dist/` avec des liens préfixés).
- [ ] **Step 5:** Commit `feat(site): scaffold the Astro and Starlight site`.

### Task 2: Scripts d'installation

**Files:**
- Create: `install.sh` (POSIX sh, passe `shellcheck`), `install.ps1`
- Create: `tools/install/install_test.go` (package `install_test`, module principal, donc lancé par `go test ./...` en CI sur les trois OS)

**Interfaces:**
- Produces, variables d'environnement reconnues par les deux scripts (utiles aux tests et aux miroirs) :
  - `HUGIN_CI_VERSION` (ex. `0.3.0`, sans `v`) : saute la recherche de la dernière release ;
  - `HUGIN_CI_BASE_URL` (défaut `https://github.com/Tefouet/hugin-ci/releases/download`) ;
  - `HUGIN_CI_INSTALL_DIR` (défaut `$HOME/.local/bin`, ou `$env:LOCALAPPDATA\Programs\hugin-ci` sous Windows).
- Dernière version : lire l'en-tête `Location` de `https://github.com/Tefouet/hugin-ci/releases/latest` et extraire `vX.Y.Z` (pas d'API, donc pas de limite de débit). Archive : `hugin-ci_<ver>_<os>_<arch>.tar.gz` (`.zip` sous Windows), avec os ∈ {darwin, linux, windows} et arch ∈ {amd64, arm64}. Checksums : `checksums.txt` de la même release.

- [ ] **Step 1: Write the failing tests** dans `tools/install/install_test.go`. Un `httptest.Server` sert une fausse release (une archive contenant un faux binaire `hugin-ci`, un script qui affiche `fake`, et `checksums.txt`). Le script tourne avec `HUGIN_CI_VERSION=9.9.9`, `HUGIN_CI_BASE_URL=<server>` et `HUGIN_CI_INSTALL_DIR=t.TempDir()`. Les tests sh sont sautés sous Windows, les tests ps1 sautés si `pwsh` est absent.
  - `TestInstallSh_InstallsBinary` : exit 0, `<dir>/hugin-ci` existe et est exécutable, la sortie contient `hugin-ci install` et `hugin-ci doctor` ;
  - `TestInstallSh_ChecksumMismatch` : `checksums.txt` faux, exit ≠ 0, la sortie contient `checksum`, le dossier d'install est vide ;
  - `TestInstallSh_NoRelease` : sans `HUGIN_CI_VERSION`, et avec `HUGIN_CI_LATEST_URL` (variable de test, défaut : l'URL `releases/latest`) pointant vers une page 404, exit ≠ 0 et la sortie contient `no release`;
  - `TestInstallSh_ShasumOnly` : PATH réduit à un dossier de liens vers `sh, uname, tar, mkdir, chmod, mv, rm, curl, shasum, grep, sed, awk, cat` (sans `sha256sum`), l'installation réussit (sauté si `shasum` est absent) ;
  - `TestInstallSh_WarnsWhenNotOnPath` : la sortie contient le dossier d'install et `PATH` ;
  - `TestInstallPs1_InstallsBinary` et `TestInstallPs1_ChecksumMismatch` : les équivalents avec `pwsh -NoProfile -File install.ps1` et une archive zip.
- [ ] **Step 2:** `go test ./tools/install/ -v`. Résultat attendu : FAIL (scripts absents).
- [ ] **Step 3:** Écrire `install.sh` et `install.ps1`. Téléchargement dans un dossier temporaire supprimé à la sortie (`trap`), aucune écriture hors de `HUGIN_CI_INSTALL_DIR`, pas de sudo.
- [ ] **Step 4:** `go test ./tools/install/ -v && shellcheck install.sh && go vet ./...`. Résultat attendu : PASS (les tests ps1 sont SKIP en local sans pwsh et tournent en CI Windows).
- [ ] **Step 5:** Commit `feat(install): add one-line install scripts with checksum verification`.

### Task 3: Captures réelles de la CLI

**Files:**
- Create: `site/src/data/demo/commit-blocked.txt`, `push-failed.txt`, `push-passed.txt` (sortie réelle, sans codes ANSI)
- Create: `site/src/data/demo/README.md` (comment les régénérer)

- [ ] **Step 1:** `go build -o $TMPDIR/hugin-ci ./cmd/hugin-ci`. Dans un repo jetable sous le scratchpad, avec un petit module Go, utiliser `$TMPDIR/hugin-ci verify` et les hooks (installés avec `--repo` dans ce repo jetable uniquement, jamais en global) pour obtenir trois situations :
  1. un commit contenant une fausse clé AWS de test (`AKIA…EXAMPLE` ne suffit peut-être pas : utiliser une valeur que Gitleaks détecte, puisque la sortie la masque) ;
  2. un push dont un test Go échoue, avec le bloc « Why it failed: » ;
  3. le même push corrigé, qui passe.
- [ ] **Step 2:** Enregistrer chaque sortie avec `NO_COLOR=1`. Remplacer les chemins personnels par `~/code/demo`. Préfixer chaque commande tapée par `$ ` sur sa propre ligne. Ne rien inventer : si une sortie diffère de ce que la spec imagine, c'est la sortie qui fait foi.
- [ ] **Step 3:** Commit `feat(site): record real CLI output for the homepage demo`.

### Task 4: Système de page d'accueil (layout, i18n, en-tête, pied de page)

**Files:**
- Create: `site/src/i18n/en.ts`, `site/src/i18n/fr.ts`, `site/src/i18n/index.ts`
- Create: `site/src/data/links.ts`
- Create: `site/src/layouts/Home.astro`, `site/src/components/SiteHeader.astro`, `site/src/components/SiteFooter.astro`
- Test: `site/tests/i18n.test.mjs`

**Interfaces:**
- Produces : `type Locale = 'en' | 'fr'`, `t(locale: Locale): Dict` (où `Dict` est le type de `en.ts`, que `fr.ts` doit satisfaire), et `localePath(locale: Locale, path: string): string`, qui renvoie un chemin préfixé par base et par `fr/` si besoin.
- Produces : `links.ts` exporte `installCommands: { sh: string; ps1: string; go: string }`, `desktopApp: { href: string; label: Record<Locale, string> }`, `repo`, `releases`.
- Produces : `<Home locale title description>` avec `<slot/>`. Il porte les métadonnées OG et `hreflang`, `<ClientRouter />` et l'en-tête (logo, Docs, GitHub, bascule EN/FR).

- [ ] **Step 1: Write the failing tests** : `en` et `fr` ont exactement les mêmes clés, en profondeur, et aucune valeur vide. `localePath('fr','docs/install/')` vaut `'/hugin-ci/fr/docs/install/'`, et `localePath('en','')` vaut `'/hugin-ci/'`. Les tests importent le TS via `node --experimental-strip-types`, ou en gardant ces modules en `.mjs` avec JSDoc, au choix du builder.
- [ ] **Step 2:** `pnpm test`. Résultat attendu : FAIL.
- [ ] **Step 3:** Implémenter. Le skill **frontend-design** et les règles unslop (topic `interface`) s'appliquent : fond Ink/Raven, texte Paper, accents Mint. Le vert sert aux états de succès, pas à la décoration.
- [ ] **Step 4:** `pnpm test && pnpm build && pnpm check`. Résultat attendu : PASS.
- [ ] **Step 5:** Commit `feat(site): add the homepage layout, header and i18n`.

### Task 5: Hero, installation et bouton copier

**Files:**
- Create: `site/src/components/Hero.astro`, `site/src/components/InstallSection.astro`, `site/src/components/CopyCommand.astro`, `site/src/scripts/copy.ts`
- Modify: `site/src/pages/index.astro`

**Interfaces:**
- Consumes : `installCommands`, `desktopApp`, `t`, `localePath`.
- Produces : `<CopyCommand command={string} label={string} />`. Le bouton est un vrai `<button>` qui annonce « Copied » via `aria-live`. Sans JS, la commande reste sélectionnable.

- [ ] **Step 1:** Hero : symbole corbeau et pipeline, titre, sous-titre, `CopyCommand` avec la commande sh, CTA secondaire « Desktop app » vers `desktopApp`. Section Install : onglets macOS/Linux (sh), Windows (ps1), Go et Manual (lien vers les releases et la doc Verify a release), puis les étapes `hugin-ci install` et `hugin-ci doctor`. Les onglets sont accessibles (`role="tablist"`, flèches clavier) et tous les panneaux sont visibles sans JS.
- [ ] **Step 2:** `pnpm build && pnpm check`, puis Playwright : clic sur copier → le presse-papier contient la commande exacte du hero.
- [ ] **Step 3:** Commit `feat(site): add the hero and install section`.

### Task 6: Terminal rejoué

**Files:**
- Create: `site/src/scripts/transcript.ts`, `site/src/scripts/terminal-player.ts`, `site/src/components/TerminalDemo.astro`
- Test: `site/tests/transcript.test.mjs`

**Interfaces:**
- Consumes : les fichiers de Task 3 (import `?raw`).
- Produces : `parseTranscript(text: string): Array<{ kind: 'cmd' | 'out'; text: string }>`. Une ligne commençant par `$ ` donne un `cmd` sans le préfixe, toute autre ligne donne un `out`, et les lignes vides sont gardées. Également `statusOf(line: string): 'pass' | 'fail' | 'neutral'`, qui détecte les marqueurs réels de la sortie (Task 3) pour la couleur.

- [ ] **Step 1: Write the failing tests** : `parseTranscript("$ git push\nok\n\n")` vaut `[{kind:'cmd',text:'git push'},{kind:'out',text:'ok'},{kind:'out',text:''}]`. `statusOf` renvoie `fail` et `pass` sur une ligne réelle de chaque type copiée depuis les captures.
- [ ] **Step 2:** `pnpm test`. Résultat attendu : FAIL.
- [ ] **Step 3:** Implémenter. Le HTML rendu côté serveur contient la transcription complète, en trois scènes (commit bloqué, push échoué, push passé). Le player ne s'active qu'au premier passage dans l'écran (`IntersectionObserver`). Il tape les `cmd` caractère par caractère (≈35 ms) et affiche les `out` ligne par ligne (≈60 ms). Il propose les boutons Rejouer et Passer, et ne fait rien si `prefers-reduced-motion` est actif. Le terminal a une largeur maximale et un `overflow-x: auto`.
- [ ] **Step 4:** `pnpm test && pnpm build`, puis Playwright à 360 px de large : `document.documentElement.scrollWidth <= 360`.
- [ ] **Step 5:** Commit `feat(site): replay real hugin-ci output in a terminal`.

### Task 7: Sections pipeline, quality gate, app desktop et confiance

**Files:**
- Create: `site/src/components/Pipeline.astro`, `site/src/components/QualityDiff.astro`, `site/src/components/DesktopApp.astro`, `site/src/components/Trust.astro`
- Create: `site/src/assets/app/{live,history,workflows,why-it-failed}.png`
- Modify: `site/src/pages/index.astro`

- [ ] **Step 1:** Pipeline : les trois segments du logo. Chaque segment s'allume quand il entre dans l'écran, avec `animation-timeline: view()` sous `@supports`, sinon il est déjà allumé. Il porte les contenus du tableau « What runs when » du README.
- [ ] **Step 2:** QualityDiff : un faux diff en Go Mono, où les lignes `+` sont mesurées et les lignes de contexte (la dette existante) restent neutres. Il est accompagné d'un exemple de message d'échec réel (fichier:ligne, valeur, seuil), tiré de la sortie de `hugin-ci verify` sur un dépassement de complexité dans le repo jetable de Task 3.
- [ ] **Step 3:** Captures de l'app : **demander à l'utilisateur** de lancer `desktop/bin/hugin-ci.app` (le sandbox bloque `open`) et de déposer quatre captures dans `site/src/assets/app/`. On ne publie pas d'image factice : tant qu'elles manquent, la section n'est pas rendue (condition sur l'existence des fichiers via `import.meta.glob`).
- [ ] **Step 4:** Trust : les garanties de la spec (jamais de push, de commit ni de réécriture, rien sur le réseau, écrit dans un projet seulement avec `install --repo`), plus releases signées cosign, SBOM, provenance, binaire statique et MIT. C'est du texte et une liste, pas une grille de cartes à icônes (unslop DEC-8).
- [ ] **Step 5:** `pnpm build && pnpm check`. Résultat attendu : PASS. Commit `feat(site): add pipeline, quality gate, desktop and trust sections`.

### Task 8: Page d'accueil FR

**Files:**
- Modify: `site/src/pages/fr/index.astro`, `site/src/i18n/fr.ts`

- [ ] **Step 1:** `fr/index.astro` compose les mêmes composants avec `locale="fr"`. Le texte FR est écrit pour un dev francophone, pas calqué mot à mot. La démo du terminal garde la sortie réelle (la CLI affiche son texte dans la langue du système, donc une capture FR se fait avec `LANG=fr_FR.UTF-8` si la CLI la prend en charge, en vérifiant dans `internal/i18n`).
- [ ] **Step 2:** `pnpm test && pnpm build && pnpm check`. Résultat attendu : PASS, `missingTwins` vide pour `/` et `/fr/`. Commit `feat(site): add the French homepage`.

### Task 9: Doc anglaise

**Files:**
- Create: `site/src/content/docs/docs/**.md`, une page par entrée ci-dessous
- Modify: `site/astro.config.mjs` (sidebar, avec les `translations` FR des libellés)

Pages (slug → section source de `README.md`) :
- Getting started : `install` (Install + scripts de Task 2 + vérif cosign), `what-runs-when`, `uninstall`, `migrating-from-outils-ci`
- Quality gate : `quality-gate` (Quality gate + règles + dead code + new files + What "changed" means), `quality-gate/accepting`, `quality-gate/configuration`
- Scan : `scan`, `scan/profiles`, `scan/reports`, `scan/hotspots`, `scan/flaky-tests`, `scan/score`, `scan/configuration`
- Guides : `run-workflows-locally` (avec Without network), `bypass`, `commands-approval`, `history-and-logs`, `live-view`, `interactive-screen`
- `desktop-app`
- Reference : `configuration`, `commands`, `downloaded-tools`, `verify-a-release`
- `index` : une vue d'ensemble courte avec des liens

- [ ] **Step 1:** Rédiger chaque page à partir du README : tout le contenu technique est conservé, les blocs denses sont découpés et des titres sont ajoutés. Composants Starlight (`Aside`, `Tabs`, `Steps`) là où ils aident. Rien d'inventé : chaque option, valeur par défaut et commande se retrouve dans le README ou dans `hugin-ci --help`.
- [ ] **Step 2:** `pnpm build && pnpm check`. Résultat attendu : PASS. `missingTwins` signale les pages FR manquantes, ce qui est normal jusqu'à Task 10 : lancer `node scripts/check-links.mjs dist --no-twins` à cette étape.
- [ ] **Step 3:** Commit `docs(site): write the English documentation`.

### Task 10: Doc française

**Files:**
- Create: `site/src/content/docs/fr/docs/**.md`, les mêmes slugs que Task 9

- [ ] **Step 1:** Adapter chaque page à partir de `README.fr.md` (même découpage, mêmes slugs).
- [ ] **Step 2:** `pnpm build && pnpm check`. Résultat attendu : PASS, `missingTwins` vide.
- [ ] **Step 3:** Commit `docs(site): write the French documentation`.

### Task 11: Déploiement

**Files:**
- Create: `.github/workflows/site.yml`
- Modify: `README.md`, `README.fr.md` (un lien vers le site sous le titre et la commande d'installation en une ligne dans « Install »)

- [ ] **Step 1:** Workflow déclenché par `push` sur `main` avec `paths: ['site/**', '.github/workflows/site.yml']`, et par `workflow_dispatch`. Permissions `contents: read`, `pages: write`, `id-token: write`. Job `build` : checkout, `pnpm/action-setup`, `withastro/action` avec `path: site`, puis `pnpm test` et `pnpm check` avant l'upload. Job `deploy` : `actions/deploy-pages`. Toutes les actions sont épinglées par SHA (récupérer les SHA des tags actuels avec `git ls-remote`).
- [ ] **Step 2:** `actionlint .github/workflows/site.yml` (ou `go run ./cmd/hugin-ci verify`, qui l'inclut). Résultat attendu : aucune erreur.
- [ ] **Step 3:** Commit `ci(site): deploy the site to GitHub Pages`.

### Task 12: Relecture humaine des textes et vérification finale

- [ ] **Step 1:** Lancer le skill **unslop:audit** sur `site/` (topics copy, interface, process). Corriger les tics d'écriture IA (formules creuses, triplets, tirets cadratins en série, « seamless », « supercharge », « Not just X, it's Y ») et les écarts d'interface signalés.
- [ ] **Step 2:** `pnpm build && pnpm preview`, puis avec Playwright sur `/hugin-ci/` et `/hugin-ci/fr/` :
  - captures en 1440 et 390 px ;
  - `prefers-reduced-motion: reduce` : terminal complet et aucune animation ;
  - JS désactivé : tout le contenu est visible et les commandes sont lisibles ;
  - la navigation vers `docs/install/` et la bascule de langue fonctionnent ;
  - la console ne contient aucune erreur.
- [ ] **Step 3:** `pnpm test && pnpm check && go test ./tools/install/`. Résultat attendu : PASS. Commit `chore(site): polish copy and fix review findings`.
