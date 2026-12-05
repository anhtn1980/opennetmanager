import { Link } from 'react-router';
import type { FeaturePage } from '../app/features';
import { Notice } from '../components/Notice';
import { useTranslation } from '../i18n';

type AreaName = 'home' | 'inventory' | 'discovery' | 'endpoints' | 'topology' | 'changes';

function emptyPage(name: AreaName) {
  return function EmptyPage() {
    const { t } = useTranslation();
    return <Notice title={t(`area.${name}`)} body={t('area.empty')} />;
  };
}

// CARD-M1-43 replaces the two screens below from `features/auth/`.
function LoginPlaceholder() {
  const { t } = useTranslation();
  return <Notice title={t('auth.loginTitle')} body={t('auth.loginPlaceholder')} />;
}

function SetupPlaceholder() {
  const { t } = useTranslation();
  return <Notice title={t('auth.setupTitle')} body={t('auth.setupPlaceholder')} />;
}

export function NotFoundPage() {
  const { t } = useTranslation();
  return (
    <Notice title={t('errors.notFoundTitle')} body={t('errors.notFoundBody')}>
      <Link to="/">{t('common.backHome')}</Link>
    </Notice>
  );
}

/** The route slots: home and inventory (CARD-M1-44), then the areas of M2. */
export const placeholderPages: FeaturePage[] = [
  { area: 'app', path: '/', Component: emptyPage('home') },
  { area: 'app', path: '/inventory', Component: emptyPage('inventory') },
  { area: 'app', path: '/discovery', Component: emptyPage('discovery') },
  { area: 'app', path: '/endpoints', Component: emptyPage('endpoints') },
  { area: 'app', path: '/topology', Component: emptyPage('topology') },
  { area: 'app', path: '/changes', Component: emptyPage('changes') },
  { area: 'login', path: '/login', Component: LoginPlaceholder },
  { area: 'setup', path: '/setup', Component: SetupPlaceholder },
];
