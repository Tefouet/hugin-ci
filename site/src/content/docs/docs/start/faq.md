---
title: FAQ
description: Short answers to the questions people ask before and after installing hugin-ci.
---

## Is it free?

Yes. hugin-ci is open source, under the MIT licence. There is no account, no subscription and no usage limit.

## Does it send my code anywhere?

No. The checks run on your computer and the hooks never use the network. The only commands that can go online are ones you run yourself: [`scan --profile release`](/docs/scan/profiles/) checks for newer versions of your dependencies, and missing analysis tools can be [downloaded](/docs/downloaded-tools/).

## Do I have to set it up in each project?

No. `hugin-ci install` turns it on once for every repository on your computer, current and future. Nothing is added to your projects. The only file you might add is [`AGENTS.md`](/docs/start/ai-assistants/), for your AI assistant.

## I build in Lovable, Bolt, v0 or Replit. Does it work?

Only for commits made on your computer. These tools commit from their own servers, where hugin-ci isn't running. If your project is synced to GitHub, you can [clone it](https://docs.github.com/en/repositories/creating-and-managing-repositories/cloning-a-repository) on your computer, open it in a local editor (Cursor, VS Code…) and commit from there: hugin-ci then checks every change.

## Which languages does it support?

- **All projects:** the secret scan on each commit, and the GitHub Actions workflow check on each push.
- **Node (JavaScript, TypeScript), Rust, Go and Python:** your tests, lint and build run on each push. See [What runs when](/docs/what-runs-when/).
- **Quality gate:** built in for Go. Other languages use common tools (lizard for complexity, a coverage report from your test tool, knip or vulture for dead code). `hugin-ci doctor` tells you what is missing. See [Quality gate](/docs/quality-gate/).

A project in another language still gets the secret scan and the workflow check.

## My project has no tests. Is it still useful?

Yes: the secret scan, the workflow check, and the lint and build when your project has them. But tests are what catch a change that breaks something that worked. Ask your assistant: "Add tests for the main features, so hugin-ci can check them on every push."

## Will it slow me down?

The commit check only reads what you are about to commit, and takes a fraction of a second. The push check runs your tests, so it takes as long as they do. When the same code already passed, the push goes through at once.

## Can I turn it off for one project?

Yes. Add a `.hugin-ci.yml` file at the root of the project and list the checks to skip under `disable`. See [Configuration](/docs/configuration/). To skip the checks for a single push, use `HUGIN_CI_SKIP=1 git push` ([Bypass](/docs/bypass/)).

## Does it replace GitHub Actions?

No. It runs the same kind of checks earlier, on your computer, so problems are caught before they reach GitHub. Keep your remote CI: it checks what was actually pushed, on a clean machine. See [hugin-ci and your remote CI](/docs/remote-ci/).

## I already use Husky, Lefthook or pre-commit. Is that a problem?

No. hugin-ci runs in addition to your project's own hooks, not instead of them. With Git older than 2.54, a project that sets its own hooks folder (Husky does) can hide hugin-ci: `hugin-ci doctor` tells you, and [Install](/docs/install/#turn-on-the-hooks) explains what to do.

## How do I see what happened?

`hugin-ci history` lists the recent runs and `hugin-ci logs <id>` prints a run's full log. See [History and logs](/docs/history-and-logs/). On macOS, the [desktop app](/docs/desktop-app/) shows the same in a window.

## How do I remove it?

`hugin-ci uninstall` removes the hooks and puts your Git configuration back as it was. See [Uninstall](/docs/uninstall/).
