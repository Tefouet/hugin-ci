import type { Dict } from './en.ts';

// Tout le texte de la page d'accueil, en français. Même forme que en.ts.
export const fr: Dict = {
  meta: {
    title: 'hugin-ci : votre CI, avant le push',
    description:
      'Une CI locale par hooks Git globaux. Un seul binaire vérifie chaque commit et chaque push, dans tous vos dépôts, sur votre machine.',
  },
  nav: {
    docs: 'Docs',
    github: 'GitHub',
    switchTo: 'English',
    skip: 'Aller au contenu',
    home: 'Accueil hugin-ci',
  },
  hero: {
    title: 'La CI qui passe avant le push.',
    lead:
      'Installez hugin-ci une fois et tous les dépôts de votre machine ont les mêmes contrôles. Chaque commit est scanné à la recherche de secrets. Chaque push lance vos tests, vérifie vos workflows et mesure ce que vous avez changé. Si quelque chose casse, le push s’arrête ici, avant que la CI distante ne le voie.',
    installLabel: 'Installer sur macOS ou Linux',
    otherWays: 'Windows, Go et installation manuelle',
    desktop: 'Application de bureau',
  },
  bench: {
    label:
      'Un banc d’inspection pour les commits. Chaque caisse est un commit : un scanner y cherche des secrets, une presse lance les tests, et une barrière avec une jauge de complexité ne s’ouvre que si rien ne s’est dégradé. Ensuite seulement, elle arrive sur origin.',
    scan: 'git commit · recherche de secrets',
    scanFail: 'git commit · ✗ 1 secret détecté, le commit est refusé',
    press: 'git push · go vet, go test',
    pressFail: 'git push · ✗ TestTotalWithDiscount = 1801, want 1800',
    gate: 'git push · barrière qualité, comparée au dernier push',
    gateFail: 'git push · ✗ Shipping complexité 15 > 12',
    pass: 'git push · ✓ tous les contrôles passent, main -> main',
  },
  copy: {
    button: 'Copier',
    done: 'Copié',
    failed: 'Non copié',
  },
  demo: {
    title: 'À quoi ça ressemble',
    lead: 'La vraie sortie de hugin-ci, enregistrée sur un petit projet Go. Rien n’est simulé.',
    scenes: [
      {
        id: 'commit-blocked',
        tab: 'Un secret commité',
        caption: 'Un token s’est glissé dans un fichier. Gitleaks le repère avant que le commit n’existe, et la sortie ne l’affiche jamais.',
      },
      {
        id: 'push-failed',
        tab: 'Un test cassé',
        caption: 'Une erreur d’arrondi. Le push est bloqué, et les premières lignes de l’échec remontent pour vous éviter de fouiller le log.',
      },
      {
        id: 'push-passed',
        tab: 'Corrigé',
        caption: 'Le même push après la correction. Les contrôles passent et Git continue comme d’habitude.',
      },
    ],
    replay: 'Rejouer',
    skip: 'Tout afficher',
    terminalLabel: 'Enregistrement du terminal',
    windowTitle: 'invoice — zsh',
  },
  pipeline: {
    title: 'Trois moments, vérifiés à chaque fois',
    lead: 'Pas de YAML à écrire pour chaque projet. hugin-ci regarde ce que contient le dépôt et lance ce qui s’applique.',
    stages: [
      {
        name: 'git commit',
        title: 'Les secrets restent hors de l’historique',
        body: 'Gitleaks, intégré, scanne le contenu indexé. Vos `.gitleaks.toml` et `.gitleaksignore` sont respectés, et ce qu’il trouve est masqué dans la sortie.',
      },
      {
        name: 'git push',
        title: 'Les contrôles de votre projet',
        body: 'Actionlint sur `.github/workflows`, puis les contrôles de chaque langage détecté, en parallèle : scripts Node avec votre gestionnaire de paquets, `cargo test`, `go vet` et `go test`, Ruff et pytest.',
      },
      {
        name: 'barrière qualité',
        title: 'Une barrière sur le diff, pas sur tout le code',
        body: 'Couverture, complexité, duplication, code mort et budgets, mesurés sur les lignes que ce push modifie.',
      },
    ],
  },
  gate: {
    title: 'La dette existante ne vous bloque jamais',
    lead:
      'La barrière qualité compare votre push avec ce que le dépôt distant contient déjà. Une fonction déjà trop complexe qui ne s’aggrave pas passe. Une nouvelle qui dépasse le seuil, non.',
    diffLabel: 'shipping.go, ajouté dans ce push',
    outputLabel: 'Ce que dit la barrière',
    rules: [
      { name: 'Couverture', value: '80 % des lignes modifiées' },
      { name: 'Complexité', value: '12 par fonction touchée' },
      { name: 'Duplication', value: '50 tokens' },
      { name: 'Code mort', value: 'sur les lignes modifiées' },
    ],
    accept: 'Quand la dégradation est voulue, `hugin-ci accept` l’enregistre comme une exception commitée, visible par l’équipe en revue.',
    more: 'Le fonctionnement de la barrière qualité',
  },
  desktop: {
    title: 'Les mêmes exécutions, dans une fenêtre',
    lead:
      'L’application de bureau suit les contrôles en direct, garde l’historique avec les logs complets et montre pourquoi une exécution a échoué. Dans Workflows, vous lisez les dépendances d’un job et le lancez en local avec act.',
    shots: {
      live: 'En direct : les contrôles en cours et les derniers résultats',
      history: 'Historique : chaque exécution, filtrée par résultat ou par projet',
      workflows: 'Workflows : graphe des jobs et diagnostics Actionlint',
      failure: 'Pourquoi l’échec, à côté du log',
    },
    cta: 'Compiler l’application',
    note: 'macOS pour l’instant. L’application se compile depuis les sources avec Wails tant qu’elle n’est pas publiée.',
    tray: {
      title: 'Son icône dans la barre de menus indique où en sont les choses :',
      idle: 'Au repos : rien ne tourne',
      running: 'Vérifications en cours',
      failed: 'La dernière exécution a échoué',
    },
  },
  trust: {
    title: 'Il ne fait que dire oui ou non',
    lead: 'hugin-ci se place entre vous et `git push`. Il n’agit jamais à votre place.',
    points: [
      'Il ne pousse jamais, ne commite jamais et ne réécrit jamais l’historique.',
      'Il n’écrit jamais dans un projet, sauf si vous y lancez `hugin-ci install --repo`.',
      'Les hooks n’accèdent jamais au réseau. Votre code reste sur votre machine.',
      'Il tourne à côté de Husky, Lefthook ou pre-commit, pas à leur place.',
      'Les releases sont signées avec cosign, avec un SBOM et une attestation de provenance.',
      'Un seul binaire statique pour macOS, Linux et Windows. Licence MIT.',
    ],
    verify: 'Vérifier une version',
  },
  install: {
    title: 'Installez-le une fois',
    lead: 'Le script télécharge la dernière release, la vérifie avec le SHA-256 publié et place hugin-ci dans votre dossier utilisateur. Sans sudo.',
    tabs: {
      unix: 'macOS et Linux',
      windows: 'Windows',
      go: 'Avec Go',
      manual: 'Manuelle',
    },
    goNote: 'Nécessite Go 1.26 ou plus récent.',
    manualBody: 'Téléchargez l’archive de votre plateforme sur la page des releases, vérifiez-la avec `checksums.txt` et placez `hugin-ci` dans votre `PATH`.',
    manualLink: 'Releases sur GitHub',
    steps: {
      get: 'Récupérez le binaire',
      hooks: 'Activez les hooks',
      hooksNote: 'Ne modifie que votre configuration Git globale. Tous les dépôts de cette machine sont couverts.',
      check: 'Vérifiez l’installation',
      checkNote: 'Vous dit ce qui manque et comment le corriger.',
    },
    readDocs: 'Lire la doc',
  },
  footer: {
    licence: 'Licence MIT',
    brand: 'Huginn est le corbeau de la pensée d’Odin : il survole le monde et revient dire ce qu’il a vu.',
  },
};
