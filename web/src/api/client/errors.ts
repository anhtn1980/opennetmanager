import type { components } from '../gen/schema';

export type ProblemCode = components['schemas']['Problem']['code'];
export type FieldError = components['schemas']['FieldError'];

/**
 * A non-2xx answer of the API, parsed from `application/problem+json`
 * (SPEC-005 D14). `title`, `detail` and field messages are server text: render
 * them as text only.
 */
export class ApiError extends Error {
  override readonly name = 'ApiError';

  /**
   * Stable problem code. Codes added by a newer server are passed through
   * unchanged (SPEC-005 §3.8 rule 1); `unknown` means the body carried none.
   */
  readonly code: ProblemCode | 'unknown' | (string & {});
  readonly status: number;
  readonly title: string | undefined;
  readonly detail: string | undefined;
  readonly fieldErrors: readonly FieldError[];
  readonly correlationId: string | undefined;
  /** The whole problem body, including extension members such as `merged_into_id`. */
  readonly problem: Readonly<Record<string, unknown>>;

  constructor(status: number, problem: Record<string, unknown>, correlationHeader?: string) {
    const code = text(problem.code) ?? 'unknown';
    super(`API error ${status} (${code})`);
    this.code = code;
    this.status = status;
    this.title = text(problem.title);
    this.detail = text(problem.detail);
    this.fieldErrors = Array.isArray(problem.errors) ? problem.errors.filter(isFieldError) : [];
    this.correlationId = text(problem.correlation_id) ?? correlationHeader;
    this.problem = problem;
  }

  /** Consumes the response body. A body that is not a JSON object is dropped. */
  static async fromResponse(response: Response): Promise<ApiError> {
    let body: unknown;
    try {
      body = await response.json();
    } catch {
      body = undefined;
    }
    return new ApiError(
      response.status,
      isObject(body) ? body : {},
      response.headers.get('X-Correlation-ID') ?? undefined,
    );
  }
}

function text(value: unknown): string | undefined {
  return typeof value === 'string' ? value : undefined;
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isFieldError(value: unknown): value is FieldError {
  return isObject(value) && typeof value.pointer === 'string' && typeof value.code === 'string';
}
