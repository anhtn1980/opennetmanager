import { useState, type FormEvent } from 'react';
import { useServices, useSessionState } from '../../app/services';
import { useTranslation } from '../../i18n';
import { changePassword } from './actions';
import { readText, takeSecret, type FieldSource } from './form';
import { focusField } from './LoginPage';
import type { Message } from './messages';
import { ErrorText, PasswordHints } from './parts';
import { allMet, passwordHints, type Hint } from './passwordPolicy';

export function ChangePasswordPage() {
  const services = useServices();
  const state = useSessionState();
  const username = state.status === 'authenticated' ? state.me.user.username : '';
  const hintsOf = (form: FieldSource) =>
    passwordHints({
      password: readText(form, 'new_password'),
      repeat: readText(form, 'repeat'),
      username,
    });
  const empty = () => passwordHints({ password: '', repeat: '', username });
  const [hints, setHints] = useState<Hint[]>(empty);
  const [message, setMessage] = useState<Message>();
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const ready = allMet(hintsOf(form));
    const currentPassword = takeSecret(form, 'current_password');
    const newPassword = takeSecret(form, 'new_password');
    takeSecret(form, 'repeat');
    setHints(empty());
    if (busy) return;
    setChanged(false);
    if (!ready || currentPassword === '') {
      setMessage({ key: 'errors.incomplete' });
      focusField(form, currentPassword === '' ? 'current_password' : 'new_password');
      return;
    }
    setBusy(true);
    setMessage(undefined);
    const failed = await changePassword(services, { currentPassword, newPassword });
    setBusy(false);
    setMessage(failed);
    setChanged(failed === undefined);
    if (failed !== undefined) {
      focusField(form, failed.key === 'errors.wrongPassword' ? 'current_password' : 'new_password');
    }
  }

  return (
    <ChangePasswordForm
      hints={hints}
      message={message}
      changed={changed}
      busy={busy}
      onChange={(event) => setHints(hintsOf(event.currentTarget))}
      onSubmit={(event) => void submit(event)}
    />
  );
}

export function ChangePasswordForm({
  hints,
  message,
  changed,
  busy,
  onChange,
  onSubmit,
}: {
  hints: readonly Hint[];
  message: Message | undefined;
  changed: boolean;
  busy: boolean;
  onChange: (event: FormEvent<HTMLFormElement>) => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
}) {
  const { t } = useTranslation();
  return (
    <section className="auth-page">
      <h1>{t('auth:password.title')}</h1>
      {changed && (
        <p className="auth-info" role="status">
          {t('auth:password.changed')}
        </p>
      )}
      <form className="auth-form" onChange={onChange} onSubmit={onSubmit} noValidate>
        <label htmlFor="password-current">{t('auth:fields.currentPassword')}</label>
        <input
          id="password-current"
          name="current_password"
          type="password"
          autoComplete="current-password"
          required
          autoFocus
        />
        <label htmlFor="password-new">{t('auth:fields.newPassword')}</label>
        <input
          id="password-new"
          name="new_password"
          type="password"
          autoComplete="new-password"
          aria-describedby="password-hints"
          required
        />
        <label htmlFor="password-repeat">{t('auth:fields.repeatPassword')}</label>
        <input
          id="password-repeat"
          name="repeat"
          type="password"
          autoComplete="new-password"
          aria-describedby="password-hints"
          required
        />
        <PasswordHints hints={hints} id="password-hints" />
        <ErrorText message={message} />
        <button type="submit" disabled={busy}>
          {t(busy ? 'auth:password.busy' : 'auth:password.submit')}
        </button>
      </form>
    </section>
  );
}
