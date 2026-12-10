import { renderToStaticMarkup } from 'react-dom/server';
import { createMemoryRouter, type RouteObject } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createApiClient } from '../api/client';
import {
  createFakeApi,
  jsonResponse,
  meFixture,
  problemResponse,
  type FakeHandler,
} from '../api/mocks';
import { App } from '../app/App';
import { combineFeatures, type FeatureModule } from '../app/features';
import { createServices } from '../app/services';
import type { Locale } from '../i18n';
import { placeholderPages } from './pages';
import { buildRoutes, followSession } from './routes';

const info = '/api/v1/system/info';
const signedOutRoutes = { 'GET /api/v1/auth/me': () => problemResponse(401, 'unauthenticated') };
const freshRoutes = { 'GET /api/v1/setup': () => jsonResponse({ setup_required: true }) };

interface Options {
  api?: Record<string, FakeHandler>;
  locale?: Locale;
  features?: Record<string, FeatureModule>;
  prepare?: (routes: RouteObject[]) => void;
}

function start(path: string, options: Options = {}) {
  const fake = createFakeApi(options.api);
  const services = createServices({
    client: createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch }),
    locale: options.locale ?? 'en',
    features: combineFeatures(placeholderPages, options.features ?? {}),
  });
  const routes = buildRoutes(services);
  options.prepare?.(routes);
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  followSession(router, services);
  const loaded = services.session.load();
  const at = async (expected: string) => {
    await loaded;
    await vi.waitFor(() => {
      const { initialized, location, navigation, revalidation } = router.state;
      expect([initialized, navigation.state, revalidation]).toEqual([true, 'idle', 'idle']);
      expect(location.pathname + location.search).toBe(expected);
    });
  };
  const html = () => renderToStaticMarkup(<App services={services} router={router} />);
  return { ...services, router, loaded, at, html };
}

function findRoute(routes: RouteObject[], path: string): RouteObject | undefined {
  for (const route of routes) {
    const found = route.path === path ? route : findRoute(route.children ?? [], path);
    if (found !== undefined) return found;
  }
  return undefined;
}

describe('auth guard', () => {
  it.each(['/', '/inventory', '/login', '/nothing-here'])(
    'sends %s to /setup on a fresh server',
    async (path) => {
      const app = start(path, { api: freshRoutes });
      await app.at('/setup');
      expect(app.html()).toContain('First-time setup');
    },
  );

  it.each(['/', '/inventory', '/setup', '/nothing-here'])(
    'sends %s to /login without a session',
    async (path) => {
      const app = start(path, { api: signedOutRoutes });
      await app.at('/login');
      expect(app.html()).toContain('Sign in');
      expect(app.html()).not.toContain('class="sidebar"');
    },
  );

  it.each(['/login', '/setup'])('sends a signed-in visitor of %s to the app', async (path) => {
    await start(path).at('/');
  });

  it('shows nothing of the app before the server has answered', () => {
    const app = start('/inventory');
    expect(app.html()).not.toContain('Inventory');
  });

  it('returns to the refused page after signing in', async () => {
    const app = start('/inventory?q=1', { api: signedOutRoutes });
    await app.at('/login');
    app.session.signedIn(meFixture);
    await app.at('/inventory?q=1');
  });

  it('redirects on an expired session, hides the app at once, and returns later', async () => {
    const app = start('/inventory', {
      api: { [`GET ${info}`]: () => problemResponse(401, 'unauthenticated') },
    });
    await app.at('/inventory');
    expect(app.html()).toContain('Example Admin');
    await expect(app.client.api.GET(info)).rejects.toBeDefined();
    expect(app.html()).not.toContain('Example Admin');
    await app.at('/login');
    app.session.signedIn(meFixture);
    await app.at('/inventory');
  });

  it('forgets the page after signing out', async () => {
    const app = start('/inventory');
    await app.at('/inventory');
    app.session.signedOut();
    await app.at('/login');
    app.session.signedIn(meFixture);
    await app.at('/');
  });

  it('shows a retry screen, without moving, when the server cannot be asked', async () => {
    const app = start('/inventory', {
      api: { 'GET /api/v1/setup': () => problemResponse(500, 'internal-error') },
    });
    await app.at('/inventory');
    expect(app.html()).toContain('Cannot reach the server');
    expect(app.html()).not.toContain('class="sidebar"');
  });
});

// Memory history reads `//host/x` as a host, so the loaders are called with the
// request a browser history would build.
describe('return after sign-in', () => {
  it.each([
    'http://onm.test//other.example/phish',
    'http://onm.test/.//other.example/dot',
    String.raw`http://onm.test\\other.example/backslash`,
  ])('stays on this origin after %s', async (url) => {
    const app = start('/login', { api: signedOutRoutes });
    await app.at('/login');
    const routes = buildRoutes(app);
    const visit = async (area: string, requested: string) => {
      const loader = routes[0]?.children?.find((route) => route.id === area)?.loader;
      if (typeof loader !== 'function') throw new Error('route table changed');
      const result: unknown = await loader({ request: new Request(requested) } as never);
      return result instanceof Response ? result.headers.get('Location') : null;
    };
    expect(await visit('app', url)).toBe('/login');
    app.session.signedIn(meFixture);
    const target = await visit('login', 'http://onm.test/login');
    expect(target?.startsWith('/other.example/')).toBe(true);
  });
});

// A path with two leading slashes is not a known page, so it is guarded like any
// app page; reduced to one slash it can name a sign-in screen.
describe('return page that is a sign-in screen', () => {
  it.each([
    'http://onm.test//login',
    'http://onm.test//setup',
    'http://onm.test//%6Cogin',
    'http://onm.test//LOGIN',
  ])('ends in the app, without a loop, after %s', async (url) => {
    const app = start('/login', { api: signedOutRoutes });
    await app.at('/login');
    const routes = buildRoutes(app);
    const visit = async (path: string) => {
      const area = /^\/(login|setup)$/i.exec(decodeURI(path))?.[1]?.toLowerCase() ?? 'app';
      const loader = routes[0]?.children?.find((route) => route.id === area)?.loader;
      if (typeof loader !== 'function') throw new Error('route table changed');
      const request = new Request(`http://onm.test${path}`);
      const result: unknown = await loader({ request } as never);
      return result instanceof Response ? result.headers.get('Location') : null;
    };
    expect(await visit(url.slice('http://onm.test'.length))).toBe('/login');
    app.session.signedIn(meFixture);

    const seen = ['/login'];
    for (let next = await visit('/login'); next !== null; next = await visit(next)) {
      seen.push(next);
      expect(seen.length).toBeLessThan(5);
    }
    expect(seen.at(-1)).toBe('/');
  });
});

describe('shell', () => {
  it('has a top bar, a sidebar and the page', async () => {
    const app = start('/inventory');
    await app.at('/inventory');
    const html = app.html();
    expect(html).toContain('class="topbar"');
    expect(html).toContain('aria-label="Main navigation"');
    expect(html).toContain('<h1>Inventory</h1>');
  });

  it.each(['/discovery', '/endpoints', '/topology', '/changes'])('has a slot at %s', async (path) => {
    const app = start(path);
    await app.at(path);
    expect(app.html()).toContain('There is nothing to show here yet.');
  });

  it('shows a 404 page inside the layout', async () => {
    const app = start('/nothing-here');
    await app.at('/nothing-here');
    expect(app.html()).toContain('Page not found');
    expect(app.html()).toContain('class="sidebar"');
  });

  it('renders in the saved language of the user', async () => {
    const me = { ...meFixture, user: { ...meFixture.user, locale: 'vi' } };
    const app = start('/inventory', { api: { 'GET /api/v1/auth/me': () => jsonResponse(me) } });
    await app.at('/inventory');
    expect(app.html()).toContain('<h1>Kho thiết bị</h1>');
  });

  it('renders in the browser language for a visitor', async () => {
    const app = start('/login', { api: signedOutRoutes, locale: 'vi' });
    await app.at('/login');
    expect(app.html()).toContain('Đăng nhập');
  });

  it('shows the display name as text', async () => {
    const me = { ...meFixture, user: { ...meFixture.user, display_name: '<b>x</b>' } };
    const app = start('/', { api: { 'GET /api/v1/auth/me': () => jsonResponse(me) } });
    await app.at('/');
    expect(app.html()).toContain('&lt;b&gt;x&lt;/b&gt;');
  });

  it('mounts what features provide', async () => {
    const features: Record<string, FeatureModule> = {
      auth: {
        pages: [{ area: 'login', path: '/login', Component: () => <p>feature-login</p> }],
        Overlay: () => <p>feature-overlay</p>,
      },
    };
    const app = start('/login', { api: signedOutRoutes, features });
    await app.at('/login');
    expect(app.html()).toContain('feature-login');
    expect(app.html()).toContain('feature-overlay');
  });

  it('keeps the layout and hides the error text when a route fails', async () => {
    // Without a DOM, a loader error is the way to reach a route boundary.
    const app = start('/inventory', {
      prepare(routes) {
        const page = findRoute(routes, '/inventory');
        if (page === undefined) throw new Error('route table changed');
        page.loader = () => {
          throw new Error('secret detail');
        };
      },
    });
    await app.at('/inventory');
    await vi.waitFor(() => expect(app.router.state.errors).not.toBeNull());
    const html = app.html();
    expect(html).toContain('Something went wrong');
    expect(html).toContain('class="sidebar"');
    expect(html).not.toContain('secret detail');
  });
});
