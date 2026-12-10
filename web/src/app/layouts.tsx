import { NavLink, Outlet } from 'react-router';
import { UntrustedText } from '../components/UntrustedText';
import { useTranslation } from '../i18n';
import { LanguageSwitch } from './LanguageSwitch';
import { useServices, useSessionState } from './services';

const navigation = [
  { to: '/', label: 'nav.home' },
  { to: '/inventory', label: 'nav.inventory' },
] as const;

/** The signed-in frame: sidebar, top bar and the page. */
export function AppLayout() {
  const { features } = useServices();
  const state = useSessionState();
  const { t } = useTranslation();
  return (
    <div className="shell">
      <a className="skip-link" href="#content">
        {t('nav.skipToContent')}
      </a>
      <header className="topbar">
        <span className="brand">{t('app.name')}</span>
        <div className="topbar-end">
          <LanguageSwitch />
          {state.status === 'authenticated' && <UntrustedText value={state.me.user.display_name} />}
          {features.topBar.map(({ name, Component }) => (
            <Component key={name} />
          ))}
        </div>
      </header>
      <nav className="sidebar" aria-label={t('nav.label')}>
        <ul>
          {navigation.map(({ to, label }) => (
            <li key={to}>
              <NavLink to={to} end={to === '/'}>
                {t(label)}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <main className="content" id="content" tabIndex={-1}>
        <Outlet />
      </main>
    </div>
  );
}

/** The frame of the sign-in and setup screens. */
export function PublicLayout() {
  const { t } = useTranslation();
  return (
    <div className="public">
      <header className="public-header">
        <span className="brand">{t('app.name')}</span>
        <LanguageSwitch />
      </header>
      <main>
        <Outlet />
      </main>
    </div>
  );
}
