import { useState } from 'react';
import { Link } from 'react-router';
import { useServices } from '../../app/services';
import { useTranslation } from '../../i18n';
import { signOut } from './actions';
import type { Message } from './messages';
import { ErrorText } from './parts';

/** Top bar of the signed-in layout: change password and sign out. */
export function AccountMenu() {
  const services = useServices();
  const { t } = useTranslation();
  const [message, setMessage] = useState<Message>();
  const [busy, setBusy] = useState(false);

  async function leave() {
    setBusy(true);
    setMessage(undefined);
    const failed = await signOut(services);
    setBusy(false);
    setMessage(failed);
  }

  return (
    <div className="account-menu">
      <Link to="/account/password">{t('auth:menu.changePassword')}</Link>
      <button type="button" onClick={() => void leave()} disabled={busy}>
        {t('auth:menu.signOut')}
      </button>
      <ErrorText message={message} />
    </div>
  );
}
