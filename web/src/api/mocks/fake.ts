// In-process fake of the API for Vitest: pass `fake.fetch` to createApiClient.
// It checks no credentials and keeps no session.
import type { components, paths } from '../gen/schema';
import { meFixture, setupStatusFixture, stepUpResultFixture, systemInfoFixture } from './fixtures';

export type FakeHandler = (request: Request) => Response | Promise<Response>;

export interface FakeApi {
  fetch: (request: Request) => Promise<Response>;
  /** Every request received, oldest first, with its body still readable. */
  requests: Request[];
}

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

export function problemResponse(
  status: number,
  code: components['schemas']['Problem']['code'],
  extra: Record<string, unknown> = {},
): Response {
  const correlationId = 'example-correlation-id';
  const problem = {
    type: `urn:onm:problem:${code}`,
    title: code,
    status,
    code,
    correlation_id: correlationId,
    ...extra,
  };
  return new Response(JSON.stringify(problem), {
    status,
    headers: { 'Content-Type': 'application/problem+json', 'X-Correlation-ID': correlationId },
  });
}

const m1Routes = {
  'GET /api/v1/setup': () => jsonResponse(setupStatusFixture),
  'POST /api/v1/auth/login': () => jsonResponse(meFixture),
  'GET /api/v1/auth/me': () => jsonResponse(meFixture),
  'POST /api/v1/auth/step-up': () => jsonResponse(stepUpResultFixture),
  'GET /api/v1/system/info': () => jsonResponse(systemInfoFixture),
} satisfies Partial<Record<`${'GET' | 'POST'} ${keyof paths}`, FakeHandler>>;

/**
 * Routes are keyed `METHOD /path`. `overrides` replaces or adds routes; any
 * other request is answered with a `404 not-found` problem. Like the server, it
 * refuses a `PATCH` that is not a JSON Merge Patch with `415`.
 */
export function createFakeApi(overrides: Record<string, FakeHandler> = {}): FakeApi {
  const routes = new Map<string, FakeHandler>(Object.entries({ ...m1Routes, ...overrides }));
  const requests: Request[] = [];
  return {
    requests,
    async fetch(request) {
      requests.push(request.clone());
      const mediaType = request.headers.get('Content-Type')?.split(';')[0]?.trim();
      if (request.method === 'PATCH' && mediaType !== 'application/merge-patch+json') {
        return problemResponse(415, 'unsupported-media-type');
      }
      const handler = routes.get(`${request.method} ${new URL(request.url).pathname}`);
      return handler === undefined ? problemResponse(404, 'not-found') : handler(request);
    },
  };
}
