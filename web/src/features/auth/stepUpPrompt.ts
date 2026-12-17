// The step-up prompt behind the dialog (SPEC-005 §3.8 rule 6, SEC-011). The
// API client calls `ask` when a call is refused with `step-up-required`, sends
// the password to `stepUp` and retries the call once.
import type { ApiClient } from '../../api/client';

export interface StepUpPrompt {
  /** True while the dialog should be shown. */
  isOpen: () => boolean;
  subscribe: (listener: () => void) => () => void;
  /** The StepUpHandler: resolves with the password, or `null` when cancelled. */
  ask: () => Promise<string | null>;
  submit: (password: string) => void;
  cancel: () => void;
}

export function createStepUpPrompt(): StepUpPrompt {
  let answer: ((password: string | null) => void) | undefined;
  let waiting: Promise<string | null> | undefined;
  const listeners = new Set<() => void>();
  const changed = () => {
    for (const listener of [...listeners]) listener();
  };
  const settle = (password: string | null) => {
    const resolve = answer;
    answer = undefined;
    waiting = undefined;
    changed();
    resolve?.(password);
  };
  return {
    isOpen: () => answer !== undefined,
    subscribe(listener) {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    ask() {
      // The client already shares one prompt among the calls refused together;
      // this guards against a second client asking while the dialog is open.
      if (waiting !== undefined) return waiting;
      waiting = new Promise((resolve) => {
        answer = resolve;
      });
      changed();
      return waiting;
    },
    submit(password) {
      if (answer !== undefined) settle(password);
    },
    cancel() {
      if (answer !== undefined) settle(null);
    },
  };
}

/** Registers the prompt with the client. Returns the function that removes it. */
export function registerStepUp(client: ApiClient, prompt: StepUpPrompt): () => void {
  const remove = client.setStepUpHandler(prompt.ask);
  return () => {
    remove();
    prompt.cancel();
  };
}
