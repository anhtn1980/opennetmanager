import createClient, { type Client } from 'openapi-fetch';
import type { paths } from '../gen/schema';
import { ApiError } from './errors';

const stepUpPath = '/api/v1/auth/step-up';
const mergePatchType = 'application/merge-patch+json';

/**
 * Asks the user for the current password (the UI supplies the prompt). Resolve
 * with `null` when the user cancels. The client passes the value to `stepUp`
 * and keeps no copy.
 *
 * Calls refused while a prompt or its `stepUp` is pending share it: one prompt,
 * one `stepUp`. Each call then retries on its own.
 */
export type StepUpHandler = () => Promise<string | null>;

export interface ApiClientOptions {
  /** Empty (the default) means the origin that served the UI. */
  baseUrl?: string;
  /** Replaces the network, for tests and mocks. */
  fetch?: (request: Request) => Promise<Response>;
}

export interface ApiClient {
  /**
   * Typed calls for every operation of `api/openapi.yaml`. A call resolves only
   * for a 2xx answer; any other answer rejects with {@link ApiError}, so the
   * `error` member of the result is never set. Network failures and aborts
   * reject with the error of `fetch`. A per-call `fetch` option would bypass
   * these rules and is rejected.
   *
   * When `stepUp` fails, the refused call rejects with the error of `stepUp`,
   * not with its own: a mistyped password can surface as `401 login-failed`
   * from, say, a `DELETE`. A handler that ends the session on `401` must
   * therefore act only on `code === 'unauthenticated'`. The prompt has already
   * resolved by then, so it cannot show the failure while still open.
   * Middleware sees these rejections in `onError` (once for `stepUp` and once
   * for each waiting call); `onResponse` never runs for a non-2xx answer.
   */
  api: Client<paths>;
  /** Registers the step-up prompt. Returns a function that removes it again. */
  setStepUpHandler(handler: StepUpHandler): () => void;
}

interface PendingStepUp {
  handler: StepUpHandler;
  controller: AbortController;
  /** Calls still waiting for the outcome. */
  waiters: number;
  /** True once the password has been handed to `stepUp`. */
  sending: boolean;
  done: Promise<boolean>;
}

/** The client rules of SPEC-005 §3.8 for the cookie-authenticated UI. */
export function createApiClient(options: ApiClientOptions = {}): ApiClient {
  const network = options.fetch ?? ((request: Request) => globalThis.fetch(request));
  let stepUpHandler: StepUpHandler | undefined;
  let pending: PendingStepUp | undefined;
  /**
   * The `Request` objects of the calls in flight. In Node a request follows the
   * abort of the one it was built from only while both objects are reachable.
   */
  const inFlight = new Set<Request[]>();
  /** The same objects, kept for as long as the body of the answer may be read. */
  const answered = new WeakMap<Response, Request[]>();

  function startStepUp(handler: StepUpHandler): PendingStepUp {
    const controller = new AbortController();
    const step: PendingStepUp = { handler, controller, waiters: 0, sending: false, done: run() };
    return step;

    async function run(): Promise<boolean> {
      try {
        // Deferred, so that even a handler that throws at once finds `step` set.
        const password = await Promise.resolve().then(handler);
        // Nobody left to retry: the password is not sent.
        if (password === null || step.waiters === 0) return false;
        step.sending = true;
        await api.POST(stepUpPath, { body: { password }, signal: controller.signal });
        return true;
      } finally {
        if (pending === step) pending = undefined;
      }
    }
  }

  /**
   * Joins the pending step-up, or starts one. Resolves `false` when the user
   * cancels. An aborted call stops waiting at once; the shared `stepUp` is
   * aborted only when its last waiter has left.
   */
  function steppedUp(handler: StepUpHandler, signal: AbortSignal): Promise<boolean> {
    if (signal.aborted) return Promise.reject(signal.reason);
    if (pending?.handler !== handler) pending = startStepUp(handler);
    const step = pending;
    step.waiters += 1;
    return new Promise((resolve, reject) => {
      const leave = () => {
        step.waiters -= 1;
        if (step.waiters === 0 && step.sending) {
          step.controller.abort(signal.reason);
          if (pending === step) pending = undefined;
        }
        reject(signal.reason);
      };
      signal.addEventListener('abort', leave, { once: true });
      void step.done.then(resolve, reject).finally(() => {
        signal.removeEventListener('abort', leave);
      });
    });
  }

  async function send(input: Request): Promise<Response> {
    const request = withClientRules(input);
    const chain = [input, request];
    inFlight.add(chain);
    try {
      const response = await exchange(request, chain);
      answered.set(response, chain);
      return response;
    } finally {
      inFlight.delete(chain);
    }
  }

  async function exchange(request: Request, chain: Request[]): Promise<Response> {
    // Cloned before sending: a body can be read only once. The clone is used for
    // its body, never for its signal: Node drops the link between the signals
    // of a request and its clone at the next garbage collection.
    const spare = request.clone();

    const response = await network(request);
    if (response.ok) return response;
    const error = await ApiError.fromResponse(response);

    // Rule 6: prompt, step up, retry once.
    const handler = stepUpHandler;
    if (
      handler === undefined ||
      error.status !== 403 ||
      error.code !== 'step-up-required' ||
      new URL(request.url).pathname.endsWith(stepUpPath)
    ) {
      throw error;
    }
    if (!(await steppedUp(handler, request.signal))) throw error;

    // Same Idempotency-Key: the server rejects for step-up before it looks the
    // key up (SPEC-005 §3.2), so no stored 403 can be replayed.
    const retry = new Request(spare, { signal: request.signal });
    chain.push(retry);
    const second = await network(retry);
    if (second.ok) return second;
    throw await ApiError.fromResponse(second);
  }

  const api = createClient<paths>({ baseUrl: options.baseUrl ?? '', fetch: send });
  api.use({
    onRequest({ options: call }) {
      if (call.fetch !== send) {
        throw new Error('a per-call fetch option bypasses the API client rules');
      }
    },
  });

  return {
    api,
    setStepUpHandler(handler) {
      stepUpHandler = handler;
      return () => {
        if (stepUpHandler === handler) stepUpHandler = undefined;
      };
    },
  };
}

function withClientRules(input: Request): Request {
  // `follow` covers the `307` of a merged device (rule 5); the caller sees
  // `response.redirected` and the survivor's id in the body.
  const request = new Request(input, { credentials: 'same-origin', redirect: 'follow' });
  if (request.method !== 'GET') {
    request.headers.set('X-ONM-Request', '1'); // rule 2 (D17)
  }
  // Every `PATCH` of the contract takes only JSON Merge Patch (D8);
  // `openapi-fetch` labels any body `application/json`. `Content-Type` is set
  // exactly when there is a body (`Request.body` is missing in some browsers).
  if (request.method === 'PATCH' && request.headers.has('Content-Type')) {
    request.headers.set('Content-Type', mergePatchType);
  }
  // Rule 3 (D13). A key chosen by the caller is kept, so that a user-level retry
  // of the same action can reuse it.
  if (request.method === 'POST' && !request.headers.has('Idempotency-Key')) {
    request.headers.set('Idempotency-Key', newIdempotencyKey());
  }
  return request;
}

// `crypto.randomUUID` exists only in secure contexts. The UI is served over
// HTTPS (the `__Host-` session cookie requires it) or from localhost.
function newIdempotencyKey(): string {
  return crypto.randomUUID();
}
