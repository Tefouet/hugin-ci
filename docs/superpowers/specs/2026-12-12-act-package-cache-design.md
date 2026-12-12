# Package cache for local workflow runs — design

Approved in conversation on 2026-12-12.

## Why

`hugin-ci act` (and the desktop app's Workflows tab) runs a workflow with act in fresh Linux containers. act copies the project without its git-ignored files (`node_modules`, `.venv`…), and the workflow's own install step (`npm ci`, `pnpm install`, `pip install`) downloads every dependency again. act's built-in cache server only helps workflows that use `actions/cache`, and never with `--network none`. Users asked why dependencies are downloaded again when the project already has them.

## Goals

- A second run of the same workflow installs from a local cache instead of the network, whether or not the workflow uses `actions/cache`.
- Offline runs (`--network none`) can install dependencies once the cache was filled.
- The user can purge the cache from the CLI and from the desktop app.

## Non-goals and anti-goals

- Never write inside the project, never reuse the host's `node_modules` (built for the host OS), never bind a host folder into the containers.
- No Rust: moving `CARGO_HOME` would break the toolchain in the runner image.
- No size display in this version.

## Approaches

1. **A named Docker volume plus environment variables** — chosen. Contents stay inside Docker, built for Linux; no host path; works with act's restrict policy; works without `actions/cache` and offline.
2. A host folder bound into the containers — rejected: slow with Docker Desktop on macOS, refused by act's restrict policy, writes Linux files on the host disk.
3. Rely on act's cache server only — rejected: helps only workflows that declare a cache, never offline.

## Design

- Volume `hugin-ci-packages`, mounted at `/var/cache/hugin-ci` through `--container-options`.
- `--env` for `npm_config_cache`, `npm_config_store_dir` (pnpm), `YARN_CACHE_FOLDER`, `GOMODCACHE`, `GOCACHE`, `PIP_CACHE_DIR`, each under `/var/cache/hugin-ci/<tool>`.
- Docker mode only; Host mode runs on the machine with the user's own caches.
- An actrc that sets `--container-options` keeps the user's choice: nothing is added (same rule as `--pull`).
- A job with its own `container:` and `options` doesn't get it (act ignores `--container-options` there): documented.
- Config `act.package_cache` (default `true`); either file can turn it off, neither can turn it back on.
- Purge: `hugin-ci act --purge-cache` and a button in the app's Workflows tab, with an inline confirmation. Removing a missing volume is a success; a volume in use by a running job is an error the user sees. The button is disabled while a run is active.
- Docs: "Run a workflow locally" (EN/FR), configuration, desktop app.

## Left to the builder

Message wording, button placement in the toolbar, test fixtures.
