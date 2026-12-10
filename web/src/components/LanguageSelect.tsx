import { isLocale, locales, useTranslation, type Locale } from '../i18n';

export function LanguageSelect({ onSelect }: { onSelect: (locale: Locale) => void }) {
  const { t, locale } = useTranslation();
  return (
    <label className="language-select">
      <span>{t('language.label')}</span>
      <select
        value={locale}
        onChange={(event) => {
          if (isLocale(event.target.value)) onSelect(event.target.value);
        }}
      >
        {locales.map((option) => (
          <option key={option} value={option} lang={option}>
            {t(`language.${option}`)}
          </option>
        ))}
      </select>
    </label>
  );
}
