# Package cache for local workflow runs — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Workflow runs in Docker reuse a hugin-ci package cache (a named volume) instead of downloading dependencies again, and the user can purge it from the CLI and the desktop app.

**Architecture:** `internal/act` adds the volume and environment to act's arguments and owns the purge (`docker volume rm`). `internal/config` gains `act.package_cache`. `internal/hook.Act` passes the setting. The CLI gets `hugin-ci act --purge-cache`; the desktop app exposes `PurgePackageCache` and a button in the Workflows toolbar.

**Tech Stack:** Go 1.26, cobra, Wails v3 (bindings generated with `wails3 generate bindings`), TypeScript frontend, node:test.

**Spec:** `docs/superpowers/specs/2026-12-12-act-package-cache-design.md`

## Global Constraints

- Volume name `hugin-ci-packages`, mount point `/var/cache/hugin-ci`.
- Env: `npm_config_cache=/var/cache/hugin-ci/npm`, `npm_config_store_dir=/var/cache/hugin-ci/pnpm`, `YARN_CACHE_FOLDER=/var/cache/hugin-ci/yarn`, `GOMODCACHE=/var/cache/hugin-ci/go/mod`, `GOCACHE=/var/cache/hugin-ci/go/build`, `PIP_CACHE_DIR=/var/cache/hugin-ci/pip`.
- Docker mode only, never Host mode. Nothing written in the project, no host bind.
- An actrc (any path from `actrcPaths`) that sets `--container-options` disables the addition.
- Every user-facing string in `internal/i18n/locales/en.json` and `fr.json`.

## Review Focus

1. An actrc that sets `--container-options` (with `=` or a space) keeps the user's value and gets no `--env` either.
2. Host mode never gets the cache arguments, even when the config enables it.
3. Purge of a volume that does not exist reports success; purge while a container uses it reports "in use", not a raw Docker error.
4. `act.package_cache: false` in either file wins over `true` in the other.
5. The desktop purge button stays disabled while a run is active and needs a second click to confirm.

---

### Task 1: Cache arguments in internal/act

**Files:** Modify `internal/act/run.go`; Test `internal/act/run_test.go`

**Interfaces:**
- Produces: `const PackageVolume = "hugin-ci-packages"`; `Workflow.PackageCache bool`; `packageCacheArgs(root, home, configDir, xdg string, read func(string) ([]byte, error)) []string`.

- [ ] Test `TestPackageCacheArgs`: no actrc → args start with `"--container-options", "-v hugin-ci-packages:/var/cache/hugin-ci"` and contain `"--env", "npm_config_cache=/var/cache/hugin-ci/npm"` and the five other env pairs; actrc lines `--container-options=--cpus 2` and `--container-options "-m 1g"` → nil.
- [ ] Run `go test ./internal/act -run PackageCache` → FAIL (undefined).
- [ ] Implement; in `Run`, append `packageCacheArgs(...)` when `!w.Host && w.PackageCache`. Share the actrc line scan with `pullArgs` (a helper `actrcSets(flag names…)`).
- [ ] `go test ./internal/act` → PASS. Commit.

### Task 2: Config key and hook wiring

**Files:** Modify `internal/config/config.go`, `internal/hook/hook.go`; Test `internal/config/config_test.go`, `internal/hook/act_network_test.go`

**Interfaces:** Consumes `Workflow.PackageCache`. Produces `config.Act.PackageCache bool` (default true).

- [ ] Test `TestConfigActPackageCache`: default true; `act:\n  package_cache: false` in either file → false, even with `true` in the other.
- [ ] Test in hook (fake act harness, `argsAct`): Docker run args contain `hugin-ci-packages`; with `ActHost` they don't; with config false they don't.
- [ ] Implement (`PackageCache *bool \`yaml:"package_cache"\``, AND of both files). Tests PASS. Commit.

### Task 3: Purge, in internal/act and the CLI

**Files:** Create `internal/act/cache.go`, `internal/act/cache_test.go`; Modify `internal/cli/act.go`, `internal/cli/act_test.go`, locales.

**Interfaces:** Produces `act.PurgePackageCache(ctx context.Context) error` and `var ErrPackageCacheInUse = errors.New(...)`; internal `purge(ctx, run func(ctx context.Context, args ...string) ([]byte, error)) error`.

- [ ] Tests: run returns ok → nil; output "no such volume" + error → nil; output "volume is in use" + error → `ErrPackageCacheInUse`; other error → error carrying the output.
- [ ] CLI test: `act --purge-cache` with args → exit 2; without → calls purge, prints `act.cache.purged`.
- [ ] Implement; `docker volume rm hugin-ci-packages`. Tests PASS. Commit.

### Task 4: Desktop app button

**Files:** Modify `desktop/app.go`, `desktop/app_test.go` (if a seam exists), `desktop/frontend/src/workflows.ts`, regenerate `desktop/frontend/bindings`, locales (`app.workflow.cache.*`).

- [ ] Go: `func (a *App) PurgePackageCache() error` → `act.PurgePackageCache(a.native.Context())`, in-use mapped to the localized message.
- [ ] Frontend: a toolbar button "Purge package cache"; first click turns it into "Confirm purge" for 4 s; second click calls the binding, shows the result in the toolbar status; disabled while a run is active or without Docker runner.
- [ ] `go build ./...`, `go test ./...` in `desktop`, frontend tests and `tsc`. Commit.

### Task 5: Docs

**Files:** `site/src/content/docs/{,fr/}docs/run-workflows-locally.mdx|md`, `.../configuration.md`, `.../desktop-app.*`, README sections that mirror them.

- [ ] Section "Package cache": what it does, first run needs network, jobs with `container.options` excluded, Rust excluded, how to purge (CLI, app, `docker volume rm`), `act.package_cache: false`.
- [ ] `pnpm test`, `pnpm build`, `pnpm check` in `site`. Commit.
