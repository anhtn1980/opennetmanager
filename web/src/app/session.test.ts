import { describe, expect, it } from 'vitest';
import { createApiClient } from '../api/client';
import {
  createFakeApi,
  jsonResponse,
  meFixture,
  problemResponse,
  stepUpRequestFixture,
  type FakeHandler,
} from '../api/mocks';
import { createSessionStore, type SessionState } from './session';

const unauthenticated = () => problemResponse(401, 'unauthenticated');
const info = '/api/v1/system/info';

function setup(routes: Record<string, FakeHandler> = {}) {
  const fake = createFakeApi(routes);
  const client = createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch });
  const store = createSessionStore(client);
  const seen: SessionState['status'][] = [];
  store.subscribe(() => seen.push(store.getState().status));
  const sent = () => fake.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`);
  return { client, store, fake, sent, seen };
}

const meWithTag = (etag: string, locale = 'en') =>
  new Response(JSON.stringify({ ...meFixture, user: { ...meFixture.user, locale } }), {
    headers: { 'Content-Type': 'application/json', ETag: etag },
  });

describe('load', () => {
  it('signs in when setup is done and getMe answers', async () => {
    const { store, sent, seen } = setup();
    await store.load();
    expect(store.getState()).toEqual({ status: 'authenticated', me: meFixture });
    expect(sent()).toEqual(['GET /api/v1/setup', 'GET /api/v1/auth/me']);
    expect(seen).toEqual(['loading', 'authenticated']);
  });

  it('reports first-run setup without asking who we are', async () => {
    const { store, sent } = setup({
      'GET /api/v1/setup': () => jsonResponse({ setup_required: true }),
    });
    await store.load();
    expect(store.getState()).toEqual({ status: 'setup' });
    expect(sent()).toEqual(['GET /api/v1/setup']);
  });

  it('is anonymous, not expired, without a session', async () => {
    const { store } = setup({ 'GET /api/v1/auth/me': unauthenticated });
    await store.load();
    expect(store.getState()).toEqual({ status: 'anonymous', reason: 'none' });
  });

  it.each<[string, string, FakeHandler]>([
    ['the setup call fails', '/api/v1/setup', () => problemResponse(500, 'internal-error')],
    ['the network fails', '/api/v1/setup', () => Promise.reject(new TypeError('offline'))],
    ['the setup answer is something else', '/api/v1/setup', () => jsonResponse({})],
    ['getMe is refused otherwise', '/api/v1/auth/me', () => problemResponse(403, 'permission-denied')],
    ['getMe has another 401 code', '/api/v1/auth/me', () => problemResponse(401, 'login-failed')],
    ['a 200 of getMe carries no user', '/api/v1/auth/me', () => jsonResponse({})],
  ])('is an error when %s', async (_, path, handler) => {
    const { store } = setup({ [`GET ${path}`]: handler });
    await store.load();
    expect(store.getState()).toEqual({ status: 'error' });
  });

  it('shares one run between callers and can run again after an error', async () => {
    let calls = 0;
    const { store, sent } = setup({
      'GET /api/v1/setup': () =>
        (calls += 1) === 1
          ? problemResponse(500, 'internal-error')
          : jsonResponse({ setup_required: false }),
    });
    await Promise.all([store.load(), store.load()]);
    expect(sent()).toHaveLength(1);
    await store.load();
    expect(store.getState().status).toBe('authenticated');
  });

  it('does not overwrite a sign-in that happened meanwhile', async () => {
    const { store } = setup({ 'GET /api/v1/auth/me': unauthenticated });
    const running = store.load();
    store.signedIn(meFixture);
    await running;
    expect(store.getState().status).toBe('authenticated');
  });
});

describe('401 handling', () => {
  it('drops the principal when any call answers unauthenticated', async () => {
    const { client, store } = setup({ [`GET ${info}`]: unauthenticated });
    await store.load();
    await expect(client.api.GET(info)).rejects.toMatchObject({ code: 'unauthenticated' });
    expect(store.getState()).toEqual({ status: 'anonymous', reason: 'expired' });
  });

  it.each([
    ['login-failed', 401],
    ['permission-denied', 403],
  ] as const)('keeps the session on %s', async (code, status) => {
    const { client, store } = setup({ [`GET ${info}`]: () => problemResponse(status, code) });
    await store.load();
    await expect(client.api.GET(info)).rejects.toMatchObject({ code });
    expect(store.getState().status).toBe('authenticated');
  });

  it.each([
    ['login-failed', 'authenticated'],
    ['unauthenticated', 'anonymous'],
  ] as const)('after a step-up answered %s the state is %s', async (code, expected) => {
    const { client, store } = setup({
      [`GET ${info}`]: () => problemResponse(403, 'step-up-required'),
      'POST /api/v1/auth/step-up': () => problemResponse(401, code),
    });
    await store.load();
    client.setStepUpHandler(async () => stepUpRequestFixture.password);
    await expect(client.api.GET(info)).rejects.toMatchObject({ code });
    expect(store.getState().status).toBe(expected);
  });

  it('ignores a late answer to a request of an earlier session', async () => {
    let answer: (response: Response) => void = () => undefined;
    const late = new Promise<Response>((resolve) => (answer = resolve));
    let asked: () => void = () => undefined;
    const received = new Promise<void>((resolve) => (asked = resolve));
    const { client, store } = setup({
      [`GET ${info}`]: () => {
        asked();
        return late;
      },
    });
    await store.load();
    const call = client.api.GET(info);
    await received;
    store.signedIn(meFixture);
    answer(unauthenticated());
    await expect(call).rejects.toMatchObject({ code: 'unauthenticated' });
    expect(store.getState().status).toBe('authenticated');
  });

  it('does not turn a signed-out state into an expired one', async () => {
    const { client, store } = setup({ [`GET ${info}`]: unauthenticated });
    await store.load();
    store.signedOut();
    await expect(client.api.GET(info)).rejects.toBeDefined();
    expect(store.getState()).toEqual({ status: 'anonymous', reason: 'signed-out' });
  });
});

describe('setLocale', () => {
  it('reads the entity tag and sends updateMe.locale with it', async () => {
    const { store, fake, sent } = setup({
      'GET /api/v1/auth/me': () => meWithTag('"7"'),
      'PATCH /api/v1/auth/me': () => meWithTag('"8"', 'vi'),
    });
    await store.load();
    await store.setLocale('vi');
    expect(sent().slice(2)).toEqual(['GET /api/v1/auth/me', 'PATCH /api/v1/auth/me']);
    const patch = fake.requests.at(-1);
    expect(patch?.headers.get('If-Match')).toBe('"7"');
    expect(patch?.headers.get('X-ONM-Request')).toBe('1');
    expect(await patch?.json()).toEqual({ locale: 'vi' });
    expect(store.getState()).toMatchObject({ me: { user: { locale: 'vi' } } });
  });

  it('reads again once after 412, then gives up', async () => {
    const { store, sent } = setup({
      'GET /api/v1/auth/me': () => meWithTag('"1"'),
      'PATCH /api/v1/auth/me': () => problemResponse(412, 'precondition-failed'),
    });
    await store.load();
    await expect(store.setLocale('vi')).rejects.toMatchObject({ code: 'precondition-failed' });
    expect(sent().filter((line) => line.startsWith('PATCH'))).toHaveLength(2);
    expect(store.getState()).toMatchObject({ me: { user: { locale: 'en' } } });
  });

  it('saves choices in order and goes on after a failure', async () => {
    let patches = 0;
    const { store, fake } = setup({
      'GET /api/v1/auth/me': () => meWithTag('"1"'),
      'PATCH /api/v1/auth/me': () =>
        (patches += 1) === 1 ? problemResponse(500, 'internal-error') : meWithTag('"2"'),
    });
    await store.load();
    const first = store.setLocale('vi');
    const second = store.setLocale('en');
    await expect(first).rejects.toBeDefined();
    await second;
    const bodies = fake.requests.filter((r) => r.method === 'PATCH').map((r) => r.json());
    expect(await Promise.all(bodies)).toEqual([{ locale: 'vi' }, { locale: 'en' }]);
  });

  const other = { ...meFixture.user, id: '00000000-0000-4000-8000-000000000003', locale: 'en' };
  const asOther = () =>
    new Response(JSON.stringify({ ...meFixture, user: other }), {
      headers: { 'Content-Type': 'application/json', ETag: '"1"' },
    });

  it('does not patch a user who signed in from another tab, and reloads', async () => {
    let reads = 0;
    const { store, sent, seen } = setup({
      'GET /api/v1/auth/me': () => ((reads += 1) === 1 ? meWithTag('"1"') : asOther()),
    });
    await store.load();
    await store.setLocale('vi');
    expect(sent().filter((line) => line.startsWith('PATCH'))).toEqual([]);
    // Through `loading`, so that nothing of the former user stays mounted.
    expect(seen).toEqual(['loading', 'authenticated', 'loading', 'authenticated']);
    expect(store.getState()).toMatchObject({ me: { user: { id: other.id } } });
  });

  it('reloads when the saved answer belongs to someone else', async () => {
    let reads = 0;
    const { store, seen } = setup({
      'GET /api/v1/auth/me': () => ((reads += 1) <= 2 ? meWithTag('"1"') : asOther()),
      'PATCH /api/v1/auth/me': asOther,
    });
    await store.load();
    await store.setLocale('vi');
    expect(seen).toEqual(['loading', 'authenticated', 'loading', 'authenticated']);
    expect(store.getState()).toMatchObject({ me: { user: { id: other.id } } });
  });

  it('sends nothing for a visitor who is not signed in', async () => {
    const { store, sent } = setup({ 'GET /api/v1/auth/me': unauthenticated });
    await store.load();
    await store.setLocale('vi');
    expect(sent()).toHaveLength(2);
  });

  it('ends the session when saving finds it gone', async () => {
    let reads = 0;
    const { store } = setup({
      'GET /api/v1/auth/me': () => ((reads += 1) === 1 ? meWithTag('"1"') : unauthenticated()),
    });
    await store.load();
    await expect(store.setLocale('vi')).rejects.toMatchObject({ code: 'unauthenticated' });
    expect(store.getState()).toEqual({ status: 'anonymous', reason: 'expired' });
  });
});
