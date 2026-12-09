# Tool output used by the parser tests

Captured from the real tool:

- `semgrep/results.json`: Semgrep 1.186.0, `semgrep scan --json --metrics=off --config .semgrep.yml .` on a two-file project (`app/main.py`, `app/run.go`) with the rules in `semgrep/rules.yml`. Pretty-printed, otherwise unchanged.
- `trivy/version-nodb.json`: `trivy --version --format json` (Trivy 0.77.0) on a machine without a vulnerability database.
- `hadolint/results.json`: Hadolint 2.15.1, `hadolint -f json Dockerfile` on a deliberately weak Dockerfile (`FROM ubuntu:latest`, unpinned `apt-get install`, `cd` and a piped `curl | sh` in `RUN`). Pretty-printed, otherwise unchanged.
- `zizmor/results.json`: zizmor 1.33.1, `zizmor --offline --format json .` on a project whose only workflow uses `pull_request_target`, an unpinned `actions/checkout@v4` and `${{ github.event.pull_request.title }}` in `run`. Unchanged (stdout only).
- `trivy/config.json`: Trivy 0.77.0, `trivy config --format json --quiet --skip-check-update .` on the same project (the Dockerfile above and a privileged Kubernetes `deploy/pod.yaml`), offline with Trivy's embedded checks. Unchanged.
- `trivy/license.json`: Trivy 0.77.0, `trivy fs --scanners license --format json --quiet --skip-db-update .` on the same project with an npm `package-lock.json` (v3) whose two dependencies declare `AGPL-3.0-only` and `WTFPL`. Unchanged; it needed no download.

Written from the tool's documented JSON format (the tool was not installed, or, for Trivy's vulnerability scan, it would have downloaded its database):

- `osv-scanner/results.json`: osv-scanner v2 `--format json` (docs/output.md and the OSV schema).
- `trivy/vuln.json`: `trivy fs --scanners vuln --format json` (report schema version 2).
- `trivy/version.json`: `trivy --version --format json` with a vulnerability database.
- `gosec/results.json`: `gosec -fmt json`.
- `bandit/results.json`: `bandit -f json`.
