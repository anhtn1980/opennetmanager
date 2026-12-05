// What the shell knows about the session. The server decides on every request;
// this state only chooses which screen to show.
import { ApiError, type ApiClient, type components } from '../api/client';
import type { Locale } from '../i18n';

export type Me = components['schemas']['Me'];

export type SessionState =
  | { status: 'loading' }
  | { status: 'setup' }
  | { status: 'anonymous'; reason: 'none' | 'expired' | 'signed-out' }
  | { status: 'authenticated'; me: Me }
  | { status: 'error' };

export interface SessionStore {
  getState: () => SessionState;
  /** Calls `listener` after every change. Returns a function that removes it. */
  subscribe: (listener: () => void) => () => void;
  /** Asks the server where we stand. Calls made while one is running share it. */
  load(): Promise<void>;
  /** For the answer of `login` or `completeSetup`. */
  signedIn(me: Me): void;
  /** After `logout`: forgets the principal. */
  signedOut(): void;
  /** Saves the language to the signed-in user (`updateMe.locale`). */
  setLocale(locale: Locale): Promise<void>;
}

/**
 * Also registers the session handling on the client: an answer with problem code
 * `unauthenticated`, to any call, ends the session. Other `401` codes, such as
 * `login-failed` from a mistyped step-up password, do not (ADR-021, #83 choice 8).
 */
export function createSessionStore({ api }: ApiClient): SessionStore {
  let state: SessionState = { status: 'loading' };
  // Counts sessions, so that a late answer cannot touch a newer one.
  let epoch = 0;
  let loading: Promise<void> | undefined;
  let saving: Promise<void> = Promise.resolve();
  const listeners = new Set<() => void>();
  const sentIn = new Map<string, number>();

  function set(next: SessionState) {
    state = next;
    for (const listener of [...listeners]) listener();
  }

  function replace(next: SessionState) {
    epoch += 1;
    loading = undefined;
    set(next);
  }

  api.use({
    onRequest({ id }) {
      sentIn.set(id, epoch);
    },
    onResponse({ id }) {
      sentIn.delete(id);
    },
    onError({ id, error }) {
      const sent = sentIn.get(id);
      sentIn.delete(id);
      if (isCode(error, 'unauthenticated') && sent === epoch && state.status === 'authenticated') {
        replace({ status: 'anonymous', reason: 'expired' });
      }
    },
  });

  async function ask(mine: number): Promise<void> {
    let next: SessionState;
    try {
      const setup = await api.GET('/api/v1/setup');
      if (setup.data?.setup_required === true) {
        next = { status: 'setup' };
      } else if (setup.data?.setup_required === false) {
        // Replaced meanwhile: do not ask on behalf of the newer session.
        if (mine !== epoch) return;
        const me = await api.GET('/api/v1/auth/me');
        next = { status: 'authenticated', me: requireUser(me.data) };
      } else {
        next = { status: 'error' };
      }
    } catch (error) {
      next = isCode(error, 'unauthenticated')
        ? { status: 'anonymous', reason: 'none' }
        : { status: 'error' };
    }
    if (mine !== epoch) return;
    loading = undefined;
    set(next);
  }

  function load(): Promise<void> {
    if (loading !== undefined) return loading;
    replace({ status: 'loading' });
    loading = ask(epoch);
    return loading;
  }

  async function save(locale: Locale, mine: number): Promise<void> {
    for (let attempt = 1; ; attempt += 1) {
      if (mine !== epoch || state.status !== 'authenticated') return;
      const userId = state.me.user.id;
      // `If-Match` needs the current entity tag (SPEC-005), so read it first.
      const read = await api.GET('/api/v1/auth/me');
      if (mine !== epoch) return;
      // The cookie is shared between tabs: someone else may have signed in since.
      // Their account is not ours to change; start over as them.
      if (requireUser(read.data).user.id !== userId) return load();
      const etag = read.response.headers.get('ETag');
      if (etag === null) throw new Error('getMe answered without an ETag');
      try {
        const saved = await api.PATCH('/api/v1/auth/me', {
          params: { header: { 'If-Match': etag } },
          body: { locale },
        });
        const me = requireUser(saved.data);
        if (mine !== epoch) return;
        if (me.user.id !== userId) return load();
        set({ status: 'authenticated', me });
        return;
      } catch (error) {
        // Someone else changed the user in between: read again, once.
        if (attempt > 1 || !isCode(error, 'precondition-failed')) throw error;
      }
    }
  }

  return {
    getState: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    load,
    signedIn: (me) => replace({ status: 'authenticated', me }),
    signedOut: () => replace({ status: 'anonymous', reason: 'signed-out' }),
    setLocale(locale) {
      const mine = epoch;
      // One at a time, so that the last choice is the one that stays.
      saving = saving.catch(() => undefined).then(() => save(locale, mine));
      return saving;
    },
  };
}

function isCode(error: unknown, code: string): boolean {
  return error instanceof ApiError && error.code === code;
}

// A `200` that is not a principal (say, a proxy's own page) must not sign in.
function requireUser(me: Me | undefined): Me {
  if (typeof me?.user?.id !== 'string') throw new Error('the server sent no user');
  return me;
}
