interface CursorPage {
  items: unknown[];
  page: { next_cursor: string | null };
}

/**
 * Walks a cursor-paginated list (SPEC-005 D9), one page per step.
 *
 * `next_cursor` is opaque and passed back unchanged. The filters are copied
 * when the walk starts, so they cannot change while paging (§3.8 rule 4).
 *
 * ```ts
 * for await (const page of iteratePages({ limit: 100 }, (query) =>
 *   api.GET('/api/v1/sites', { params: { query } }),
 * )) { ... }
 * ```
 */
export async function* iteratePages<Query extends object, Page extends CursorPage>(
  filters: Query,
  fetchPage: (query: Query & { cursor?: string }) => Promise<{ data?: Page }>,
): AsyncGenerator<Page, void, void> {
  const fixed: Query & { cursor?: string } = structuredClone(filters);
  let query = fixed;
  for (;;) {
    const { data } = await fetchPage(structuredClone(query));
    if (data === undefined) throw new Error('list call returned no page');
    yield data;
    const next = data.page.next_cursor;
    if (typeof next !== 'string') return;
    query = { ...fixed, cursor: next };
  }
}
