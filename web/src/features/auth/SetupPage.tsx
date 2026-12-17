import { useState, type FormEvent } from 'react';
import { useServices } from '../../app/services';
import { useTranslation } from '../../i18n';
import { completeSetup } from './actions';
import { readText, takeSecret, type FieldSource } from './form';
import { focusField } from './LoginPage';
import type { Message } from './messages';
import { ErrorText, PasswordHints } from './parts';
import { allMet, passwordHints, type Hint } from './passwordPolicy';

const emptyHints = (username: string) => passwordHints({ password: '', repeat: '', username });

/** Hints for the values typed so far; the password itself is not kept. */
function hintsOf(form: FieldSource): Hint[] {
  return passwordHints({
    password: readText(form, 'password'),
    repeat: readText(form, 'repeat'),
    username: readText(form, 'username'),
  });
}

/** First-run setup: the token from the server console and the first admin (SEC-007). */
export function SetupPage() {
  const services = useServices();
  const { locale } = useTranslation();
  const [hints, setHints] = useState<Hint[]>(() => emptyHints(''));
  const [message, setMessage] = useState<Message>();
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const ready = allMet(hintsOf(form));
    // The token and both passwords leave the inputs at every submit.
    const setupToken = takeSecret(form, 'setup_token').trim();
    const password = takeSecret(form, 'password');
    takeSecret(form, 'repeat');
    const username = readText(form, 'username');
    const displayName = readText(form, 'display_name').trim();
    setHints(emptyHints(username));
    if (busy) return;
    if (!ready || setupToken === '' || displayName === '') {
      setMessage({ key: 'errors.incomplete' });
      focusField(form, setupToken === '' ? 'setup_token' : 'password');
      return;
    }
    setBusy(true);
    setMessage(undefined);
    const failed = await completeSetup(services, {
      setupToken,
      username,
      displayName,
      password,
      locale,
    });
    setBusy(false);
    setMessage(failed);
    if (failed !== undefined) {
      focusField(form, failed.key === 'errors.setupToken' ? 'setup_token' : 'password');
    }
  }

  return (
    <SetupForm
      hints={hints}
      message={message}
      busy={busy}
      onChange={(event) => setHints(hintsOf(event.currentTarget))}
      onSubmit={(event) => void submit(event)}
    />
  );
}

export function SetupForm({
  hints,
  message,
  busy,
  onChange,
  onSubmit,
}: {
  hints: readonly Hint[];
  message: Message | undefined;
  busy: boolean;
  onChange: (event: FormEvent<HTMLFormElement>) => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
}) {
  const { t } = useTranslation();
  return (
    <section className="auth-page">
      <h1>{t('auth:setup.title')}</h1>
      <p>{t('auth:setup.intro')}</p>
      <form className="auth-form" onChange={onChange} onSubmit={onSubmit} noValidate>
        <label htmlFor="setup-token">{t('auth:fields.setupToken')}</label>
        <input
          id="setup-token"
          name="setup_token"
          type="text"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby="setup-token-help"
          required
          autoFocus
        />
        <p className="auth-help" id="setup-token-help">
          {t('auth:setup.tokenHelp')}
        </p>
        <label htmlFor="setup-username">{t('auth:fields.username')}</label>
        <input
          id="setup-username"
          name="username"
          type="text"
          autoComplete="username"
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby="setup-username-help"
          required
        />
        <p className="auth-help" id="setup-username-help">
          {t('auth:setup.usernameHelp')}
        </p>
        <label htmlFor="setup-display-name">{t('auth:fields.displayName')}</label>
        <input id="setup-display-name" name="display_name" type="text" autoComplete="name" required />
        <label htmlFor="setup-password">{t('auth:fields.newPassword')}</label>
        <input
          id="setup-password"
          name="password"
          type="password"
          autoComplete="new-password"
          aria-describedby="setup-hints"
          required
        />
        <label htmlFor="setup-repeat">{t('auth:fields.repeatPassword')}</label>
        <input
          id="setup-repeat"
          name="repeat"
          type="password"
          autoComplete="new-password"
          aria-describedby="setup-hints"
          required
        />
        <PasswordHints hints={hints} id="setup-hints" />
        <ErrorText message={message} />
        <button type="submit" disabled={busy}>
          {t(busy ? 'auth:setup.busy' : 'auth:setup.submit')}
        </button>
      </form>
    </section>
  );
}
