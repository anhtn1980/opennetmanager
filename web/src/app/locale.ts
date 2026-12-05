import { isLocale, type I18n, type Locale } from '../i18n';
import type { SessionStore } from './session';

/**
 * Applies the saved language when someone signs in. Before that, and for an
 * unknown value, the current (browser) language stays. Later changes of the same
 * user come from {@link chooseLocale}, which has already applied them.
 */
export function followUserLocale(i18n: I18n, store: SessionStore): () => void {
  let applied: string | undefined;
  const apply = () => {
    const state = store.getState();
    if (state.status !== 'authenticated') {
      applied = undefined;
      return;
    }
    const { id, locale } = state.me.user;
    if (applied === id) return;
    applied = id;
    if (isLocale(locale)) void i18n.changeLanguage(locale);
  };
  apply();
  return store.subscribe(apply);
}

/**
 * The language switch: applies at once, then saves it for a signed-in user.
 * Rejects when saving fails; the chosen language stays for this visit.
 */
export async function chooseLocale(i18n: I18n, store: SessionStore, locale: Locale): Promise<void> {
  void i18n.changeLanguage(locale);
  await store.setLocale(locale);
}
