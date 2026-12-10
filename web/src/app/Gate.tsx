import { Outlet } from 'react-router';
import { Loading } from '../components/Loading';
import { Notice } from '../components/Notice';
import { useTranslation } from '../i18n';
import { redirectFor } from './access';
import type { Area } from './features';
import { useServices, useSessionState } from './services';

/**
 * Renders an area only for a state that may see it. The redirect itself is done
 * by the route loaders; until it lands nothing of the area is shown.
 */
export function Gate({ area }: { area: Area }) {
  const { session } = useServices();
  const state = useSessionState();
  const { t } = useTranslation();
  if (state.status === 'error') {
    return (
      <div className="public">
        <main>
          <Notice alert title={t('errors.unreachableTitle')} body={t('errors.unreachableBody')}>
            <button type="button" onClick={() => void session.load()}>
              {t('common.retry')}
            </button>
          </Notice>
        </main>
      </div>
    );
  }
  if (state.status === 'loading' || redirectFor(state, area) !== undefined) return <Loading />;
  return <Outlet />;
}
