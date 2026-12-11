---
title: Overview
description: hugin-ci runs local CI through global Git hooks, on every commit and push in all your repositories.
---

:::tip
New to Git, or building with an AI assistant? Start with [hugin-ci in plain words](/docs/start/).
:::

hugin-ci is local CI through global Git hooks. You install one binary and run one command, and every commit and push in all your repositories is checked on your machine. There is no per-project setup and no wait for the remote CI.

## What it checks

- **Before each commit:** a secret scan (Gitleaks, built in) of the staged content.
- **Before each push:** GitHub Actions workflow lint (Actionlint, built in), then the checks of the languages it detects: Node, Rust, Go, Python.
- **Quality gate** on push: coverage, complexity, duplication, dead code and budgets, measured on what the push changes. See [Quality gate](/docs/quality-gate/).
- A local history with logs, a desktop notification with the result, and a cache that skips a tree that already passed.

It runs on macOS, Linux and Windows, as a single static binary (no CGO, no runtime).

## What it never does

- **hugin-ci never pushes, never commits and never rewrites history.** It only lets through, or blocks, the `git commit` or `git push` you started yourself.
- It never writes inside a project unless you run `hugin-ci install --repo` there.
- It sends nothing over the network, and the hooks never touch it. Only [`scan --profile release`](/docs/scan/profiles/) checks registries for newer versions, and missing analysis tools can be [downloaded](/docs/downloaded-tools/) outside the hooks.

## Where to go next

- [Install](/docs/install/): get the binary and turn on the hooks.
- [What runs when](/docs/what-runs-when/): the checks run on commit and on push.
- [Quality gate](/docs/quality-gate/): what blocks a push, and how to [accept a degradation](/docs/quality-gate/accepting/).
- [Scan](/docs/scan/): an on-demand quality report on the whole project.
- [Run a workflow locally](/docs/run-workflows-locally/): run your GitHub Actions workflows with act.
- [Configuration](/docs/configuration/) and [Commands](/docs/commands/): the reference.
