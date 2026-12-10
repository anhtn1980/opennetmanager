import { useState } from 'react';
import { LanguageSelect } from '../components/LanguageSelect';
import { useTranslation, type Locale } from '../i18n';
import { chooseLocale } from './locale';
import { useServices } from './services';

export function LanguageSwitch() {
  const { i18n, session } = useServices();
  const { t } = useTranslation();
  const [failed, setFailed] = useState(false);
  const select = (locale: Locale) => {
    setFailed(false);
    chooseLocale(i18n, session, locale).catch(() => setFailed(true));
  };
  return (
    <div className="language-switch">
      <LanguageSelect onSelect={select} />
      {failed && <p role="alert">{t('language.saveFailed')}</p>}
    </div>
  );
}
