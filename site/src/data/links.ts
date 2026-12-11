import type { Locale } from '../i18n/index.ts';

export const repo = 'https://github.com/Tefouet/hugin-ci';
export const releases = `${repo}/releases`;

const raw = 'https://raw.githubusercontent.com/Tefouet/hugin-ci/main';

export const installCommands = {
  sh: `curl -fsSL ${raw}/install.sh | sh`,
  ps1: `irm ${raw}/install.ps1 | iex`,
  go: 'go install github.com/Tefouet/hugin-ci/cmd/hugin-ci@latest',
};

// The one place to change once the desktop app is published: point href at
// the download and update the labels.
export const desktopApp: { path: string; label: Record<Locale, string> } = {
  path: 'docs/desktop-app/',
  label: { en: 'macOS · build from source', fr: 'macOS · build depuis les sources' },
};
