import { createServer, type IncomingHttpHeaders, type RequestListener, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { setFlagsFromString } from 'node:v8';
import { runInNewContext } from 'node:vm';
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  createFakeApi,
  jsonResponse,
  loginRequestFixture,
  meFixture,
  problemResponse,
  stepUpRequestFixture,
  systemInfoFixture,
  type FakeHandler,
} from '../mocks';
import { createApiClient } from './client';
import { ApiError } from './errors';

const baseUrl = 'http://onm.test';
const id = '00000000-0000-4000-8000-000000000009';

function setup(routes: Record<string, FakeHandler> = {}) {
  const fake = createFakeApi(routes);
  const client = createApiClient({ baseUrl, fetch: fake.fetch });
  const sent = () => fake.requests.map((r) => `${r.method} ${new URL(r.url).pathname}`);
  return { ...client, fake, sent };
}

async function failure(call: Promise<unknown>): Promise<ApiError> {
  const error = await call.then(
    () => undefined,
    (e: unknown) => e,
  );
  expect(error).toBeInstanceOf(ApiError);
  return error as ApiError;
}

setFlagsFromString('--expose-gc');
const gc = runInNewContext('gc') as () => void;

/**
 * Forces garbage collection. Abort tests need it: in Node a `Request` follows an
 * abort through weak references, so a lost link shows only after a collection.
 */
async function collectGarbage(): Promise<void> {
  const canary = new WeakRef({});
  for (let round = 0; round < 5; round += 1) {
    // A new task each time: weak targets are held until the current one ends,
    // and finalizers that drop abort listeners run between collections.
    await new Promise((resolve) => setTimeout(resolve, 5));
    gc();
  }
  expect(canary.deref()).toBeUndefined();
}

describe('request rules', () => {
  const ok: FakeHandler = () => jsonResponse({});
  const routes = {
    [`PATCH /api/v1/auth/me`]: ok,
    [`PUT /api/v1/settings/example.key`]: ok,
    [`DELETE /api/v1/sites/${id}`]: () => new Response(null, { status: 204 }),
  };

  it('sends X-ONM-Request: 1 on every non-GET request and not on GET (D17)', async () => {
    const { api, fake } = setup(routes);

    await api.GET('/api/v1/auth/me');
    await api.POST('/api/v1/auth/login', { body: loginRequestFixture });
    await api.PATCH('/api/v1/auth/me', {
      body: { display_name: 'Example' },
      params: { header: { 'If-Match': '"1"' } },
    });
    await api.PUT('/api/v1/settings/{key}', {
      body: { value: true },
      params: { path: { key: 'example.key' }, header: { 'If-Match': '"1"' } },
    });
    await api.DELETE('/api/v1/sites/{siteId}', {
      params: { path: { siteId: id }, header: { 'If-Match': '"1"' } },
    });

    expect(fake.requests.map((r) => [r.method, r.headers.get('X-ONM-Request')])).toEqual([
      ['GET', null],
      ['POST', '1'],
      ['PATCH', '1'],
      ['PUT', '1'],
      ['DELETE', '1'],
    ]);
  });

  it('sends a fresh Idempotency-Key on every POST and on nothing else (D13)', async () => {
    const { api, fake } = setup(routes);

    await api.POST('/api/v1/auth/login', { body: loginRequestFixture });
    await api.POST('/api/v1/auth/login', { body: loginRequestFixture });
    await api.GET('/api/v1/auth/me');
    await api.DELETE('/api/v1/sites/{siteId}', {
      params: { path: { siteId: id }, header: { 'If-Match': '"1"' } },
    });

    const [first, second, get, del] = fake.requests.map((r) => r.headers.get('Idempotency-Key'));
    expect(first).toMatch(/^[0-9a-f-]{36}$/);
    expect(second).toMatch(/^[0-9a-f-]{36}$/);
    expect(second).not.toBe(first);
    expect(get).toBeNull();
    expect(del).toBeNull();
  });

  it('sends a PATCH body as application/merge-patch+json and no other body so (D8)', async () => {
    const { api, fake } = setup(routes);
    const params = { header: { 'If-Match': '"1"' } };

    const patched = await api.PATCH('/api/v1/auth/me', { body: { display_name: 'Example' }, params });
    await api.PATCH('/api/v1/auth/me', {
      body: { display_name: 'Example' },
      params,
      headers: { 'Content-Type': 'application/json' },
    });
    await api.POST('/api/v1/auth/login', { body: loginRequestFixture });

    expect(patched.response.status).toBe(200);
    expect(fake.requests.map((r) => r.headers.get('Content-Type'))).toEqual([
      'application/merge-patch+json',
      'application/merge-patch+json',
      'application/json',
    ]);
    expect(await fake.requests[0]?.json()).toEqual({ display_name: 'Example' });
  });

  it('rejects a per-call fetch, which would bypass the rules', async () => {
    const { api, fake } = setup();
    const other = vi.fn(async () => jsonResponse(meFixture));

    await expect(api.GET('/api/v1/auth/me', { fetch: other })).rejects.toThrow(/per-call fetch/);

    expect(other).not.toHaveBeenCalled();
    expect(fake.requests).toHaveLength(0);
  });

  it('keeps an Idempotency-Key chosen by the caller', async () => {
    const { api, fake } = setup();

    await api.POST('/api/v1/auth/login', {
      body: loginRequestFixture,
      headers: { 'Idempotency-Key': 'chosen-by-caller' },
    });

    expect(fake.requests[0]?.headers.get('Idempotency-Key')).toBe('chosen-by-caller');
  });

  it('uses same-origin credentials and follows redirects, whatever the call asks', async () => {
    const { api, fake } = setup();

    await api.GET('/api/v1/auth/me');
    await api.GET('/api/v1/auth/me', { credentials: 'include', redirect: 'manual' });

    for (const request of fake.requests) {
      expect(request.credentials).toBe('same-origin');
      expect(request.redirect).toBe('follow');
    }
  });

  it('uses the global fetch when none is given', async () => {
    const spy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse(systemInfoFixture));
    try {
      const { data } = await createApiClient({ baseUrl }).api.GET('/api/v1/system/info');
      expect(data).toEqual(systemInfoFixture);
      expect(spy).toHaveBeenCalledOnce();
    } finally {
      spy.mockRestore();
    }
  });
});

describe('errors', () => {
  it('parses problem+json into ApiError (D14, D15)', async () => {
    const { api } = setup({
      'POST /api/v1/auth/login': () =>
        problemResponse(422, 'validation-failed', {
          detail: 'Check the highlighted fields.',
          errors: [{ pointer: '/username', code: 'required' }, 'not a field error'],
          merged_into_id: id,
        }),
    });

    const error = await failure(api.POST('/api/v1/auth/login', { body: loginRequestFixture }));

    expect(error).toMatchObject({
      status: 422,
      code: 'validation-failed',
      title: 'validation-failed',
      detail: 'Check the highlighted fields.',
      correlationId: 'example-correlation-id',
      fieldErrors: [{ pointer: '/username', code: 'required' }],
    });
    expect(error.problem.merged_into_id).toBe(id);
    expect(error.message).not.toContain(loginRequestFixture.password);
  });

  it('keeps a problem code it does not know (rule 1)', async () => {
    const { api } = setup({
      'GET /api/v1/auth/me': () =>
        new Response(JSON.stringify({ code: 'added-later', extra: 1 }), { status: 409 }),
    });

    const error = await failure(api.GET('/api/v1/auth/me'));

    expect(error).toMatchObject({ status: 409, code: 'added-later', fieldErrors: [] });
  });

  it.each(['<html>Bad Gateway</html>', '', '[1]', 'null'])(
    'reports a body that is not a problem object (%j) as unknown',
    async (body) => {
      const { api } = setup({
        'GET /api/v1/auth/me': () =>
          new Response(body, { status: 502, headers: { 'X-Correlation-ID': 'from-header' } }),
      });

      const error = await failure(api.GET('/api/v1/auth/me'));

      expect(error).toMatchObject({ status: 502, code: 'unknown', correlationId: 'from-header' });
    },
  );

  it('passes network failures through unchanged', async () => {
    const down = new TypeError('network down');
    const { api } = createApiClient({ baseUrl, fetch: () => Promise.reject(down) });

    await expect(api.GET('/api/v1/auth/me')).rejects.toBe(down);
  });

  it('ignores unknown response members and enum values (rule 1)', async () => {
    const newer = { ...meFixture, auth_method: 'added-later', added_later: { a: 1 } };
    const { api } = setup({ 'GET /api/v1/auth/me': () => jsonResponse(newer) });

    const { data } = await api.GET('/api/v1/auth/me');

    expect(data).toEqual(newer);
  });
});

describe('step-up (rule 6)', () => {
  const create = 'POST /api/v1/sites';
  const body = { slug: 'example', name: 'Example', timezone: 'UTC' };
  const required = () => problemResponse(403, 'step-up-required');

  /** Refuses the first `refusals` calls with step-up-required. */
  function protectedRoute(refusals: number): FakeHandler {
    let calls = 0;
    return () => (calls++ < refusals ? required() : jsonResponse({ id }, 201));
  }

  it('prompts, steps up and retries once with the same body and key', async () => {
    const { api, fake, sent, setStepUpHandler } = setup({ [create]: protectedRoute(1) });
    const handler = vi.fn(async () => stepUpRequestFixture.password);
    setStepUpHandler(handler);

    const { data, response } = await api.POST('/api/v1/sites', { body });

    expect(response.status).toBe(201);
    expect(data).toEqual({ id });
    expect(handler).toHaveBeenCalledOnce();
    expect(sent()).toEqual([create, 'POST /api/v1/auth/step-up', create]);
    const [first, stepUp, retry] = fake.requests;
    expect(await stepUp?.json()).toEqual(stepUpRequestFixture);
    expect(stepUp?.headers.get('X-ONM-Request')).toBe('1');
    expect(stepUp?.credentials).toBe('same-origin');
    expect(await retry?.json()).toEqual(body);
    expect(retry?.credentials).toBe('same-origin');
    expect(retry?.redirect).toBe('follow');
    expect(retry?.headers.get('X-ONM-Request')).toBe('1');
    expect(retry?.headers.get('Idempotency-Key')).toBe(first?.headers.get('Idempotency-Key'));
    expect(stepUp?.headers.get('Idempotency-Key')).not.toBe(first?.headers.get('Idempotency-Key'));
  });

  it('does not retry a second time', async () => {
    const { api, sent, setStepUpHandler } = setup({ [create]: protectedRoute(2) });
    const handler = vi.fn(async () => stepUpRequestFixture.password);
    setStepUpHandler(handler);

    const error = await failure(api.POST('/api/v1/sites', { body }));

    expect(error.code).toBe('step-up-required');
    expect(handler).toHaveBeenCalledOnce();
    expect(sent()).toHaveLength(3);
  });

  it('reports the original error when the user cancels', async () => {
    const { api, sent, setStepUpHandler } = setup({ [create]: required });
    setStepUpHandler(async () => null);

    const error = await failure(api.POST('/api/v1/sites', { body }));

    expect(error.code).toBe('step-up-required');
    expect(sent()).toEqual([create]);
  });

  it('reports the failure of stepUp and does not retry', async () => {
    const { api, sent, setStepUpHandler } = setup({
      [create]: required,
      'POST /api/v1/auth/step-up': () => problemResponse(429, 'rate-limited'),
    });
    setStepUpHandler(async () => stepUpRequestFixture.password);

    const error = await failure(api.POST('/api/v1/sites', { body }));

    expect(error.code).toBe('rate-limited');
    expect(sent()).toEqual([create, 'POST /api/v1/auth/step-up']);
  });

  it('never prompts for a refusal of stepUp itself', async () => {
    const { api, sent, setStepUpHandler } = setup({ 'POST /api/v1/auth/step-up': required });
    const handler = vi.fn(async () => stepUpRequestFixture.password);
    setStepUpHandler(handler);

    await failure(api.POST('/api/v1/auth/step-up', { body: stepUpRequestFixture }));

    expect(handler).not.toHaveBeenCalled();
    expect(sent()).toHaveLength(1);
  });

  it('sends no password when the call was aborted during the prompt', async () => {
    const controller = new AbortController();
    const fake = createFakeApi({ [create]: required });
    const { api, setStepUpHandler } = createApiClient({
      baseUrl,
      // Like the real fetch, refuse a request whose signal is aborted.
      fetch: async (request) => {
        request.signal.throwIfAborted();
        return fake.fetch(request);
      },
    });
    setStepUpHandler(async () => {
      await collectGarbage();
      controller.abort();
      return stepUpRequestFixture.password;
    });

    await expect(
      api.POST('/api/v1/sites', { body, signal: controller.signal }),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(fake.requests).toHaveLength(1);
  });

  describe('parallel refusals', () => {
    const stepUp = 'POST /api/v1/auth/step-up';

    /** Refuses `create` until a `stepUp` has succeeded. */
    function session(stepUpAnswer: () => Response = () => jsonResponse({})) {
      let elevated = false;
      const context = setup({
        [create]: () => (elevated ? jsonResponse({ id }, 201) : required()),
        [stepUp]: () => {
          const answer = stepUpAnswer();
          elevated ||= answer.ok;
          return answer;
        },
      });
      const post = (signal?: AbortSignal) => context.api.POST('/api/v1/sites', { body, signal });
      const stepUps = () => context.sent().filter((line) => line === stepUp).length;
      return { ...context, post, stepUps };
    }

    /** A prompt that stays open until the test answers it. */
    function openPrompt() {
      let answer: (password: string | null) => void = () => {};
      const handler = vi.fn(
        () =>
          new Promise<string | null>((resolve) => {
            answer = resolve;
          }),
      );
      return { handler, answer: (password: string | null) => answer(password) };
    }

    /** Waits until `count` calls have been refused and have joined the prompt. */
    async function refused(sent: () => string[], count: number) {
      await vi.waitFor(() => expect(sent().filter((line) => line === create)).toHaveLength(count));
      await new Promise((resolve) => setTimeout(resolve, 10));
    }

    it('share one prompt and one stepUp, and each retries', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);

      const calls = [post(), post(), post()];
      await refused(sent, 3);
      prompt.answer(stepUpRequestFixture.password);

      const results = await Promise.all(calls);
      expect(results.map((r) => r.response.status)).toEqual([201, 201, 201]);
      expect(prompt.handler).toHaveBeenCalledOnce();
      expect(stepUps()).toBe(1);
      expect(sent()).toHaveLength(7);
    });

    it('share the failure of stepUp, and the next refusal prompts again', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session(() =>
        problemResponse(401, 'login-failed'),
      );
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);

      const calls = [post(), post()].map(failure);
      await refused(sent, 2);
      prompt.answer(stepUpRequestFixture.password);

      expect((await Promise.all(calls)).map((e) => e.code)).toEqual(['login-failed', 'login-failed']);
      expect(stepUps()).toBe(1);
      const next = failure(post());
      await refused(sent, 3);
      prompt.answer(null);
      expect((await next).code).toBe('step-up-required');
      expect(prompt.handler).toHaveBeenCalledTimes(2);
    });

    it('each keep their own error when the user cancels', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);

      const calls = [post(), post()].map(failure);
      await refused(sent, 2);
      prompt.answer(null);

      const [first, second] = await Promise.all(calls);
      expect([first?.code, second?.code]).toEqual(['step-up-required', 'step-up-required']);
      expect(first).not.toBe(second);
      expect(stepUps()).toBe(0);
    });

    it('go on when one of them is aborted while the prompt is open', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);
      const controller = new AbortController();

      const aborted = post(controller.signal);
      const kept = post();
      await refused(sent, 2);
      await collectGarbage();
      controller.abort();

      // Rejects while the prompt is still open.
      await expect(aborted).rejects.toMatchObject({ name: 'AbortError' });
      prompt.answer(stepUpRequestFixture.password);
      expect((await kept).response.status).toBe(201);
      expect(stepUps()).toBe(1);
    });

    it('send no password when the only waiter was aborted before the prompt is answered', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);
      const controller = new AbortController();

      const aborted = post(controller.signal).catch((e: unknown) => e);
      await refused(sent, 1);
      await collectGarbage();
      controller.abort();
      // Answered at once: the password must not go out even if nobody has seen
      // the rejection yet.
      prompt.answer(stepUpRequestFixture.password);

      expect(await aborted).toMatchObject({ name: 'AbortError' });
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(stepUps()).toBe(0);
      expect(sent()).toEqual([create]);
    });

    it('send no password when all were aborted, and a later call reuses the open prompt', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const prompt = openPrompt();
      setStepUpHandler(prompt.handler);
      const controller = new AbortController();

      const aborted = post(controller.signal);
      await refused(sent, 1);
      await collectGarbage();
      controller.abort();
      await expect(aborted).rejects.toMatchObject({ name: 'AbortError' });
      const later = post();
      await refused(sent, 2);
      expect(stepUps()).toBe(0);
      prompt.answer(stepUpRequestFixture.password);

      expect((await later).response.status).toBe(201);
      expect(prompt.handler).toHaveBeenCalledOnce();
    });

    it('do not wait for the prompt of a handler that was replaced', async () => {
      const { post, sent, stepUps, setStepUpHandler } = session();
      const stale = openPrompt();
      setStepUpHandler(stale.handler);
      const controller = new AbortController();
      const first = post(controller.signal);
      await refused(sent, 1);
      await collectGarbage();
      controller.abort();
      await expect(first).rejects.toMatchObject({ name: 'AbortError' });

      setStepUpHandler(async () => stepUpRequestFixture.password);

      expect((await post()).response.status).toBe(201);
      stale.answer(stepUpRequestFixture.password);
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(stepUps()).toBe(1);
    });
  });

  it('rejects with the error of a handler that throws at once', async () => {
    const { api, setStepUpHandler } = setup({ [create]: required });
    const broken = new Error('no dialog');
    setStepUpHandler(() => {
      throw broken;
    });

    await expect(api.POST('/api/v1/sites', { body })).rejects.toBe(broken);
  });

  it('aborts stepUp itself when its only waiter is aborted', async () => {
    const controller = new AbortController();
    let stepUpSignal: AbortSignal | undefined;
    const fake = createFakeApi({
      [create]: required,
      'POST /api/v1/auth/step-up': async () => {
        await collectGarbage();
        controller.abort();
        return new Promise<Response>(() => {});
      },
    });
    const { api, setStepUpHandler } = createApiClient({
      baseUrl,
      fetch: (request) => {
        if (request.url.endsWith('/step-up')) stepUpSignal = request.signal;
        return fake.fetch(request);
      },
    });
    setStepUpHandler(async () => stepUpRequestFixture.password);

    await expect(
      api.POST('/api/v1/sites', { body, signal: controller.signal }),
    ).rejects.toMatchObject({ name: 'AbortError' });
    expect(stepUpSignal?.aborted).toBe(true);
    expect(fake.requests).toHaveLength(2);
  });

  it.each(['permission-denied', 'step-up-not-available', 'csrf-check-failed'] as const)(
    'does not prompt on 403 %s',
    async (code) => {
      const { api, setStepUpHandler } = setup({ [create]: () => problemResponse(403, code) });
      const handler = vi.fn(async () => stepUpRequestFixture.password);
      setStepUpHandler(handler);

      expect((await failure(api.POST('/api/v1/sites', { body }))).code).toBe(code);
      expect(handler).not.toHaveBeenCalled();
    },
  );

  it('throws without a handler, also after it was removed', async () => {
    const { api, sent, setStepUpHandler } = setup({ [create]: required });
    await failure(api.POST('/api/v1/sites', { body }));
    const handler = vi.fn(async () => stepUpRequestFixture.password);
    setStepUpHandler(handler)();

    await failure(api.POST('/api/v1/sites', { body }));

    expect(handler).not.toHaveBeenCalled();
    expect(sent()).toHaveLength(2);
  });
});

describe('abort of a request in flight, after garbage collection', () => {
  let server: Server | undefined;

  afterEach(() => {
    server?.closeAllConnections();
    server?.close();
    server = undefined;
  });

  // The real fetch against a server that never answers the request under test.
  /** Serves one request on a local port and returns the base URL. */
  async function serve(listener: RequestListener): Promise<string> {
    server = createServer(listener);
    await new Promise<void>((resolve) => server?.listen(0, '127.0.0.1', resolve));
    return `http://127.0.0.1:${(server?.address() as AddressInfo).port}`;
  }

  it('cancels the download of the answer', async () => {
    const url = await serve((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.write('{'); // never finished
    });
    const { api } = createApiClient({ baseUrl: url });
    let answered: () => void = () => {};
    const headers = new Promise<void>((resolve) => {
      answered = resolve;
    });
    api.use({
      onResponse() {
        answered();
      },
    });
    const controller = new AbortController();

    const outcome = api
      .GET('/api/v1/auth/me', { signal: controller.signal })
      .catch((e: unknown) => e);
    await headers;
    await collectGarbage();
    controller.abort();

    expect(await outcome).toMatchObject({ name: 'AbortError' });
  });

  it.each([
    ['the first request', 1],
    ['the retry after step-up', 2],
  ])('cancels %s', async (_name, hanging) => {
    let creates = 0;
    let arrived: () => void = () => {};
    const inFlight = new Promise<void>((resolve) => {
      arrived = resolve;
    });
    const url = await serve((req, res) => {
      req.resume();
      if (req.url?.endsWith('/step-up')) {
        res.writeHead(200, { 'Content-Type': 'application/json' });
        res.end('{}');
      } else if (++creates === hanging) {
        arrived();
      } else {
        res.writeHead(403, { 'Content-Type': 'application/problem+json' });
        res.end(JSON.stringify({ code: 'step-up-required' }));
      }
    });
    const { api, setStepUpHandler } = createApiClient({ baseUrl: url });
    setStepUpHandler(async () => stepUpRequestFixture.password);
    const controller = new AbortController();

    const outcome = api
      .POST('/api/v1/sites', {
        body: { slug: 'example', name: 'Example', timezone: 'UTC' },
        signal: controller.signal,
      })
      .catch((e: unknown) => e);
    await inFlight;
    await collectGarbage();
    controller.abort();

    expect(await outcome).toMatchObject({ name: 'AbortError' });
    expect(creates).toBe(hanging);
  });
});

// A real server and the real fetch: a fake cannot prove that a 307 is followed.
describe('merged device redirect (rule 5, D20)', () => {
  let server: Server | undefined;

  afterEach(() => {
    server?.closeAllConnections();
    server?.close();
    server = undefined;
  });

  it('follows 307 to the survivor', async () => {
    const survivor = '00000000-0000-4000-8000-00000000000a';
    const seen: [string | undefined, IncomingHttpHeaders][] = [];
    server = createServer((req, res) => {
      seen.push([req.url, req.headers]);
      if (req.url === `/api/v1/devices/${id}`) {
        res.writeHead(307, {
          Location: `/api/v1/devices/${survivor}`,
          'Content-Type': 'application/problem+json',
        });
        res.end(JSON.stringify({ code: 'device-merged', merged_into_id: survivor }));
        return;
      }
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ id: survivor }));
    });
    await new Promise<void>((resolve) => server?.listen(0, '127.0.0.1', resolve));
    const { port } = server.address() as AddressInfo;
    const { api } = createApiClient({ baseUrl: `http://127.0.0.1:${port}` });

    const { data, response } = await api.GET('/api/v1/devices/{deviceId}', {
      params: { path: { deviceId: id } },
    });

    expect(seen.map(([url]) => url)).toEqual([
      `/api/v1/devices/${id}`,
      `/api/v1/devices/${survivor}`,
    ]);
    expect(response.redirected).toBe(true);
    expect(data?.id).toBe(survivor);
  });
});
