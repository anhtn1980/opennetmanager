import createClient, { type Client } from 'openapi-fetch';
import type { paths } from '../gen/schema';
import { ApiError } from './errors';

const stepUpPath = '/api/v1/auth/step-up';

/**
 * Asks the user for the current password (the UI supplies the prompt). Resolve
 * with `null` when the user cancels. The client passes the value to `stepUp`
 * and keeps no copy.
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
   * reject with the error of `fetch`.
   */
  api: Client<paths>;
  /** Registers the step-up prompt. Returns a function that removes it again. */
  setStepUpHandler(handler: StepUpHandler): () => void;
}

/** The client rules of SPEC-005 §3.8 for the cookie-authenticated UI. */
export function createApiClient(options: ApiClientOptions = {}): ApiClient {
  const network = options.fetch ?? ((request: Request) => globalThis.fetch(request));
  let stepUpHandler: StepUpHandler | undefined;

  async function send(input: Request): Promise<Response> {
    const request = withClientRules(input);
    // Cloned before sending: a body can be read only once.
    const retry = request.clone();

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
    const password = await handler();
    if (password === null) throw error;
    await api.POST(stepUpPath, { body: { password }, signal: retry.signal });

    // Same Idempotency-Key: the server rejects for step-up before it looks the
    // key up (SPEC-005 §3.2), so no stored 403 can be replayed.
    const second = await network(retry);
    if (second.ok) return second;
    throw await ApiError.fromResponse(second);
  }

  const api = createClient<paths>({ baseUrl: options.baseUrl ?? '', fetch: send });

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
