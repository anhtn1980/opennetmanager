import { createInstance, type i18n } from 'i18next';
import { resources, shellNamespace } from './catalogues';
import { fallbackLocale, locales, type Locale } from './locale';

export type I18n = i18n;

/** A ready instance: the catalogues are bundled, so nothing loads later. */
export function createI18n(locale: Locale): I18n {
  const instance = createInstance();
  void instance.init({
    lng: locale,
    fallbackLng: fallbackLocale,
    supportedLngs: [...locales],
    resources,
    ns: Object.keys(resources[fallbackLocale]),
    defaultNS: shellNamespace,
    initAsync: false,
    // React escapes everything it renders; escaping here too would show entities.
    interpolation: { escapeValue: false },
  });
  return instance;
}
