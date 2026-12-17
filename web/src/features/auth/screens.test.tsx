import { renderToStaticMarkup } from 'react-dom/server';
import { createMemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createApiClient } from '../../api/client';
import { createFakeApi, jsonResponse, problemResponse, type FakeHandler } from '../../api/mocks';
import { App } from '../../app/App';
import { combineFeatures } from '../../app/features';
import { createServices } from '../../app/services';
import { createI18n, I18nProvider, type Locale } from '../../i18n';
import { placeholderPages } from '../../routes/pages';
import { buildRoutes, followSession } from '../../routes/routes';
import feature from './feature';
import { ErrorText, PasswordHints } from './parts';
import { passwordHints } from './passwordPolicy';
import { StepUpForm } from './StepUpDialog';

const signedOut = { 'GET /api/v1/auth/me': () => problemResponse(401, 'unauthenticated') };
const fresh = { 'GET /api/v1/setup': () => jsonResponse({ setup_required: true }) };

async function show(path: string, api: Record<string, FakeHandler> = {}, expected = path) {
  const fake = createFakeApi(api);
  const services = createServices({
    client: createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch }),
    locale: 'en',
    features: combineFeatures(placeholderPages, { auth: feature }),
  });
  const router = createMemoryRouter(buildRoutes(services), { initialEntries: [path] });
  followSession(router, services);
  await services.session.load();
  const settle = async (at: string) =>
    vi.waitFor(() => {
      const { initialized, location, navigation, revalidation } = router.state;
      expect([initialized, navigation.state, revalidation]).toEqual([true, 'idle', 'idle']);
      expect(location.pathname).toBe(at);
    });
  await settle(expected);
  const html = () => renderToStaticMarkup(<App services={services} router={router} />);
  return { ...services, router, settle, html };
}

function inLocale(locale: Locale, node: React.ReactNode) {
  return renderToStaticMarkup(<I18nProvider i18n={createI18n(locale)}>{node}</I18nProvider>);
}

/** The keyboard focus order: focusable controls in document order, by id or name. */
function focusOrder(html: string): string[] {
  const order: string[] = [];
  for (const [tag] of html.matchAll(/<(input|button|select|textarea|a)\b[^>]*>/g)) {
    expect(tag).not.toMatch(/tabindex="[1-9]/);
    if (/type="hidden"|disabled=""/.test(tag)) continue;
    const id = /\bid="([^"]+)"/.exec(tag)?.[1] ?? /\bname="([^"]+)"/.exec(tag)?.[1];
    const text = /<(\w+)/.exec(tag)?.[1];
    order.push(id ?? text ?? '?');
  }
  return order;
}

/** The attributes of the control with this id. */
function attrs(html: string, id: string): Record<string, string> {
  const tag = new RegExp(`<(?:input|button)\\b[^>]*\\bid="${id}"[^>]*>`).exec(html)?.[0];
  if (tag === undefined) throw new Error(`no control ${id}`);
  return Object.fromEntries([...tag.matchAll(/([\w-]+)="([^"]*)"/g)].map((m) => [m[1], m[2]]));
}

function form(html: string): string {
  const match = /<form[\s\S]*<\/form>/.exec(html);
  if (match === null) throw new Error('no form');
  return match[0];
}

describe('login screen', () => {
  it('has labelled fields with the right autocomplete, in a sensible focus order', async () => {
    const app = await show('/login', signedOut);
    const html = form(app.html());
    expect(html).toContain('<label for="login-username">Username</label>');
    expect(attrs(html, 'login-username')).toMatchObject({ name: 'username', type: 'text', autoComplete: 'username', autofocus: '' });
    expect(attrs(html, 'login-password')).toMatchObject({ name: 'password', type: 'password', autoComplete: 'current-password' });
    expect(focusOrder(html)).toEqual(['login-username', 'login-password', 'button']);
    expect(html).toContain('<button type="submit">Sign in</button>');
    // Uncontrolled inputs: the markup never carries a typed value.
    expect(html).not.toMatch(/\bvalue=/);
  });

  it('explains an expired session', async () => {
    const app = await show('/inventory', { 'GET /api/v1/system/info': () => problemResponse(401, 'unauthenticated') });
    expect(app.html()).not.toContain('Your session has ended');
    await expect(app.client.api.GET('/api/v1/system/info')).rejects.toBeDefined();
    await app.settle('/login');
    expect(app.html()).toContain('<p class="auth-info" role="status">Your session has ended. Sign in again to continue.</p>');
  });

  it('does not show the expiry notice on a first visit', async () => {
    const app = await show('/login', signedOut);
    expect(app.html()).not.toContain('auth-info');
  });
});

describe('setup screen', () => {
  it('asks for the token, the admin and the password with live hints', async () => {
    const app = await show('/setup', fresh);
    const html = form(app.html());
    expect(focusOrder(html)).toEqual([
      'setup-token',
      'setup-username',
      'setup-display-name',
      'setup-password',
      'setup-repeat',
      'button',
    ]);
    expect(attrs(html, 'setup-token')).toMatchObject({ name: 'setup_token', type: 'text', autoComplete: 'off', autofocus: '' });
    expect(attrs(html, 'setup-username')).toMatchObject({ autoComplete: 'username' });
    expect(attrs(html, 'setup-display-name')).toMatchObject({ autoComplete: 'name' });
    expect(attrs(html, 'setup-password')).toMatchObject({ type: 'password', autoComplete: 'new-password', 'aria-describedby': 'setup-hints' });
    expect(attrs(html, 'setup-repeat')).toMatchObject({ type: 'password', autoComplete: 'new-password' });
    expect(html).toContain('<ul class="password-hints" id="setup-hints" aria-live="polite">');
    expect(html).toContain('At least 12 characters');
    expect(html).toContain('Not the same as the username');
    expect(html).not.toMatch(/\bvalue=/);
  });
});

describe('signed-in screens', () => {
  it('has change password and sign out in the top bar', async () => {
    const app = await show('/inventory');
    const html = app.html();
    expect(html).toMatch(/<div class="account-menu"><a [^>]*href="\/account\/password"[^>]*>Change password<\/a><button type="button">Sign out<\/button><\/div>/);
  });

  it('has a change password form', async () => {
    const app = await show('/account/password');
    const html = form(app.html());
    expect(focusOrder(html)).toEqual(['password-current', 'password-new', 'password-repeat', 'button']);
    expect(attrs(html, 'password-current')).toMatchObject({ type: 'password', autoComplete: 'current-password', autofocus: '' });
    expect(attrs(html, 'password-new')).toMatchObject({ type: 'password', autoComplete: 'new-password' });
    expect(html).toContain('Not the same as the username');
  });

  it('keeps the step-up dialog closed until a call needs it', async () => {
    const app = await show('/');
    expect(app.html()).toContain('<dialog class="step-up" aria-labelledby="step-up-title" aria-describedby="step-up-body"></dialog>');
  });
});

describe('step-up dialog', () => {
  it('asks for the password, then offers confirm and cancel', () => {
    const html = inLocale('en', <StepUpForm open onSubmit={() => {}} onCancel={() => {}} />);
    expect(html).toContain('<h2 id="step-up-title">Confirm it is you</h2>');
    expect(attrs(html, 'step-up-password')).toMatchObject({ name: 'password', type: 'password', autoComplete: 'current-password', autofocus: '' });
    expect(focusOrder(html)).toEqual(['step-up-password', 'button', 'button']);
    expect(html).toContain('<button type="submit">Confirm</button><button type="button">Cancel</button>');
  });

  it('is translated', () => {
    const html = inLocale('vi', <StepUpForm open onSubmit={() => {}} onCancel={() => {}} />);
    expect(html).toContain('Xác nhận danh tính');
    expect(html).toContain('Huỷ');
  });
});

describe('messages and hints', () => {
  it('render the throttled delay in both languages, with an alert role', () => {
    const message = { key: 'errors.throttledFor', values: { seconds: 30 } };
    expect(inLocale('en', <ErrorText message={message} />)).toBe(
      '<p class="auth-error" role="alert">Too many attempts. Try again in 30 seconds.</p>',
    );
    expect(inLocale('vi', <ErrorText message={message} />)).toContain('Hãy thử lại sau 30 giây.');
  });

  it('show a correlation id as text only', () => {
    const html = inLocale('en', <ErrorText message={{ key: 'errors.unexpected', correlationId: '<b>x</b>' }} />);
    expect(html).toContain('Reference: <bdi class="untrusted">&lt;b&gt;x&lt;/b&gt;</bdi>');
  });

  it('mark met and unmet hints for screen readers', () => {
    const hints = passwordHints({ password: 'short', repeat: 'short' });
    const html = inLocale('en', <PasswordHints hints={hints} id="h" />);
    expect(html).toContain('<li class="unmet"><span class="visually-hidden">Not yet:</span>At least 12 characters</li>');
    expect(html).toContain('<li class="met"><span class="visually-hidden">Done:</span>Both entries match</li>');
  });

  it('has a text for every message key the actions can return', async () => {
    const en = (await import('./locales/en.json')).default as { errors: Record<string, string> };
    const keys = ['loginFailed', 'wrongPassword', 'throttled', 'throttledFor', 'passwordPolicy', 'setupToken',
      'setupCompleted', 'incomplete', 'invalid', 'stepUpNotAvailable', 'expired', 'network', 'unexpected'];
    for (const key of keys) expect(en.errors[key], key).toBeTypeOf('string');
  });
});

