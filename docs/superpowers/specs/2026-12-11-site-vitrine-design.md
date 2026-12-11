# Site vitrine et documentation de hugin-ci : design

Date : 2026-12-11

## Intention

hugin-ci n'a pour l'instant que deux README (EN et FR, environ 40 Ko chacun).
On veut un site public qui **donne envie aux développeurs d'installer la CLI ou
de télécharger l'app desktop**, avec à côté une documentation détaillée qu'on
peut parcourir et dans laquelle on peut chercher.

Le site doit être immersif, et ses textes doivent sonner humains : ni ton
marketing creux, ni tics d'écriture générée.

## Public et succès

- **Public :** des développeurs qui poussent du code sur GitHub, sous macOS,
  Linux ou Windows, et qui en ont assez d'attendre la CI distante pour découvrir
  un test cassé ou un secret commité.
- **Succès :** le visiteur copie la commande d'installation, ou clique sur le
  téléchargement de l'app. Toute la page d'accueil mène à ces deux actions.

## Objectifs, non-objectifs, anti-objectifs

**Objectifs**
- Une page d'accueil immersive qui montre le produit en action au lieu de le
  décrire.
- Une documentation complète, découpée en pages et consultable avec une
  recherche, qui couvre tout ce que couvre le README.
- Un site bilingue EN/FR.
- Un déploiement automatique sur GitHub Pages.

**Non-objectifs**
- Pas de blog, pas d'analytics, pas de newsletter, pas de formulaire.
- Pas de publication de l'app desktop : c'est un chantier séparé.

**Anti-objectifs** (ce qui ferait échouer le site même s'il fonctionne)
- Un look de template SaaS générique : dégradés violets, grille de six cartes
  avec icônes, « Supercharge your workflow ».
- Des promesses que le produit ne tient pas, ou de fausses preuves : faux
  témoignages, logos de clients, chiffres inventés.
- Une immersion qui gêne la lecture : animation au premier rendu qui retarde le
  contenu, scroll piraté, rien pour `prefers-reduced-motion`.
- Un site lourd : la page d'accueil doit rester rapide et lisible sans
  JavaScript.

## Contraintes

- **Astro**, demandé explicitement.
- **Identité existante** dans `docs/brand/README.md` : à respecter, sans
  inventer de nouveau logo.
  - Couleurs : Green `#14805e`, Mint `#6fd0a6`, Raven `#0c1d15`, Ink `#17201d`,
    Paper `#e9eeea`.
  - Fichiers SVG fournis (logo, symbole, corbeau seul).
  - Règles d'usage : ne pas recolorer l'œil, pas d'ombre ni de dégradé sur le
    logo, ne pas séparer le corbeau de son pipeline dans le symbole complet.
  - Le nom est en Go Mono Bold, déjà vectorisé dans les SVG.
- **L'app desktop n'est pas publiée.** La release (GoReleaser) ne produit que
  la CLI, et l'app se compile depuis les sources (`wails3 build`, macOS
  seulement). Le bouton de téléchargement de l'app doit le dire honnêtement.
- **Pas de Homebrew ni de Scoop** : les deux sont commentés dans
  `.goreleaser.yaml`. Les vraies méthodes d'installation sont l'archive des
  releases et `go install github.com/Tefouet/hugin-ci/cmd/hugin-ci@latest`.
- **Les releases sont signées** (cosign keyless, SBOM CycloneDX, attestation de
  provenance). C'est un vrai argument de confiance, à montrer.
- **Ce que le produit garantit, et donc ce qu'on peut affirmer :** il ne pousse
  jamais, ne commite jamais, ne réécrit jamais l'historique, n'envoie rien sur
  le réseau, et n'écrit dans un projet que si on lance `install --repo`.

## Approches envisagées

- **A. Astro sur mesure pour la vitrine, Starlight pour la doc (retenue).**
  Toute la vitrine est en Astro custom. La doc passe par Starlight (le thème
  officiel d'Astro pour la doc), habillé aux couleurs de hugin-ci. On récupère
  ainsi la recherche, la navigation, l'i18n et l'accessibilité. Le prix : la
  doc est une deuxième source à côté du README.
- **B. Tout sur mesure, doc comprise.** L'immersion va jusque dans la doc, mais
  il faut reconstruire recherche, navigation et i18n. C'est beaucoup plus de
  travail, pour une doc souvent moins bonne.
- **Écartée : générer la doc depuis le README au build.** Elle n'a pas été
  proposée, car le README est un seul long fichier : le découper
  automatiquement donnerait des pages mal titrées et une navigation pauvre.

L'utilisateur a choisi **A**.

## Décisions prises

- Le site vit dans un dossier **`site/`** à la racine du repo. Il est isolé du
  module Go et du frontend desktop.
- Il est **déployé sur GitHub Pages** par un workflow
  `.github/workflows/site.yml`, déclenché par un push sur `main` qui touche
  `site/**`. URL : `https://tefouet.github.io/hugin-ci/`. Le `base` d'Astro
  vaut donc `/hugin-ci`.
- **Starlight** sert la doc sous `/docs/…`.
- Les textes sont relus avec le skill **unslop**, l'équivalent installé d'un
  « humanizer ».
- **Installation en une commande par script** (choix de l'utilisateur, option
  b). On ajoute à la racine du repo `install.sh` (macOS/Linux) et
  `install.ps1` (Windows). Chaque script :
  - détecte l'OS et l'architecture ;
  - récupère la dernière release via `releases/latest` (l'API GitHub, ou la
    redirection de `/releases/latest`) pour en lire la version ;
  - télécharge l'archive `hugin-ci_<version>_<os>_<arch>` ;
  - **vérifie le SHA-256** avec `checksums.txt` et refuse d'installer si ça ne
    correspond pas ;
  - installe le binaire dans `~/.local/bin` (ou le `%LOCALAPPDATA%` équivalent)
    sans sudo, et dit s'il n'est pas sur le `PATH` ;
  - n'exécute **pas** `hugin-ci install` tout seul : il affiche les deux
    commandes suivantes. Le script ne doit pas modifier la config Git
    globale sans que l'utilisateur le demande, conformément à l'esprit du
    produit.

  Le hero affiche `curl -fsSL https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.sh | sh`.
  Les onglets proposent Windows (`irm …/install.ps1 | iex`), Go
  (`go install …@latest`) et le téléchargement manuel. Le nommage des
  archives dans `.goreleaser.yaml` ne change pas, puisque le script lit la
  version. La doc Install explique comment vérifier la signature cosign pour
  qui veut aller plus loin.

## Proposition pour ce qui reste ouvert (décisions de Claude, à corriger)

### Langues
L'anglais est la langue par défaut, à la racine. Le français est servi sous
`/fr/`. **Raison :** le public dev est international et le README principal
est en anglais. Le contenu FR s'appuie sur `README.fr.md` : c'est une
adaptation, pas une traduction automatique.

### Page d'accueil : déroulé
Ambiance « nuit » : fond Ink/Raven, accents Mint, texte Paper. Le corbeau
Huginn est l'unique personnage. Dans le mythe, il survole le monde et revient
dire ce qu'il a vu ; le site raconte la même chose pour les commits.

1. **Hero.** Le symbole du corbeau sur son pipeline. Titre court, centré sur le
   bénéfice. Exemple de ton : « Your CI runs before you push. » La commande
   d'installation est copiable en un clic. CTA secondaire : « Desktop app ».
   Le contenu est visible immédiatement, sans animation d'entrée.
2. **Le push qui n'est pas parti.** Un terminal rejoue une vraie séquence :
   `git commit` puis un secret détecté et bloqué, ensuite `git push`, les
   checks qui tournent en parallèle, un échec avec le bloc « Why it failed: »,
   la correction, et enfin le push accepté. Le texte affiché reprend la sortie
   réelle de la CLI (à relever en lançant le binaire). L'animation démarre
   quand le terminal entre dans l'écran, et un bouton permet de la rejouer.
3. **Commit → push → quality gate.** Le pipeline à trois segments du logo sert
   de colonne vertébrale. Au scroll, chaque segment s'allume et révèle ce qui
   tourne à cette étape (Gitleaks, Actionlint et les langages, puis le quality
   gate). Le tableau « What runs when » du README sert de source.
4. **Le quality gate ne juge que ton diff.** C'est le point différenciant : la
   dette existante ne bloque jamais. Un diff visuel montre quelles lignes
   modifiées comptent.
5. **L'app desktop.** De vraies captures : Live, History, Workflows avec
   « Run with act », « Why it failed ». Le bouton mène à la page de doc
   Desktop app (build depuis les sources) avec le libellé « macOS · build from
   source », et non aux releases, où il n'y a pas d'app à télécharger. Quand
   l'app sera publiée, il suffira de changer ce lien et ce libellé, définis à un
   seul endroit.
6. **Confiance.** Les garanties citées dans les contraintes, plus les releases
   signées, le SBOM, le binaire statique sans CGO et la licence MIT. La section
   est formulée sobrement et peut renvoyer à la doc « Verify a release ».
7. **Installation.** Des onglets macOS, Linux, Windows et Go, puis
   `hugin-ci install` et `hugin-ci doctor`. Le dernier CTA renvoie vers la doc.

### Doc : découpage
Les sections du README deviennent des pages, groupées dans la barre latérale :

- **Getting started :** Install, What runs when, Uninstall, Migrating from
  outils-ci
- **Quality gate :** Overview and rules, Accepting a degradation, Configuration
- **Scan :** Profiles, Reports and summary, Hotspots, Flaky tests, Score
- **Guides :** Run a workflow locally (act, sans réseau), Bypass, Commands
  approval, History and logs, Live view, Interactive screen
- **Desktop app**
- **Reference :** Configuration (`.hugin-ci.yml`), Commands, Downloaded tools,
  Verify a release

Le contenu des pages reprend fidèlement le README, sans affirmations ajoutées.
Il est réorganisé et complété d'exemples là où le README est dense.

### Technique d'immersion
Astro, CSS (scroll-driven animations quand le navigateur les supporte, avec un
repli) et un peu de JS vanilla dans des îlots, uniquement pour le terminal et
le bouton copier. Les View Transitions d'Astro servent à la navigation entre
pages. Pas de WebGL ni de bibliothèque d'animation lourde. Tout
mouvement est désactivé avec `prefers-reduced-motion`.

### Traduction
Toutes les pages de doc existent en FR dès le lancement, sans repli sur
l'anglais.

### Calendrier
Il n'existe encore aucune release (ni tag ni release sur GitHub). Le site, les
scripts et le workflow Pages se construisent maintenant. La mise en ligne
publique attend la première release taguée, sans quoi le script
d'installation n'aurait rien à télécharger. Le propriétaire doit aussi régler
Pages sur la source « GitHub Actions ».

### Typographie
Go Mono pour le code, le terminal et les accents, ce qui reste cohérent avec le
logo. Une sans-serif lisible pour le texte courant, au choix du builder en
suivant le skill de design. Les polices sont auto-hébergées.

## Laissé au builder
- Le choix exact de la police de texte et l'échelle typographique.
- La forme du diff visuel du quality gate.
- La façon de produire les captures de l'app desktop : lancer l'app, ou lancer
  le frontend Vite avec des données de démonstration.
- Les métadonnées SEO et Open Graph, avec une image OG tirée de la marque.
- Les tests : le build Astro passe, les liens internes sont valides, et une
  vérification visuelle dans un navigateur est faite.
