import { renderToStaticMarkup } from 'react-dom/server';
import { createMemoryRouter } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { createApiClient } from '../../api/client';
import { createFakeApi, jsonResponse, meFixture } from '../../api/mocks';
import { App } from '../../app/App';
import { combineFeatures } from '../../app/features';
import { createServices } from '../../app/services';
import type { Locale } from '../../i18n';
import { placeholderPages } from '../../routes/pages';
import { buildRoutes, followSession } from '../../routes/routes';
import feature from './feature';

async function renderInventory(locale: Locale) {
  // The language follows the signed-in user.
  const me = { ...meFixture, user: { ...meFixture.user, locale } };
  const fake = createFakeApi({ 'GET /api/v1/auth/me': () => jsonResponse(me) });
  const services = createServices({
    client: createApiClient({ baseUrl: 'http://onm.test', fetch: fake.fetch }),
    locale,
    features: combineFeatures(placeholderPages, { inventory: feature }),
  });
  const router = createMemoryRouter(buildRoutes(services), { initialEntries: ['/inventory'] });
  followSession(router, services);
  await services.session.load();
  await vi.waitFor(() => {
    const { initialized, location, navigation, revalidation } = router.state;
    expect([initialized, navigation.state, revalidation]).toEqual([true, 'idle', 'idle']);
    expect(location.pathname).toBe('/inventory');
  });
  const html = renderToStaticMarkup(<App services={services} router={router} />);
  const paths = fake.requests.map((request) => new URL(request.url).pathname);
  return { html, paths };
}

describe('inventory page', () => {
  it('shows the empty state in English', async () => {
    const { html } = await renderInventory('en');
    expect(html).toContain('<h1>Inventory</h1>');
    expect(html).toContain('No devices yet. Discovery arrives in M2.');
    expect(html).not.toContain('There is nothing to show here yet.');
  });

  it('shows the empty state in Vietnamese', async () => {
    const { html } = await renderInventory('vi');
    expect(html).toContain('<h1>Kho thiết bị</h1>');
    expect(html).toContain('Chưa có thiết bị nào. Chức năng dò tìm thiết bị sẽ có từ M2.');
  });

  it('calls no device API', async () => {
    const { paths } = await renderInventory('en');
    expect(paths).toEqual(['/api/v1/setup', '/api/v1/auth/me']);
  });
});
