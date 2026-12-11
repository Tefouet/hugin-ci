---
title: Downloaded tools
description: When and how hugin-ci downloads pinned versions of external check tools, and how to turn it off.
---

Some checks use external tools (OSV-Scanner, gosec, Trivy, Hadolint). When one is missing from the project and from your `PATH`, hugin-ci can download the pinned version from the tool's GitHub releases.

- The SHA-256 of the binary is checked on every run.
- The tools are kept in the [data directory](/hugin-ci/docs/history-and-logs/#data-directory), under `tools/`.
- Hooks never download.
- If a tool cannot be fetched, the check is reported as not run.

zizmor is not downloaded, because its releases publish no checksums: install it with Homebrew.

## Turn downloads off

Any of these turns downloads off:

- `tools.download: false` in your user configuration;
- `security.offline`;
- `hugin-ci scan --no-download`.

```yaml
tools:
  download: false
```

## Fetch or inspect the tools

- `hugin-ci install --tools` fetches them ahead of time.
- `hugin-ci doctor --verbose` shows the source, license, SHA-256 and URL of each one.
