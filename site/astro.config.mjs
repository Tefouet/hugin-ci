// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
  site: 'https://tefouet.github.io',
  base: '/hugin-ci',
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
      sidebar: [{ label: 'Overview', translations: { fr: 'Vue d’ensemble' }, link: '/docs/' }],
    }),
  ],
});
