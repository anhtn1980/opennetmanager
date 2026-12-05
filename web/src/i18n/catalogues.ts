import en from './locales/en.json';
import vi from './locales/vi.json';
import { isLocale, type Locale } from './locale';

export type Catalogue = Record<string, unknown>;
/** Namespace to catalogue, for each language. */
export type Resources = Record<Locale, Record<string, Catalogue>>;

export const shellNamespace = 'translation';

// A feature ships its own texts in `features/<name>/locales/{en,vi}.json`; they
// form the namespace `<name>` (`t('<name>:some.key')`).
const featureCatalogues = import.meta.glob<Catalogue>('../features/*/locales/*.json', {
  eager: true,
  import: 'default',
});

export function buildResources(features: Record<string, Catalogue>): Resources {
  const resources: Resources = { en: { [shellNamespace]: en }, vi: { [shellNamespace]: vi } };
  for (const [path, catalogue] of Object.entries(features)) {
    const match = /\/features\/([^/]+)\/locales\/([^/]+)\.json$/.exec(path);
    const name = match?.[1];
    const locale = match?.[2];
    if (name === undefined || !isLocale(locale) || name === shellNamespace) {
      throw new Error(`unexpected catalogue file: ${path}`);
    }
    resources[locale][name] = catalogue;
  }
  return resources;
}

export const resources: Resources = buildResources(featureCatalogues);
