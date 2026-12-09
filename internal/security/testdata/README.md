# Tool output used by the parser tests

Captured from the real tool:

- `trivy/version-nodb.json`: `trivy --version --format json` (Trivy 0.77.0) on a machine without a vulnerability database.

Written from the tool's documented JSON format (the tool was not installed, or, for Trivy's vulnerability scan, it would have downloaded its database):

- `osv-scanner/results.json`: osv-scanner v2 `--format json` (docs/output.md and the OSV schema).
- `trivy/vuln.json`: `trivy fs --scanners vuln --format json` (report schema version 2).
- `trivy/version.json`: `trivy --version --format json` with a vulnerability database.
