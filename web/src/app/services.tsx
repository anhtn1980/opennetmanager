import { createContext, useContext, useSyncExternalStore, type ReactNode } from 'react';
import type { ApiClient } from '../api/client';
import { createI18n, type I18n, type Locale } from '../i18n';
import type { FeatureSet } from './features';
import { followUserLocale } from './locale';
import { createSessionStore, type SessionState, type SessionStore } from './session';

export interface Services {
  client: ApiClient;
  session: SessionStore;
  i18n: I18n;
  features: FeatureSet;
}

export function createServices(options: {
  client: ApiClient;
  locale: Locale;
  features: FeatureSet;
}): Services {
  const { client, features } = options;
  const session = createSessionStore(client);
  const i18n = createI18n(options.locale);
  followUserLocale(i18n, session);
  return { client, session, i18n, features };
}

const ServicesContext = createContext<Services | undefined>(undefined);

export function ServicesProvider({
  services,
  children,
}: {
  services: Services;
  children: ReactNode;
}) {
  return <ServicesContext.Provider value={services}>{children}</ServicesContext.Provider>;
}

export function useServices(): Services {
  const services = useContext(ServicesContext);
  if (services === undefined) throw new Error('useServices needs a ServicesProvider');
  return services;
}

export function useSessionState(): SessionState {
  const { session } = useServices();
  return useSyncExternalStore(session.subscribe, session.getState, session.getState);
}
