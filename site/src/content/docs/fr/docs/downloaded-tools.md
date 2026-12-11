---
title: Outils téléchargés
description: Quand et comment hugin-ci télécharge des versions épinglées d’outils externes, et comment l’en empêcher.
---

Certaines vérifications utilisent des outils externes : OSV-Scanner, gosec, Trivy, Hadolint. Quand l’un d’eux manque dans le projet et dans votre `PATH`, hugin-ci peut télécharger la version épinglée depuis les releases GitHub de l’outil.

- Le SHA-256 du binaire est vérifié à chaque exécution.
- Les outils sont conservés dans le [répertoire de données](/hugin-ci/fr/docs/history-and-logs/#emplacement), sous `tools/`.
- Les hooks ne téléchargent jamais.
- Si un outil ne peut pas être récupéré, la vérification est signalée comme non exécutée.

zizmor n’est pas téléchargé, car ses releases ne publient pas de sommes de contrôle : installez-le avec Homebrew.

## Désactiver les téléchargements

Au choix :

- `tools.download: false` dans votre configuration utilisateur ;
- `security.offline` ;
- `hugin-ci scan --no-download`.

```yaml
tools:
  download: false
```

## Récupérer et inspecter les outils

- `hugin-ci install --tools` les récupère à l’avance.
- `hugin-ci doctor --verbose` affiche la source, la licence, le SHA-256 et l’URL de chacun.
