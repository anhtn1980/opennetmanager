import { Notice } from '../../components/Notice';
import { useTranslation } from '../../i18n';

/**
 * The empty inventory of the M1 exit criterion. It calls no device API:
 * `listDevices` arrives with discovery in M2 (OQ-M1-01).
 */
export function InventoryPage() {
  const { t } = useTranslation();
  return <Notice title={t('inventory:title')} body={t('inventory:empty')} />;
}
