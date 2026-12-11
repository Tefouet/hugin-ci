---
title: hugin-ci and your remote CI
description: Why hugin-ci runs before GitHub Actions instead of replacing it, and how the two work together, whatever runners you use.
---

hugin-ci doesn't replace your remote CI. It runs the same kind of checks **earlier**, on your machine, so that a push which was going to fail never leaves it.

## Two moments, two jobs

| | hugin-ci | Remote CI (GitHub Actions…) |
|---|---|---|
| When | Before the commit and the push | After the push |
| Where | Your machine | A server: GitHub's runners, your own, or a hosted runner service |
| What it sees | Your working tree, as you are about to send it | Exactly what was pushed, on a clean machine |
| What it's best at | Fast feedback, secrets kept out of history, no wasted run | Reference builds, many OSes and versions, deployment, the checks a whole team relies on |
| Cost | Free, nothing leaves your machine | Billed per minute on hosted runners, or the cost of your own servers |

Keep both. Your remote CI stays the reference: it checks what really reached the repository, in an environment nobody touched. hugin-ci makes sure fewer broken pushes get there.

## What you gain

- **Fewer red runs.** A test that fails or a typo in a workflow is caught before the push. The remote run that would have failed never starts, and nobody waits on it.
- **Fewer paid minutes.** On hosted runners, every run is billed by the minute, the failed ones too. A failure stopped on your machine costs nothing.
- **Secrets stay out of history.** A key caught at the commit never reaches the repository, so there is nothing to revoke.
- **Workflow errors before GitHub sees them.** Actionlint checks `.github/workflows` on each push, and [`hugin-ci act`](/docs/run-workflows-locally/) runs a workflow or one of its jobs on your machine.

## Faster runners and hugin-ci

Services that run GitHub Actions on faster or cheaper machines make each remote minute cost less. hugin-ci works on a different lever: how many runs fail for a reason you could have seen on your machine. The two add up, and hugin-ci needs no change to your workflows to work with any runner.

## Keep the two in step

- The push checks run your project's own scripts (`test`, `lint`, `build`…, see [What runs when](/docs/what-runs-when/)). Make your workflow call the same scripts, so a green push means a green run.
- When a check needs a different command locally, set it under `commands` in [`.hugin-ci.yml`](/docs/configuration/).
- If the remote CI fails on something hugin-ci didn't run, `hugin-ci doctor` tells you which tools are missing on your machine.
