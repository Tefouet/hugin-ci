---
title: Verify a release
description: Check the signature, checksums and build provenance of a hugin-ci release archive.
---

Each release is signed and attested. Each archive also comes with an SBOM (`*.sbom.json`, CycloneDX JSON).

## Verify

From a directory holding the archive, `checksums.txt` and `checksums.txt.sigstore.json`:

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/Tefouet/hugin-ci/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  checksums.txt
sha256sum --ignore-missing -c checksums.txt
gh attestation verify <archive> --repo Tefouet/hugin-ci
```

On macOS, replace the second command with:

```sh
shasum -a 256 --ignore-missing -c checksums.txt
```

## What each command checks

1. `cosign verify-blob` checks that the checksums were signed by this repository's release workflow.
2. `sha256sum` (or `shasum`) checks that your archive matches them.
3. `gh attestation verify` checks the build provenance.
