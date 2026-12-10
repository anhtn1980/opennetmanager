import { createContext, useCallback, useContext, useSyncExternalStore, type ReactNode } from 'react';
import type { I18n } from './i18n';
import { fallbackLocale, isLocale } from './locale';

const I18nContext = createContext<I18n | undefined>(undefined);

export function I18nProvider({ i18n, children }: { i18n: I18n; children: ReactNode }) {
  return <I18nContext.Provider value={i18n}>{children}</I18nContext.Provider>;
}

/** `t` and the current language; the caller re-renders when the language changes. */
export function useTranslation() {
  const i18n = useContext(I18nContext);
  if (i18n === undefined) throw new Error('useTranslation needs an I18nProvider');
  const subscribe = useCallback(
    (onChange: () => void) => {
      i18n.on('languageChanged', onChange);
      return () => i18n.off('languageChanged', onChange);
    },
    [i18n],
  );
  const language = () => i18n.language;
  const current = useSyncExternalStore(subscribe, language, language);
  const locale = isLocale(current) ? current : fallbackLocale;
  return { i18n, locale, t: i18n.getFixedT(locale) };
}
