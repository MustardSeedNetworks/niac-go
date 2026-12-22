import {
  PasskeyRecovery,
  type PasskeyRecoveryAdapter,
} from '@mustardseednetworks/auth-ui/recovery';
import { type ReactElement, useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import {
  beginPasskeyRecovery,
  completePasskeyRecovery,
  finishPasskeyRecovery,
} from '../../api/auth';

const TEST_IDS: PasskeyRecoveryAdapter['testIds'] = {
  page: 'passkey-recovery',
  heading: 'passkey-recovery-title',
  start: 'passkey-recovery-start',
  cancel: 'passkey-recovery-cancel',
  passwordInput: 'passkey-recovery-password',
  submit: 'passkey-recovery-submit',
  error: 'passkey-recovery-error',
  done: 'passkey-recovery-done',
  signIn: 'passkey-recovery-sign-in',
};

/**
 * "Forgot password" with a passkey: the shared page over NIAC's three recovery
 * routes. An operator with no passkey goes back to sign-in, which says how to
 * ask for a recovery token on the host.
 */
export function PasskeyRecoveryPage({ onSignIn }: { onSignIn: () => void }): ReactElement {
  const { t } = useTranslation('common');
  const adapter = useMemo<PasskeyRecoveryAdapter>(
    () => ({
      begin: beginPasskeyRecovery,
      finish: finishPasskeyRecovery,
      complete: completePasskeyRecovery,
      onSignIn,
      copy: {
        title: t('auth.recovery.title'),
        intro: t('auth.recovery.passkey.intro'),
        start: t('auth.recovery.passkey.start'),
        cancel: t('auth.recovery.back'),
        password: t('auth.recovery.passkey.password'),
        passwordHint: t('auth.passwordHint'),
        submit: t('auth.recovery.submit'),
        required: t('auth.recovery.passkey.required'),
        done: t('auth.recovery.done'),
        signIn: t('auth.login.submit'),
        noPasskey: t('auth.recovery.passkey.noPasskey'),
        cancelled: t('auth.recovery.passkey.cancelled'),
        needsHostName: t('auth.recovery.passkey.needsHostName'),
        unsupported: t('auth.recovery.passkey.unsupported'),
        grantExpired: t('auth.recovery.passkey.grantExpired'),
        rateLimited: (seconds) =>
          seconds === undefined ? t('auth.busy') : t('auth.setup.rateLimited', { seconds }),
      },
      testIds: TEST_IDS,
    }),
    [t, onSignIn],
  );
  return (
    <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
      <div className="w-full max-w-md">
        <PasskeyRecovery adapter={adapter} />
      </div>
    </main>
  );
}
