import { describe, expect, it } from 'vitest';
import { createFakeApi, jsonResponse, problemResponse } from '../mocks';
import { createApiClient } from './client';
import { iteratePages } from './paginate';

const baseUrl = 'http://onm.test';
const page = (ids: string[], next: string | null) =>
  jsonResponse({ items: ids.map((id) => ({ id })), page: { next_cursor: next, limit: 2 } });

describe('iteratePages (D9, rule 4)', () => {
  it('passes next_cursor back unchanged until it is null, with fixed filters', async () => {
    const opaque = 'a+b/c=&d e%20';
    const answers = [page(['1', '2'], opaque), page(['3'], ''), page([], null)];
    const fake = createFakeApi({ 'GET /api/v1/sites': () => answers.shift() ?? page([], null) });
    const { api } = createApiClient({ baseUrl, fetch: fake.fetch });
    const filters = { limit: 2, q: 'example' };

    const ids: string[] = [];
    for await (const result of iteratePages(filters, (query) =>
      api.GET('/api/v1/sites', { params: { query } }),
    )) {
      ids.push(...result.items.map((site) => site.id));
      filters.q = 'changed while paging';
    }

    expect(ids).toEqual(['1', '2', '3']);
    const queries = fake.requests.map((r) => Object.fromEntries(new URL(r.url).searchParams));
    expect(queries).toEqual([
      { limit: '2', q: 'example' },
      { limit: '2', q: 'example', cursor: opaque },
      { limit: '2', q: 'example', cursor: '' },
    ]);
  });

  it('fetches the next page only when asked for it', async () => {
    const fake = createFakeApi({ 'GET /api/v1/sites': () => page(['1'], 'more') });
    const { api } = createApiClient({ baseUrl, fetch: fake.fetch });

    const pages = iteratePages({}, (query) => api.GET('/api/v1/sites', { params: { query } }));
    await pages.next();

    expect(fake.requests).toHaveLength(1);
  });

  it('rejects with the ApiError of a failed page', async () => {
    const fake = createFakeApi({
      'GET /api/v1/sites': () => problemResponse(400, 'invalid-request'),
    });
    const { api } = createApiClient({ baseUrl, fetch: fake.fetch });

    const pages = iteratePages({}, (query) => api.GET('/api/v1/sites', { params: { query } }));

    await expect(pages.next()).rejects.toMatchObject({ code: 'invalid-request' });
  });
});
