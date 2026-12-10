import { describe, expect, it } from 'vitest';
import { createApiClient } from '../api/client';
import { createFakeApi, meFixture, problemResponse } from '../api/mocks';
import { createI18n } from '../i18n';
import { chooseLocale, followUserLocale } from './locale';
import { createSessionStore, type Me } from './session';

const withLocale = (locale: string) => ({ ...meFixture, user: { ...meFixture.user, locale } }) as Me;

function setup() {
  const fake = createFakeApi({
    'GET /api/v1/auth/me': () => problemResponse(500, 'internal-error'),
  });
  const store = createSessionStore(
    createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch }),
  );
  const i18n = createI18n('vi');
  followUserLocale(i18n, store);
  return { store, i18n };
}

describe('the language of a visit', () => {
  it('stays the browser language until someone signs in, then is theirs', () => {
    const { store, i18n } = setup();
    expect(i18n.language).toBe('vi');
    store.signedIn(withLocale('en'));
    expect(i18n.language).toBe('en');
  });

  it('keeps the browser language for a saved value this build does not know', () => {
    const { store, i18n } = setup();
    store.signedIn(withLocale('fr'));
    expect(i18n.language).toBe('vi');
  });

  it('is applied again after signing out and in', () => {
    const { store, i18n } = setup();
    store.signedIn(withLocale('en'));
    store.signedOut();
    expect(i18n.language).toBe('en');
    store.signedIn(withLocale('vi'));
    expect(i18n.language).toBe('vi');
  });

  it('changes at once when chosen, and stays when saving fails', async () => {
    const { store, i18n } = setup();
    store.signedIn(withLocale('en'));
    const saving = chooseLocale(i18n, store, 'vi');
    expect(i18n.language).toBe('vi');
    await expect(saving).rejects.toMatchObject({ status: 500 });
    expect(i18n.language).toBe('vi');
  });
});
