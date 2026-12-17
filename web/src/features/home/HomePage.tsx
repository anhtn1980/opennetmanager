import { Suspense, use, useState } from 'react';
import { useServices, useSessionState } from '../../app/services';
import { Loading } from '../../components/Loading';
import { Notice } from '../../components/Notice';
import { UntrustedText } from '../../components/UntrustedText';
import { useTranslation } from '../../i18n';
import { forgetSystemInfo, systemInfo } from './systemInfo';

/** The default page after sign-in: who is signed in and which server this is. */
export function HomePage() {
  const { t } = useTranslation();
  const state = useSessionState();
  return (
    <section className="home">
      <h1>{t('home:title')}</h1>
      {state.status === 'authenticated' && (
        <dl>
          <dt>{t('home:signedInAs')}</dt>
          <dd>
            <UntrustedText value={state.me.user.display_name} />
          </dd>
          <dt>{t('home:username')}</dt>
          <dd>
            <UntrustedText value={state.me.user.username} />
          </dd>
        </dl>
      )}
      <Suspense fallback={<Loading />}>
        <ServerFacts />
      </Suspense>
    </section>
  );
}

function ServerFacts() {
  const { client } = useServices();
  const { t } = useTranslation();
  // Bumped by the retry button, so that React renders again once the answer is forgotten.
  const [, setAttempt] = useState(0);
  const result = use(systemInfo(client));
  if (!result.ok) {
    return (
      <Notice alert title={t('home:infoFailedTitle')} body={t('home:infoFailedBody')}>
        <button
          type="button"
          onClick={() => {
            forgetSystemInfo(client);
            setAttempt((n) => n + 1);
          }}
        >
          {t('common.retry')}
        </button>
      </Notice>
    );
  }
  const { version, tls_certificate_sha256: fingerprint } = result.info;
  return (
    <dl>
      <dt>{t('home:version')}</dt>
      <dd>
        <UntrustedText value={version} />
      </dd>
      <dt>{t('home:fingerprint')}</dt>
      <dd>
        {fingerprint === null || fingerprint === undefined ? (
          t('home:noFingerprint')
        ) : (
          <code>
            <UntrustedText value={fingerprint} />
          </code>
        )}
      </dd>
    </dl>
  );
}
