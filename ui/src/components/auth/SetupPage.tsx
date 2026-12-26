import {
  type SetupAdapter,
  type SetupCopy,
  type SetupTestIds,
  SetupWizard,
} from '@mustardseednetworks/auth-ui/setup';
import type { TFunction } from 'i18next';
import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { beginPasskey, beginTotp, confirmTotp, finishPasskey } from '../../api/account';
import { completeSetup, getSetupStatus } from '../../api/auth';
import { usePasskeyOrigin } from '../../hooks/usePasskeyOrigin';
import { ProductMark } from '../../ui/ProductMark';
import { formatClock } from '../../utils/format';
import { interfaceReadiness } from './interfaceReadiness';
import { keptTokensText } from './recoveredText';

/**
 * Every test ID the shared wizard renders.
 */
const SETUP_TEST_IDS: SetupTestIds = {
  wizard: 'setup-wizard',
  progress: 'setup-progress',
  loading: 'setup-loading',
  statusError: 'setup-status-error',
  retry: 'setup-retry',
  stepHeading: 'setup-step-heading',
  codeInput: 'setup-code',
  codeStep: 'setup-code-command',
  codeStepCopy: 'setup-code-command-copy',
  usernameInput: 'setup-username',
  passwordInput: 'setup-password',
  accountContinue: 'setup-continue',
  updatesOn: 'setup-updates-on',
  updatesOff: 'setup-updates-off',
  updatesBack: 'setup-back',
  updatesSubmit: 'setup-submit',
  stepError: 'setup-error',
  totpStart: 'setup-totp-start',
  passkeyStart: 'setup-passkey-start',
  secureSkip: 'setup-secure-skip',
  totpSecret: 'setup-totp-secret',
  totpCodeInput: 'setup-totp-code',
  totpConfirm: 'setup-totp-confirm',
  secureContinue: 'setup-secure-continue',
  readinessItem: 'setup-readiness-item',
  readinessApprove: 'setup-readiness-approve',
  readinessPassword: 'setup-readiness-password',
  readinessApproveSubmit: 'setup-readiness-approve-submit',
  readinessRecheck: 'setup-readiness-recheck',
  readinessContinue: 'setup-readiness-continue',
  productStep: 'setup-product-step',
};

function setupCopy(t: TFunction<'common'>): SetupCopy {
  return {
    progress: t('auth.setup.progress'),
    stepOf: (step, total) => t('auth.setup.stepOf', { step, total }),
    loading: t('auth.checking'),
    continue: t('auth.setup.continue'),
    back: t('auth.setup.back'),
    retry: t('auth.setup.retry'),
    statusErrorTitle: t('auth.setup.statusError'),
    rateLimited: (seconds) =>
      seconds === undefined ? t('auth.busy') : t('auth.setup.rateLimited', { seconds }),
    account: {
      title: t('auth.setup.account.title'),
      intro: t('auth.setup.account.intro'),
      code: t('auth.setup.account.code'),
      codeStep: {
        posix: t('auth.hostCommand.posix'),
        'powershell-admin': t('auth.hostCommand.powershellAdmin'),
      },
      copy: t('auth.hostCommand.copy'),
      copied: t('auth.hostCommand.copied'),
      codeFromLink: t('auth.setup.account.codeFromLink'),
      expires: (at) => t('auth.setup.account.expires', { time: formatClock(at) }),
      username: t('auth.username'),
      password: t('auth.password'),
      passwordHint: t('auth.passwordHint'),
      required: t('auth.setup.account.required'),
    },
    updates: {
      title: t('auth.setup.updates.title'),
      label: t('auth.setup.updates.label'),
      on: t('auth.setup.updates.on'),
      onDescription: t('auth.setup.updates.onDescription'),
      off: t('auth.setup.updates.off'),
      offDescription: t('auth.setup.updates.offDescription'),
      submit: t('auth.setup.submit'),
    },
    secure: {
      title: t('auth.setup.secure.title'),
      intro: t('auth.setup.secure.intro'),
      totp: t('auth.setup.secure.totp'),
      passkey: t('auth.setup.secure.passkey'),
      skip: t('auth.setup.secure.skip'),
      totpSecret: t('auth.setup.secure.totpSecret'),
      totpCode: t('auth.setup.secure.totpCode'),
      totpConfirm: t('auth.setup.secure.totpConfirm'),
      totpDone: t('auth.setup.secure.totpDone'),
      passkeyDone: t('auth.setup.secure.passkeyDone'),
      passkeyRecovers: t('auth.setup.secure.passkeyRecovers'),
      passkeyUnsupported: t('auth.setup.secure.passkeyUnsupported'),
      passkeyCancelled: t('auth.setup.secure.passkeyCancelled'),
      passkeyNeedsHostName: t('auth.setup.secure.passkeyNeedsHostName'),
    },
    readiness: {
      title: t('auth.setup.readiness.title'),
      intro: t('auth.setup.readiness.intro'),
      allReady: t('auth.setup.readiness.allReady'),
      pending: t('auth.setup.readiness.pending'),
      state: {
        ready: t('auth.setup.readiness.state.ready'),
        missing: t('auth.setup.readiness.state.missing'),
        approve: t('auth.setup.readiness.state.approve'),
        consent: t('auth.setup.readiness.state.consent'),
      },
      installer: t('auth.setup.readiness.installer'),
      approve: t('auth.setup.readiness.approve'),
      approvePassword: t('auth.password'),
      approveSubmit: t('auth.setup.readiness.approveSubmit'),
      consentOn: (os) => t('auth.setup.readiness.consentOn', { os }),
      openSettings: t('auth.setup.readiness.openSettings'),
      recheck: t('auth.setup.readiness.recheck'),
    },
  };
}

interface SetupPageProps {
  /** The code a first-run link carried, taken once before the app rendered. */
  code: string | undefined;
  /** setup/complete answered with the session cookies. */
  onSetUp: () => void;
  /** Another tab or `niac setup` finished setup first. */
  onAlreadySetUp: () => void;
}

/**
 * First-run setup: the shared wizard's Account, Updates, Secure and Host
 * readiness steps. The
 * Updates step's submit is the claim, so the update choice is saved before
 * NIAC can call out. setup/complete answers with the session cookies, so the
 * claim ends signed in, and the Secure step's authenticator and passkey
 * enrolments trade the claim password for a step-up as Settings does. A
 * passkey is offered only on the origin passkeys are bound to.
 */
export function SetupPage({ code, onSetUp, onAlreadySetUp }: SetupPageProps): ReactElement {
  const { t } = useTranslation('common');
  const passkeys = usePasskeyOrigin();
  const [keptTokens, setKeptTokens] = useState('');
  const adapter: SetupAdapter = {
    status: (signal) => getSetupStatus(signal),
    complete: async (request, signal) => {
      setKeptTokens(keptTokensText(t, await completeSetup(request, signal)));
      return 'signed-in';
    },
    totp: {
      begin: (password, signal) => beginTotp(password, signal),
      confirm: (code, signal) => confirmTotp(code, signal),
    },
    passkey:
      passkeys.status === 'available'
        ? {
            begin: (password, signal) => beginPasskey(password, signal),
            finish: (credential, signal) =>
              finishPasskey(credential, t('auth.passkeyDefaultName'), signal),
          }
        : undefined,
    readiness: interfaceReadiness({
      title: (name) => t('auth.setup.readiness.interface', { name }),
      detail: t('auth.setup.readiness.interfaceDetail'),
    }),
    onAlreadySetUp,
    onComplete: onSetUp,
    copy: setupCopy(t),
    testIds: SETUP_TEST_IDS,
  };
  return (
    <main className="min-h-screen bg-surface-base px-4 py-10 text-text-primary">
      <div className="mx-auto flex w-full max-w-xl flex-col gap-6">
        <div className="flex flex-col items-center text-center">
          <ProductMark size="lg" />
          <h1 data-testid="setup-title" className="heading-1 mt-3">
            {t('auth.setup.title')}
          </h1>
          <p className="text-sm text-text-muted">{t('auth.setup.subtitle')}</p>
        </div>
        <SetupWizard adapter={adapter} code={code} />
        <div className="space-y-3">
          <p role="status" data-testid="setup-tokens-kept" className="text-sm text-text-secondary">
            {keptTokens}
          </p>
          <p className="text-xs text-text-muted">{t('auth.setup.headlessHint')}</p>
        </div>
      </div>
    </main>
  );
}
