import { en, type Dict } from './en.ts';
import { fr } from './fr.ts';

export type Locale = 'en' | 'fr';
export type { Dict };

const dicts: Record<Locale, Dict> = { en, fr };

// The site's base path, "/hugin-ci/". Outside Astro (node tests) it falls back
// to the configured value.
const BASE: string = (import.meta as { env?: { BASE_URL?: string } }).env?.BASE_URL ?? '/hugin-ci/';

export function t(locale: Locale): Dict {
  return dicts[locale];
}

export function otherLocale(locale: Locale): Locale {
  return locale === 'en' ? 'fr' : 'en';
}

/** A site path for locale: base, then "fr/" for French, then path (no leading slash). */
export function localePath(locale: Locale, path: string): string {
  const base = BASE.endsWith('/') ? BASE : BASE + '/';
  return base + (locale === 'fr' ? 'fr/' : '') + path.replace(/^\//, '');
}
