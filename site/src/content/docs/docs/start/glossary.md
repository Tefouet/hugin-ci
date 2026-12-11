---
title: Glossary
description: The words used in this documentation, explained without jargon.
---

**Agent mode**
: The mode in which an AI assistant (Cursor, Claude Code, Windsurf, Copilot, Codex) runs commands in a terminal by itself, instead of only suggesting code. In this mode it runs `git commit` and `git push`, so hugin-ci checks its work.

**`AGENTS.md`**
: A text file at the root of a project that AI assistants read at the start of each session. It holds instructions for them. See [With an AI assistant](/docs/start/ai-assistants/).

**Branch**
: A separate line of work in a Git repository. `main` is usually the main one.

**Build**
: Turning the source code into what actually runs (an app, a website). A failed build means the project can't be produced as it is.

**CI (continuous integration)**
: Automatic checks that run each time code changes. They usually run on a server after a push (GitHub Actions, for example). hugin-ci runs them on your computer, before the push.

**Commit**
: A saved snapshot of your changes, with a message describing them. It stays on your computer until you push it.

**Complexity**
: A measure of how many paths a function can take (each `if`, loop or case adds one). A very complex function is hard to read and to test. The [quality gate](/docs/quality-gate/) blocks a push that makes a function cross the limit.

**Coverage**
: The share of the code that the tests actually run. Code no test runs can break without anyone noticing.

**Dead code**
: Code that nothing uses anymore. It still has to be read and maintained.

**Degradation**
: In hugin-ci, a measure that got worse because of your push: more complexity, less coverage, new duplicated code. It blocks the push unless you [accept it](/docs/quality-gate/accepting/).

**`.env`**
: A file that holds the project's secrets and settings (API keys, passwords) as `NAME=value` lines. It must never be saved in Git: list it in `.gitignore`.

**`.gitignore`**
: A file that lists what Git must never save, such as `.env` or `node_modules`.

**Git**
: The tool that keeps every version of your project's files and lets you go back to any of them.

**GitHub**
: A website that hosts Git repositories online, so you can share them, deploy them or work on them with others.

**Hook (Git hook)**
: A small program Git runs at a given moment, for example just before a commit or a push. If it fails, Git cancels the action. hugin-ci works through hooks.

**Lint**
: An automatic check of code style and common mistakes, without running the code.

**Push**
: Sending your commits to a remote repository, usually on GitHub.

**Repository (repo)**
: A project tracked by Git: its files and their whole history.

**Secret**
: Anything that grants access and must stay private: an API key, a token, a password, a private key.

**Terminal**
: A window where you type commands instead of clicking. Code editors have one built in (menu **Terminal → New Terminal**).

**Test**
: A small program that checks that part of your code gives the expected result. When a test fails, something that used to work no longer does.

**Workflow (GitHub Actions)**
: A file in `.github/workflows` that tells GitHub which checks to run after a push. hugin-ci checks these files for errors before the push, and can [run them on your computer](/docs/run-workflows-locally/).
