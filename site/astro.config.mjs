// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
  // GitHub Pages, on a custom domain: the site sits at its root.
  site: 'https://hugin-ci.huginmboa.com',
  trailingSlash: 'always',
  integrations: [
    starlight({
      title: 'hugin-ci',
      description: 'Local CI through global Git hooks.',
      logo: {
        light: './src/assets/brand/hugin-ci-logo.svg',
        dark: './src/assets/brand/hugin-ci-logo-dark.svg',
        replacesTitle: true,
      },
      favicon: '/favicon.svg',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/Tefouet/hugin-ci' }],
      defaultLocale: 'root',
      locales: {
        root: { label: 'English', lang: 'en' },
        fr: { label: 'Français', lang: 'fr' },
      },
      customCss: ['./src/styles/fonts.css', './src/styles/tokens.css', './src/styles/starlight.css'],
      sidebar: [
        { label: 'Overview', translations: { fr: 'Vue d’ensemble' }, link: '/docs/' },
        {
          label: 'Start here',
          translations: { fr: 'Démarrer ici' },
          items: [
            { label: 'hugin-ci in plain words', translations: { fr: 'hugin-ci, simplement' }, link: '/docs/start/' },
            { label: 'With an AI assistant', translations: { fr: 'Avec un assistant IA' }, link: '/docs/start/ai-assistants/' },
            { label: 'When a commit or push is blocked', translations: { fr: 'Quand un commit ou un push est bloqué' }, link: '/docs/start/blocked/' },
            { label: 'Glossary', translations: { fr: 'Glossaire' }, link: '/docs/start/glossary/' },
            { label: 'FAQ', translations: { fr: 'FAQ' }, link: '/docs/start/faq/' },
          ],
        },
        {
          label: 'Getting started',
          translations: { fr: 'Démarrer' },
          items: [
            { label: 'Install', translations: { fr: 'Installation' }, link: '/docs/install/' },
            { label: 'What runs when', translations: { fr: 'Ce qui s’exécute, et quand' }, link: '/docs/what-runs-when/' },
            { label: 'hugin-ci and your remote CI', translations: { fr: 'hugin-ci et votre CI distante' }, link: '/docs/remote-ci/' },
            { label: 'Uninstall', translations: { fr: 'Désinstallation' }, link: '/docs/uninstall/' },
            { label: 'Migrating from outils-ci', translations: { fr: 'Migration depuis outils-ci' }, link: '/docs/migrating-from-outils-ci/' },
          ],
        },
        {
          label: 'Quality gate',
          translations: { fr: 'Barrière qualité' },
          items: [
            { label: 'How it works', translations: { fr: 'Fonctionnement' }, link: '/docs/quality-gate/' },
            { label: 'Accepting a degradation', translations: { fr: 'Accepter une dégradation' }, link: '/docs/quality-gate/accepting/' },
            { label: 'Configuration', translations: { fr: 'Configuration' }, link: '/docs/quality-gate/configuration/' },
          ],
        },
        {
          label: 'Scan',
          translations: { fr: 'Scan' },
          items: [
            { label: 'Overview', translations: { fr: 'Vue d’ensemble' }, link: '/docs/scan/' },
            { label: 'Profiles', translations: { fr: 'Profils' }, link: '/docs/scan/profiles/' },
            { label: 'Terminal summary and reports', translations: { fr: 'Résumé dans le terminal et rapports' }, link: '/docs/scan/reports/' },
            { label: 'Hotspots', translations: { fr: 'Points chauds' }, link: '/docs/scan/hotspots/' },
            { label: 'Flaky tests', translations: { fr: 'Tests instables' }, link: '/docs/scan/flaky-tests/' },
            { label: 'Score', translations: { fr: 'Score' }, link: '/docs/scan/score/' },
            { label: 'Configuration', translations: { fr: 'Configuration' }, link: '/docs/scan/configuration/' },
          ],
        },
        {
          label: 'Guides',
          translations: { fr: 'Guides' },
          items: [
            { label: 'Run a workflow locally', translations: { fr: 'Exécuter un workflow en local' }, link: '/docs/run-workflows-locally/' },
            { label: 'Bypass', translations: { fr: 'Contournement' }, link: '/docs/bypass/' },
            { label: 'Commands approval', translations: { fr: 'Approbation des commandes' }, link: '/docs/commands-approval/' },
            { label: 'History and logs', translations: { fr: 'Historique et journaux' }, link: '/docs/history-and-logs/' },
            { label: 'Live view', translations: { fr: 'Vue en direct' }, link: '/docs/live-view/' },
            { label: 'Interactive screen', translations: { fr: 'Interface interactive' }, link: '/docs/interactive-screen/' },
            { label: 'Desktop app', translations: { fr: 'Application de bureau' }, link: '/docs/desktop-app/' },
          ],
        },
        {
          label: 'Reference',
          translations: { fr: 'Référence' },
          items: [
            { label: 'Configuration', translations: { fr: 'Configuration' }, link: '/docs/configuration/' },
            { label: 'Commands', translations: { fr: 'Commandes' }, link: '/docs/commands/' },
            { label: 'Downloaded tools', translations: { fr: 'Outils téléchargés' }, link: '/docs/downloaded-tools/' },
            { label: 'Verify a release', translations: { fr: 'Vérifier une version' }, link: '/docs/verify-a-release/' },
          ],
        },
      ],
    }),
  ],
});
