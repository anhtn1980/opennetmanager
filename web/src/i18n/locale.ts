import type { components } from '../api/client';

export type Locale = components['schemas']['Locale'];

export const locales: readonly Locale[] = ['en', 'vi'];

export const fallbackLocale: Locale = 'en';

export function isLocale(value: unknown): value is Locale {
  return locales.some((locale) => locale === value);
}

/** The first supported language of the browser's preference list, else English. */
export function browserLocale(languages: readonly string[]): Locale {
  for (const tag of languages) {
    const primary = tag.split('-')[0]?.toLowerCase();
    if (isLocale(primary)) return primary;
  }
  return fallbackLocale;
}
