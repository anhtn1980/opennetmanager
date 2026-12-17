import { prerender } from 'react-dom/static';
import { createMemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createApiClient } from '../../api/client';
import {
  createFakeApi,
  jsonResponse,
  meFixture,
  problemResponse,
  systemInfoFixture,
  type FakeHandler,
} from '../../api/mocks';
import { App } from '../../app/App';
import { combineFeatures } from '../../app/features';
import { createServices } from '../../app/services';
import type { Locale } from '../../i18n';
import { placeholderPages } from '../../routes/pages';
import { buildRoutes, followSession } from '../../routes/routes';
import feature from './feature';
import { forgetSystemInfo, systemInfo } from './systemInfo';

const info = 'GET /api/v1/system/info';
const fingerprint = Array.from({ length: 32 }, (_, i) => (i * 7 + 16).toString(16).toUpperCase()).join(':');

function start(path: string, api: Record<string, FakeHandler> = {}, locale: Locale = 'en') {
  const fake = createFakeApi(api);
  const services = createServices({
    client: createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch }),
    locale,
    features: combineFeatures(placeholderPages, { home: feature }),
  });
  const router = createMemoryRouter(buildRoutes(services), { initialEntries: [path] });
  followSession(router, services);
  const loaded = services.session.load();
  const at = async (expected: string) => {
    await loaded;
    await vi.waitFor(() => {
      const { initialized, location, navigation, revalidation } = router.state;
      expect([initialized, navigation.state, revalidation]).toEqual([true, 'idle', 'idle']);
      expect(location.pathname).toBe(expected);
    });
  };
  // Waits for the system info, which the page reads through Suspense.
  const html = async () => {
    const { prelude } = await prerender(<App services={services} router={router} />);
    return new Response(prelude).text();
  };
  return { ...services, fake, router, at, html };
}

const infoRequests = (app: ReturnType<typeof start>) =>
  app.fake.requests.filter((request) => new URL(request.url).pathname === '/api/v1/system/info');

describe('home page', () => {
  it('is the default page after sign-in and shows the user, version and missing fingerprint', async () => {
    const app = start('/login', { 'GET /api/v1/auth/me': () => problemResponse(401, 'unauthenticated') });
    await app.at('/login');
    app.session.signedIn(meFixture);
    await app.at('/');
    const html = await app.html();
    expect(html).toContain('<h1>Home</h1>');
    expect(html).toContain('Signed in as');
    expect(html).toContain(meFixture.user.display_name);
    expect(html).toContain(meFixture.user.username);
    expect(html).toContain(systemInfoFixture.version);
    expect(html).toContain('Not available: the server did not report the fingerprint of its TLS certificate.');
    expect(infoRequests(app)).toHaveLength(1);
  });

  it('shows the TLS fingerprint the server reports', async () => {
    const app = start('/', {
      [info]: () => jsonResponse({ ...systemInfoFixture, tls_certificate_sha256: fingerprint }),
    });
    await app.at('/');
    const html = await app.html();
    expect(html).toContain('TLS certificate fingerprint (SHA-256)');
    expect(html).toMatch(new RegExp(`<code><bdi class="untrusted">${fingerprint}</bdi></code>`));
  });

  it('shows server strings as text only', async () => {
    const app = start('/', {
      [info]: () => jsonResponse({ ...systemInfoFixture, version: '<img src=x onerror=alert(1)>' }),
    });
    await app.at('/');
    const html = await app.html();
    expect(html).not.toContain('<img');
    expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;');
  });

  it('is translated to Vietnamese', async () => {
    // The language follows the signed-in user.
    const me = { ...meFixture, user: { ...meFixture.user, locale: 'vi' as const } };
    const app = start('/', { 'GET /api/v1/auth/me': () => jsonResponse(me) }, 'vi');
    await app.at('/');
    const html = await app.html();
    expect(html).toContain('<h1>Trang chủ</h1>');
    expect(html).toContain('Phiên bản máy chủ');
    expect(html).toContain('Không có: máy chủ không cho biết dấu vân tay của chứng chỉ TLS.');
  });

  it('offers a retry when the server details cannot be loaded', async () => {
    const app = start('/', { [info]: () => problemResponse(500, 'internal-error') });
    await app.at('/');
    const html = await app.html();
    expect(html).toContain('role="alert"');
    expect(html).toContain('Server details are unavailable');
    expect(html).toContain('<button type="button">Try again</button>');
    expect(html).toContain(meFixture.user.display_name);
  });
});

describe('systemInfo', () => {
  it('asks once per client, keeps a failure, and asks again after forgetSystemInfo', async () => {
    let fail = true;
    const fake = createFakeApi({
      [info]: () => (fail ? problemResponse(500, 'internal-error') : jsonResponse(systemInfoFixture)),
    });
    const client = createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch });
    expect(await systemInfo(client)).toEqual({ ok: false });
    expect(await systemInfo(client)).toEqual({ ok: false });
    expect(fake.requests).toHaveLength(1);
    fail = false;
    forgetSystemInfo(client);
    expect(await systemInfo(client)).toEqual({ ok: true, info: systemInfoFixture });
    expect(await systemInfo(client)).toEqual({ ok: true, info: systemInfoFixture });
    expect(fake.requests).toHaveLength(2);
  });
});
