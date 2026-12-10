import { useTranslation } from '../i18n';
import { Notice } from './Notice';

/**
 * Shown when rendering fails. The error itself is not shown: its message can
 * carry server or device text.
 */
export function CrashNotice() {
  const { t } = useTranslation();
  return (
    <Notice alert title={t('errors.crashTitle')} body={t('errors.crashBody')}>
      <button type="button" onClick={() => window.location.reload()}>
        {t('common.reload')}
      </button>
    </Notice>
  );
}
