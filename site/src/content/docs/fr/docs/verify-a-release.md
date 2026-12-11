---
title: Vérifier une version
description: Contrôler la signature, la somme de contrôle et la provenance d’une archive hugin-ci.
---

Chaque version est signée et attestée. Placez-vous dans un dossier qui contient l’archive, `checksums.txt` et `checksums.txt.sigstore.json`, puis lancez :

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/Tefouet/hugin-ci/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
gh attestation verify <archive> --repo Tefouet/hugin-ci
```

| Commande | Ce qu’elle vérifie |
|---|---|
| `cosign verify-blob` | Les sommes de contrôle ont été signées par le workflow de publication de ce dépôt. |
| `sha256sum` | Votre archive correspond aux sommes de contrôle. |
| `gh attestation verify` | La provenance du build. |

Sur macOS, remplacez la deuxième commande par :

```sh
shasum -a 256 --ignore-missing -c checksums.txt
```

## SBOM

Chaque archive est aussi livrée avec un SBOM (`*.sbom.json`, CycloneDX JSON).
