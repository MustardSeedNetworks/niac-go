import {
  SignIn,
  type SignInAdapter,
  type SignInTestIds,
} from '@mustardseednetworks/auth-ui/signin';
import type { TFunction } from 'i18next';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import {
  beginPasskeySignIn,
  finishPasskeySignIn,
  login,
  loginTotp,
  type RecoveryStatus,
} from '../../api/auth';
import { usePasskeyOrigin } from '../../hooks/usePasskeyOrigin';
import { ProductMark } from '../../ui/ProductMark';
import { TrustCertificate } from '../TrustCertificate';
import { HostCommand } from './HostCommand';

/** The shared sign-in's test IDs, kept to the names NIAC's tests already use. */
const SIGN_IN_TEST_IDS: SignInTestIds = {
  page: 'login-page',
  heading: 'login-title',
  notice: 'login-notice',
  usernameInput: 'login-username',
  passwordInput: 'login-password',
  submit: 'login-submit',
  forgotPassword: 'login-forgot',
  passkey: 'login-passkey',
  totpCodeInput: 'login-totp-code',
  totpSubmit: 'login-totp-submit',
  totpBack: 'login-totp-back',
  error: 'login-error',
};

function signInAdapter(t: TFunction<'common'>, passkeys: boolean): SignInAdapter {
  return {
    password: ({ username, password }, signal) => login(username, password, signal),
    totp: ({ challenge, code }, signal) => loginTotp(challenge, code, signal),
    passkey: passkeys ? { begin: beginPasskeySignIn, finish: finishPasskeySignIn } : undefined,
    copy: {
      title: t('auth.login.title'),
      username: t('auth.username'),
      password: t('auth.password'),
      submit: t('auth.login.submit'),
      required: t('auth.login.required'),
      invalid: t('auth.login.invalid'),
      forgotPassword: t('auth.login.forgotPassword'),
      passkey: t('auth.login.passkey'),
      passkeyUnknown: t('auth.login.passkeyUnknown'),
      passkeyCancelled: t('auth.login.passkeyCancelled'),
      passkeyNeedsHostName: t('auth.login.passkeyNeedsHostName'),
      totpTitle: t('auth.login.totpTitle'),
      totpIntro: t('auth.login.totpIntro'),
      totpCode: t('auth.login.totpCode'),
      totpSubmit: t('auth.login.totpSubmit'),
      totpBack: t('auth.login.totpBack'),
      totpInvalid: t('auth.login.totpInvalid'),
      totpExpired: t('auth.login.totpExpired'),
      rateLimited: (seconds) =>
        seconds === undefined ? t('auth.busy') : t('auth.setup.rateLimited', { seconds }),
    },
    testIds: SIGN_IN_TEST_IDS,
  };
}

interface SignInPageProps {
  /** Why the operator is here (an ended session, a reset password). */
  notice: string;
  recovery: RecoveryStatus | null;
  onSignedIn: () => void;
  onRecover: () => void;
  onPasskeyRecover: () => void;
}

/**
 * Sign-in: the shared form, with NIAC's recovery how-to and certificate trust
 * link under it. The passkey button shows only on the origin passkeys are
 * bound to; at any other address the page says where they work. "Forgot password" takes the
 * recovery token once the operator has asked for one on the host, and otherwise
 * a passkey where the page can use one. Until a token is asked for, the page
 * says how to.
 */
export function SignInPage({
  notice,
  recovery,
  onSignedIn,
  onRecover,
  onPasskeyRecover,
}: SignInPageProps): ReactElement {
  const { t } = useTranslation('common');
  const passkeys = usePasskeyOrigin();
  const passkeyRecover = passkeys.status === 'available' ? onPasskeyRecover : undefined;
  return (
    <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
      <div className="flex w-full max-w-md flex-col gap-6">
        <div className="flex flex-col items-center text-center">
          <ProductMark size="lg" />
          <h1 className="mt-3 font-display text-2xl font-bold tracking-tight">{t('app.title')}</h1>
          <p className="text-sm text-text-muted">{t('app.tagline')}</p>
        </div>
        <SignIn
          adapter={signInAdapter(t, passkeys.status === 'available')}
          onSignedIn={onSignedIn}
          onForgotPassword={recovery?.active ? onRecover : passkeyRecover}
          notice={notice || undefined}
          extras={
            <>
              {passkeys.status === 'wrong-origin' ? (
                <p data-testid="login-passkey-wrong-origin" className="text-xs text-text-muted">
                  {t('auth.passkeyWrongOrigin', { origin: passkeys.origin })}
                </p>
              ) : null}
              {!recovery?.active && recovery?.triggerStep ? (
                <div data-testid="recovery-how-to" className="flex flex-col gap-2">
                  <p className="text-xs text-text-muted">{t('auth.recovery.howTo')}</p>
                  <HostCommand step={recovery.triggerStep} testId="recovery-trigger-command" />
                </div>
              ) : null}
              <details
                className="mt-4 text-xs text-text-muted"
                data-testid="sign-in-trust-certificate"
              >
                <summary className="cursor-pointer hover:text-brand-primary">
                  {t('trustCertificate.signInLink')}
                </summary>
                <div className="mt-2">
                  <TrustCertificate />
                </div>
              </details>
            </>
          }
        />
      </div>
    </main>
  );
}
