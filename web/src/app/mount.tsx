import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { createBrowserRouter } from 'react-router';
import { createApiClient, type ApiClient } from '../api/client';
import { browserLocale } from '../i18n';
import { placeholderPages } from '../routes/pages';
import { buildRoutes, followSession } from '../routes/routes';
import { App } from './App';
import { combineFeatures, discoverFeatures } from './features';
import { createServices } from './services';
import './theme.css';

/** Starts the application in `container`. */
export function mountApp(container: Element, client: ApiClient = createApiClient()): void {
  const services = createServices({
    client,
    locale: browserLocale(navigator.languages),
    features: combineFeatures(placeholderPages, discoverFeatures()),
  });

  const setDocumentLanguage = () => {
    document.documentElement.lang = services.i18n.language;
  };
  services.i18n.on('languageChanged', setDocumentLanguage);
  setDocumentLanguage();

  const router = createBrowserRouter(buildRoutes(services));
  followSession(router, services);
  void services.session.load();

  createRoot(container).render(
    <StrictMode>
      <App services={services} router={router} />
    </StrictMode>,
  );
}
