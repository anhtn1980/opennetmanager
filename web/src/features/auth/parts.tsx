import { UntrustedText } from '../../components/UntrustedText';
import { useTranslation } from '../../i18n';
import type { Message } from './messages';
import type { Hint } from './passwordPolicy';

/** The message of a failed call, announced at once. */
export function ErrorText({ message, id }: { message: Message | undefined; id?: string }) {
  const { t } = useTranslation();
  if (message === undefined) return null;
  return (
    <p className="auth-error" role="alert" id={id}>
      {t(`auth:${message.key}`, message.values)}
      {message.correlationId !== undefined && (
        <>
          {' '}
          <span className="auth-reference">
            {t('auth:errors.reference')} <UntrustedText value={message.correlationId} />
          </span>
        </>
      )}
    </p>
  );
}

/** The live password hints. Only whether each is met is known here. */
export function PasswordHints({ hints, id }: { hints: readonly Hint[]; id: string }) {
  const { t } = useTranslation();
  return (
    <ul className="password-hints" id={id} aria-live="polite">
      {hints.map(({ name, met }) => (
        <li key={name} className={met ? 'met' : 'unmet'}>
          <span className="visually-hidden">{t(met ? 'auth:hints.met' : 'auth:hints.notMet')}</span>
          {t(`auth:hints.${name}`)}
        </li>
      ))}
    </ul>
  );
}
