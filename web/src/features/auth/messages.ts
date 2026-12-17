// Turns a failed call into a translated message. The text comes from the
// problem `code` only (SPEC-005 §3.8); server titles and details are not shown.
import { ApiError } from '../../api/client';

/** Where the call was made: decides what `login-failed` means. */
export type Context = 'login' | 'setup' | 'password' | 'stepUp' | 'logout';

export interface Message {
  /** Key in the `auth` namespace. */
  key: string;
  values?: Record<string, string | number>;
  /** Shown beside the message, so that an operator can find the server log entry. */
  correlationId?: string;
}

export function problemMessage(error: unknown, context: Context): Message {
  if (!(error instanceof ApiError)) return { key: 'errors.network' };
  const withId = (message: Message): Message =>
    error.correlationId === undefined ? message : { ...message, correlationId: error.correlationId };
  switch (error.code) {
    case 'login-failed':
      // Generic on purpose: never says whether the user exists (SEC-003).
      return { key: context === 'login' ? 'errors.loginFailed' : 'errors.wrongPassword' };
    case 'rate-limited': {
      const seconds = retryAfter(error);
      return seconds === undefined
        ? { key: 'errors.throttled' }
        : { key: 'errors.throttledFor', values: { seconds } };
    }
    case 'password-policy':
      return { key: 'errors.passwordPolicy' };
    case 'setup-token-invalid':
      return { key: 'errors.setupToken' };
    case 'setup-completed':
      return { key: 'errors.setupCompleted' };
    case 'validation-failed':
    case 'invalid-request':
      return withId({ key: 'errors.invalid' });
    case 'step-up-not-available':
      return { key: 'errors.stepUpNotAvailable' };
    case 'unauthenticated':
      return { key: 'errors.expired' };
    default:
      return withId({ key: 'errors.unexpected' });
  }
}

/**
 * Seconds from `retry_after_seconds` of the problem (ProblemRateLimited). The
 * client does not expose response headers on errors, so `Retry-After` itself
 * is not read; the two carry the same value.
 */
function retryAfter(error: ApiError): number | undefined {
  const value = error.problem.retry_after_seconds;
  return typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : undefined;
}
