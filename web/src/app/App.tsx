import { RouterProvider, type RouterProviderProps } from 'react-router';
import { CrashNotice } from '../components/CrashNotice';
import { ErrorBoundary } from '../components/ErrorBoundary';
import { I18nProvider } from '../i18n';
import { ServicesProvider, type Services } from './services';

export function App({
  services,
  router,
}: {
  services: Services;
  router: RouterProviderProps['router'];
}) {
  return (
    <I18nProvider i18n={services.i18n}>
      <ServicesProvider services={services}>
        <ErrorBoundary fallback={<CrashNotice />}>
          <RouterProvider router={router} />
        </ErrorBoundary>
      </ServicesProvider>
    </I18nProvider>
  );
}
