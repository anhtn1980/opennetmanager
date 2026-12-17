import { describe, expect, it } from 'vitest';
import { ApiError, createApiClient } from '../../api/client';
import {
  createFakeApi,
  jsonResponse,
  meFixture,
  problemResponse,
  stepUpResultFixture,
  type FakeHandler,
} from '../../api/mocks';
import { createSessionStore } from '../../app/session';
import { changePassword, completeSetup, signIn, signOut } from './actions';
import { readText, takeSecret } from './form';
import { problemMessage } from './messages';
import { allMet, passwordHints } from './passwordPolicy';
import { createStepUpPrompt, registerStepUp } from './stepUpPrompt';

// Synthetic values only; built at run time so that no literal looks like a credential.
const typed = (...parts: string[]) => parts.join('-');
const goodPassword = typed('Amber', 'Kestrel', 'Orchard', '41');
const otherPassword = typed('Cedar', 'Lantern', 'Harbor', '72');
const token = typed('example', 'setup', 'token', '0001');

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return new ApiError(status, { code, correlation_id: 'example-correlation-id', ...extra });
}

function setUp(routes: Record<string, FakeHandler> = {}) {
  const fake = createFakeApi(routes);
  const client = createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch });
  const session = createSessionStore(client);
  const bodies = async (path: string) =>
    Promise.all(
      fake.requests
        .filter((request) => new URL(request.url).pathname === path)
        .map((request) => request.clone().json() as Promise<Record<string, unknown>>),
    );
  return { fake, client, session, bodies };
}

describe('problemMessage', () => {
  it('maps codes, never server text', () => {
    expect(problemMessage(problem(401, 'login-failed', { title: 'User x unknown' }), 'login')).toEqual({
      key: 'errors.loginFailed',
    });
    expect(problemMessage(problem(401, 'login-failed'), 'password').key).toBe('errors.wrongPassword');
    expect(problemMessage(problem(422, 'password-policy'), 'setup').key).toBe('errors.passwordPolicy');
    expect(problemMessage(problem(403, 'setup-token-invalid'), 'setup').key).toBe('errors.setupToken');
    expect(problemMessage(problem(410, 'setup-completed'), 'setup').key).toBe('errors.setupCompleted');
    expect(problemMessage(problem(401, 'unauthenticated'), 'logout').key).toBe('errors.expired');
    expect(problemMessage(new TypeError('fetch failed'), 'login')).toEqual({ key: 'errors.network' });
  });

  it('gives the retry delay of a throttled call when the server sends one', () => {
    expect(problemMessage(problem(429, 'rate-limited', { retry_after_seconds: 30 }), 'login')).toEqual({
      key: 'errors.throttledFor',
      values: { seconds: 30 },
    });
    for (const odd of [undefined, -1, 2.5, '30']) {
      expect(
        problemMessage(problem(429, 'rate-limited', { retry_after_seconds: odd }), 'login'),
      ).toEqual({ key: 'errors.throttled' });
    }
  });

  it('adds the correlation id to an unexpected failure', () => {
    expect(problemMessage(problem(500, 'internal-error'), 'login')).toEqual({
      key: 'errors.unexpected',
      correlationId: 'example-correlation-id',
    });
    expect(problemMessage(problem(500, 'a-code-from-a-newer-server'), 'login').key).toBe(
      'errors.unexpected',
    );
  });
});

describe('passwordHints', () => {
  it('reports each rule', () => {
    const names = (facts: Parameters<typeof passwordHints>[0]) =>
      passwordHints(facts)
        .filter((hint) => !hint.met)
        .map((hint) => hint.name);
    expect(names({ password: '', repeat: '', username: 'admin' })).toEqual([
      'length',
      'notUsername',
      'matches',
    ]);
    expect(names({ password: 'short', repeat: 'short' })).toEqual(['length']);
    expect(names({ password: goodPassword, repeat: goodPassword, username: 'admin' })).toEqual([]);
    expect(names({ password: goodPassword, repeat: otherPassword })).toEqual(['matches']);
    expect(names({ password: 'Example-Admin', repeat: 'Example-Admin', username: 'example-admin' })).toEqual(
      ['notUsername'],
    );
    expect(names({ password: 'x'.repeat(257), repeat: 'x'.repeat(257) })).toEqual(['notTooLong']);
  });

  it('counts characters, not UTF-16 units', () => {
    const eleven = '🔑'.repeat(11);
    expect(passwordHints({ password: eleven, repeat: eleven })[0]?.met).toBe(false);
    expect(allMet(passwordHints({ password: `${eleven}a`, repeat: `${eleven}a` }))).toBe(true);
  });
});

describe('form readers', () => {
  const form = (values: Record<string, string>) => {
    const fields = Object.fromEntries(Object.entries(values).map(([k, v]) => [k, { value: v }]));
    return { fields, elements: { namedItem: (name: string) => fields[name] ?? null } };
  };

  it('empty a secret field as they read it', () => {
    const f = form({ username: 'example-admin', password: goodPassword });
    expect(readText(f, 'username')).toBe('example-admin');
    expect(takeSecret(f, 'password')).toBe(goodPassword);
    expect(f.fields.password?.value).toBe('');
    expect(f.fields.username?.value).toBe('example-admin');
  });

  it('refuse a missing field', () => {
    expect(() => readText(form({}), 'username')).toThrow(/no field username/);
  });
});

describe('step-up prompt', () => {
  it('opens on ask and answers with the password or null', async () => {
    const prompt = createStepUpPrompt();
    let changes = 0;
    prompt.subscribe(() => (changes += 1));
    expect(prompt.isOpen()).toBe(false);
    const first = prompt.ask();
    expect(prompt.ask()).toBe(first);
    expect(prompt.isOpen()).toBe(true);
    prompt.submit(goodPassword);
    await expect(first).resolves.toBe(goodPassword);
    expect(prompt.isOpen()).toBe(false);
    const second = prompt.ask();
    prompt.cancel();
    await expect(second).resolves.toBeNull();
    expect(changes).toBe(4);
  });

  it('steps up and retries a refused call once', async () => {
    let refused = true;
    const app = setUp({
      'DELETE /api/v1/auth/sessions/example': () => {
        if (refused) {
          refused = false;
          return problemResponse(403, 'step-up-required');
        }
        return new Response(null, { status: 204 });
      },
      'POST /api/v1/auth/step-up': () => jsonResponse(stepUpResultFixture),
    });
    const prompt = createStepUpPrompt();
    const remove = registerStepUp(app.client, prompt);
    const call = app.client.api.DELETE('/api/v1/auth/sessions/{id}' as never, {
      params: { path: { id: 'example' } },
    } as never);
    await expect.poll(() => prompt.isOpen()).toBe(true);
    prompt.submit(goodPassword);
    await expect(call).resolves.toBeDefined();
    expect(await app.bodies('/api/v1/auth/step-up')).toEqual([{ password: goodPassword }]);
    expect(app.fake.requests.map((r) => r.method)).toEqual(['DELETE', 'POST', 'DELETE']);
    remove();
  });

  it('sends nothing when cancelled, and cancels an open prompt when removed', async () => {
    const app = setUp({
      'DELETE /api/v1/auth/sessions/example': () => problemResponse(403, 'step-up-required'),
    });
    const prompt = createStepUpPrompt();
    const remove = registerStepUp(app.client, prompt);
    const call = app.client.api.DELETE('/api/v1/auth/sessions/{id}' as never, {
      params: { path: { id: 'example' } },
    } as never);
    await expect.poll(() => prompt.isOpen()).toBe(true);
    remove();
    expect(prompt.isOpen()).toBe(false);
    await expect(call).rejects.toMatchObject({ code: 'step-up-required' });
    expect(app.fake.requests.map((r) => r.method)).toEqual(['DELETE']);
  });
});

describe('actions', () => {
  it('signIn starts the session', async () => {
    const app = setUp();
    expect(await signIn(app, { username: 'example-admin', password: goodPassword })).toBeUndefined();
    expect(app.session.getState()).toEqual({ status: 'authenticated', me: meFixture });
    expect(await app.bodies('/api/v1/auth/login')).toEqual([
      { username: 'example-admin', password: goodPassword },
    ]);
  });

  it('signIn reports a generic failure and a throttled one', async () => {
    let answer = () => problemResponse(401, 'login-failed');
    const app = setUp({ 'POST /api/v1/auth/login': () => answer() });
    expect(await signIn(app, { username: 'nobody', password: goodPassword })).toEqual({
      key: 'errors.loginFailed',
    });
    answer = () => problemResponse(429, 'rate-limited', { retry_after_seconds: 8 });
    expect(await signIn(app, { username: 'nobody', password: goodPassword })).toEqual({
      key: 'errors.throttledFor',
      values: { seconds: 8 },
    });
    expect(app.session.getState().status).toBe('loading');
  });

  it('completeSetup sends the token, the admin and the language, then signs in', async () => {
    const app = setUp({ 'POST /api/v1/setup': () => jsonResponse(meFixture, 201) });
    const failed = await completeSetup(app, {
      setupToken: token,
      username: 'example-admin',
      displayName: 'Example Admin',
      password: goodPassword,
      locale: 'vi',
    });
    expect(failed).toBeUndefined();
    expect(app.session.getState().status).toBe('authenticated');
    expect(await app.bodies('/api/v1/setup')).toEqual([
      {
        setup_token: token,
        admin: {
          username: 'example-admin',
          display_name: 'Example Admin',
          password: goodPassword,
          locale: 'vi',
        },
      },
    ]);
  });

  it('completeSetup asks the server again when setup was completed elsewhere', async () => {
    const app = setUp({
      'POST /api/v1/setup': () => problemResponse(410, 'setup-completed'),
      'GET /api/v1/auth/me': () => problemResponse(401, 'unauthenticated'),
    });
    const input = {
      setupToken: token,
      username: 'example-admin',
      displayName: 'Example Admin',
      password: goodPassword,
      locale: 'en' as const,
    };
    expect(await completeSetup(app, input)).toEqual({ key: 'errors.setupCompleted' });
    await expect
      .poll(() => app.session.getState())
      .toEqual({ status: 'anonymous', reason: 'none' });
  });

  it('changePassword sends both passwords and names a wrong current one', async () => {
    let answer = () => new Response(null, { status: 204 });
    const app = setUp({ 'POST /api/v1/auth/me/password': () => answer() });
    const passwords = { currentPassword: goodPassword, newPassword: otherPassword };
    expect(await changePassword(app, passwords)).toBeUndefined();
    expect(await app.bodies('/api/v1/auth/me/password')).toEqual([
      { current_password: goodPassword, new_password: otherPassword },
    ]);
    answer = () => problemResponse(401, 'login-failed');
    expect(await changePassword(app, passwords)).toEqual({ key: 'errors.wrongPassword' });
    answer = () => problemResponse(422, 'password-policy');
    expect(await changePassword(app, passwords)).toEqual({ key: 'errors.passwordPolicy' });
  });

  it('signOut ends the session, also one the server no longer knows, but not after other failures', async () => {
    let answer = () => new Response(null, { status: 204 });
    const app = setUp({ 'POST /api/v1/auth/logout': () => answer() });
    app.session.signedIn(meFixture);
    expect(await signOut(app)).toBeUndefined();
    expect(app.session.getState()).toEqual({ status: 'anonymous', reason: 'signed-out' });

    app.session.signedIn(meFixture);
    answer = () => problemResponse(401, 'unauthenticated');
    expect(await signOut(app)).toBeUndefined();
    expect(app.session.getState().status).toBe('anonymous');

    app.session.signedIn(meFixture);
    answer = () => problemResponse(500, 'internal-error');
    expect(await signOut(app)).toMatchObject({ key: 'errors.unexpected' });
    expect(app.session.getState().status).toBe('authenticated');
  });
});

describe('storage', () => {
  const sources = import.meta.glob<string>('./*.{ts,tsx}', {
    eager: true,
    query: '?raw',
    import: 'default',
  });

  it('no auth module touches browser storage or cookies', () => {
    const own = Object.entries(sources).filter(([path]) => !path.includes('.test.'));
    expect(own.length).toBeGreaterThan(5);
    for (const [path, text] of own) {
      expect(text, path).not.toMatch(/localStorage|sessionStorage|indexedDB|document\.cookie|caches\./);
    }
  });
});
