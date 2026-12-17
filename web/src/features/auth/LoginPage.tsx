import { useState, type FormEvent } from 'react';
import { useServices, useSessionState } from '../../app/services';
import { useTranslation } from '../../i18n';
import { signIn } from './actions';
import { readText, takeSecret } from './form';
import type { Message } from './messages';
import { ErrorText } from './parts';

export function LoginPage() {
  const services = useServices();
  const state = useSessionState();
  const [message, setMessage] = useState<Message>();
  const [busy, setBusy] = useState(false);
  const expired = state.status === 'anonymous' && state.reason === 'expired';

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const username = readText(form, 'username');
    const password = takeSecret(form, 'password');
    if (busy) return;
    setBusy(true);
    setMessage(undefined);
    const failed = await signIn(services, { username, password });
    setBusy(false);
    setMessage(failed);
    if (failed !== undefined) focusField(form, 'password');
  }

  return (
    <LoginForm expired={expired} message={message} busy={busy} onSubmit={(e) => void submit(e)} />
  );
}

export function LoginForm({
  expired,
  message,
  busy,
  onSubmit,
}: {
  expired: boolean;
  message: Message | undefined;
  busy: boolean;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
}) {
  const { t } = useTranslation();
  return (
    <section className="auth-page">
      <h1>{t('auth:login.title')}</h1>
      {expired && (
        <p className="auth-info" role="status">
          {t('auth:login.expired')}
        </p>
      )}
      <form className="auth-form" onSubmit={onSubmit} noValidate>
        <label htmlFor="login-username">{t('auth:fields.username')}</label>
        <input
          id="login-username"
          name="username"
          type="text"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          required
          autoFocus
        />
        <label htmlFor="login-password">{t('auth:fields.password')}</label>
        <input
          id="login-password"
          name="password"
          type="password"
          autoComplete="current-password"
          required
        />
        <ErrorText message={message} />
        <button type="submit" disabled={busy}>
          {t(busy ? 'auth:login.busy' : 'auth:login.submit')}
        </button>
      </form>
    </section>
  );
}

/** Moves the focus back to a field after a refused submit. */
export function focusField(form: HTMLFormElement, name: string) {
  const item = form.elements.namedItem(name);
  if (item instanceof HTMLElement) item.focus();
}
