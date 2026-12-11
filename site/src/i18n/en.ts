// Every piece of homepage copy, in English. fr.ts has the same shape.
export const en = {
  meta: {
    title: 'hugin-ci: your CI, before you push',
    description:
      'Local CI through global Git hooks. One binary checks every commit and every push, in all your repositories, on your own machine.',
  },
  nav: {
    docs: 'Docs',
    github: 'GitHub',
    switchTo: 'Français',
    skip: 'Skip to content',
    home: 'hugin-ci home',
  },
  hero: {
    title: 'The CI that runs before you push.',
    lead:
      'Install hugin-ci once and every repository on your machine gets the same checks. Each commit is scanned for secrets. Each push runs your tests, lints your workflows and measures what you changed. When something fails, the push stops here, before the remote CI ever sees it.',
    installLabel: 'Install on macOS or Linux',
    otherWays: 'Windows, Go and manual install',
    desktop: 'Desktop app',
    start: 'New to Git? Start here',
  },
  bench: {
    label:
      'An inspection bench for commits. Each crate is a commit: a scanner checks it for secrets, a press runs the tests, and a gate with a complexity gauge only opens when nothing got worse. Then it reaches origin.',
    scan: 'git commit · scanning for secrets',
    scanFail: 'git commit · ✗ 1 secret detected, the commit is refused',
    press: 'git push · go vet, go test',
    pressFail: 'git push · ✗ TestTotalWithDiscount = 1801, want 1800',
    gate: 'git push · quality gate, compared with the last push',
    gateFail: 'git push · ✗ Shipping complexity 15 > 12',
    pass: 'git push · ✓ every check passed, main -> main',
  },
  copy: {
    button: 'Copy',
    done: 'Copied',
    failed: 'Not copied',
  },
  demo: {
    title: 'What it looks like',
    lead: 'Real output from hugin-ci, recorded on a small Go project. Nothing here is mocked.',
    scenes: [
      {
        id: 'commit-blocked',
        tab: 'Secret in a commit',
        caption: 'A token slipped into a file. Gitleaks catches it before the commit exists, and the output never prints it.',
      },
      {
        id: 'push-failed',
        tab: 'Failing test',
        caption: 'A rounding bug. The push is blocked, and the first lines of the failure come back so you don’t dig through the log.',
      },
      {
        id: 'push-passed',
        tab: 'Fixed',
        caption: 'Same push after the fix. Checks pass and Git carries on as usual.',
      },
    ],
    replay: 'Replay',
    skip: 'Show all',
    terminalLabel: 'Terminal recording',
    windowTitle: 'invoice — zsh',
  },
  pipeline: {
    title: 'Three moments, checked every time',
    lead: 'No YAML to write per project. hugin-ci looks at what the repository contains and runs what fits.',
    stages: [
      {
        name: 'git commit',
        title: 'Secrets stay out of history',
        body: 'Gitleaks, built in, scans the staged content. Your `.gitleaks.toml` and `.gitleaksignore` are honoured, and anything it finds is redacted in the output.',
      },
      {
        name: 'git push',
        title: 'Your project’s own checks',
        body: 'Actionlint on `.github/workflows`, then the checks of each language it finds, in parallel: Node scripts with your package manager, `cargo test`, `go vet` and `go test`, Ruff and pytest.',
      },
      {
        name: 'quality gate',
        title: 'A gate on the diff, not the codebase',
        body: 'Coverage, complexity, duplication, dead code and budgets, measured on the lines this push changes.',
      },
    ],
  },
  gate: {
    title: 'Old debt never blocks you',
    lead:
      'The quality gate compares your push with what the remote already has. A function that was already too complex and didn’t get worse passes. A new one that crosses the threshold doesn’t.',
    diffLabel: 'shipping.go, added in this push',
    outputLabel: 'What the gate says',
    rules: [
      { name: 'Coverage', value: '80 % of changed lines' },
      { name: 'Complexity', value: '12 per function you touched' },
      { name: 'Duplication', value: '50 tokens' },
      { name: 'Dead code', value: 'on changed lines' },
    ],
    accept: 'When the degradation is deliberate, `hugin-ci accept` records it as a committed exception, so the team can see it in review.',
    more: 'How the quality gate works',
  },
  ai: {
    title: 'Building with an AI assistant? It checks its work too.',
    lead:
      'Cursor, Claude Code, Windsurf or Copilot write code fast, and they make the same mistakes anyone does: an API key pasted into a file, a change that breaks a screen nobody looked at. hugin-ci stops them at the commit or the push. Your assistant reads why, fixes the cause and tries again. You don’t need to know Git for that.',
    label: 'The loop between your assistant and hugin-ci',
    example: 'An example session. The hugin-ci lines are its real output.',
    assistant: 'Assistant',
    steps: [
      {
        tab: 'It pushes',
        say: 'The discount now applies at checkout. Pushing the change.',
        out: ['$ git push', '▶ Go', '▶ Quality gate'],
      },
      {
        tab: 'hugin-ci stops it',
        out: [
          '--- FAIL: TestTotalWithDiscount (0.00s)',
          '✗ Go (800ms)',
          'Why it failed:',
          '  Go — --- FAIL: TestTotalWithDiscount (0.00s)',
          "error: failed to push some refs to 'github.com:acme/invoice.git'",
        ],
      },
      {
        tab: 'It fixes the cause',
        say: 'The push was blocked: TestTotalWithDiscount expected 1800 and got 1801. The discount was rounded before the tax was added. I fixed the order of the two steps, not the test, and I’m pushing again.',
      },
      {
        tab: 'The push goes through',
        out: ['$ git push', '✓ Go (800ms)', '✓ Quality gate (100ms)', 'To github.com:acme/invoice.git', '   32df6d1..0d2ebe1  main -> main'],
      },
    ],
    rule: {
      title: 'Give your assistant one rule',
      lead: 'Paste this into a file named `AGENTS.md` at the root of your project. Claude Code, Cursor, Windsurf, Copilot and Codex read it at the start of each session.',
      file: 'AGENTS.md',
      copy: 'Copy the rule',
    },
    guide: 'Set it up with your assistant',
    blocked: 'What each block means',
  },
  desktop: {
    title: 'The same runs, in a window',
    lead:
      'The desktop app follows checks live, keeps the history with full logs, and shows why a run failed. In Workflows, you can read a job’s dependencies and run it locally with act.',
    shots: {
      live: 'Live: checks in progress and the latest results',
      history: 'History: every run, filtered by result or project',
      workflows: 'Workflows: job graph and Actionlint diagnostics',
      failure: 'Why it failed, next to the log',
    },
    cta: 'Build the app',
    note: 'macOS for now. The app is built from source with Wails while it isn’t published.',
    tray: {
      title: 'Its icon in the menu bar tells you where things stand:',
      idle: 'Idle: nothing is running',
      running: 'Checks running',
      failed: 'The last run failed',
    },
  },
  trust: {
    title: 'It only ever says yes or no',
    lead: 'hugin-ci sits between you and `git push`. It never acts in your place.',
    points: [
      'It never pushes, never commits and never rewrites history.',
      'It never writes inside a project unless you run `hugin-ci install --repo` there.',
      'The hooks never reach the network. Your code stays on your machine.',
      'It runs next to Husky, Lefthook or pre-commit, not instead of them.',
      'Releases are signed with cosign and ship with an SBOM and build provenance.',
      'One static binary for macOS, Linux and Windows. MIT licence.',
    ],
    verify: 'Verify a release',
  },
  install: {
    title: 'Install it once',
    lead: 'The script downloads the latest release, checks it against the published SHA-256 and puts hugin-ci in your user directory. No sudo.',
    tabs: {
      unix: 'macOS and Linux',
      windows: 'Windows',
      go: 'With Go',
      manual: 'Manual',
    },
    goNote: 'Needs Go 1.26 or later.',
    manualBody: 'Download the archive for your platform from the releases page, check it against `checksums.txt`, and put `hugin-ci` on your `PATH`.',
    manualLink: 'Releases on GitHub',
    steps: {
      get: 'Get the binary',
      hooks: 'Turn on the hooks',
      hooksNote: 'Changes your global Git configuration only. Every repository on this machine is covered.',
      check: 'Check the setup',
      checkNote: 'Tells you what is missing and how to fix it.',
    },
    readDocs: 'Read the docs',
  },
  footer: {
    licence: 'MIT licence',
    brand: 'Huginn is Odin’s raven of thought: it flies over the world and comes back to say what it saw.',
  },
};

export type Dict = typeof en;
