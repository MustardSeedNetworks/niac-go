import {
  type AccountAdapter,
  AccountSecurity,
  type AccountTestIds,
} from '@mustardseednetworks/auth-ui/account';
import type { TFunction } from 'i18next';
import type { ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import {
  beginPasskey,
  beginTotp,
  changePassword,
  confirmTotp,
  disableTotp,
  finishPasskey,
  listPasskeys,
  removePasskey,
  renamePasskey,
  totpEnabled,
} from '../api/account';
import { signOut } from '../api/session';
import { usePasskeyOrigin } from '../hooks/usePasskeyOrigin';
import { formatDay } from '../utils/format';

const ACCOUNT_TEST_IDS: AccountTestIds = {
  page: 'account-security',
  heading: 'account-heading',
  error: 'account-error',
  success: 'account-success',
  currentPasswordInput: 'account-current-password',
  confirm: 'account-confirm',
  cancel: 'account-cancel',
  passwordChange: 'account-password-change',
  newPasswordInput: 'account-new-password',
  passkeysList: 'account-passkeys',
  passkeyRow: 'account-passkey',
  passkeyNameInput: 'account-passkey-name',
  passkeyAdd: 'account-passkey-add',
  totpStatus: 'account-totp-status',
  totpSetUp: 'account-totp-set-up',
  totpRemove: 'account-totp-remove',
  totpSecret: 'account-totp-secret',
  totpCodeInput: 'account-totp-code',
  signOut: 'account-sign-out',
};

function accountAdapter(t: TFunction<'settings'>, passkeys: boolean): AccountAdapter {
  return {
    passkeys: passkeys
      ? {
          list: (signal) => listPasskeys(signal),
          begin: (password, signal) => beginPasskey(password, signal),
          finish: (credential, name, signal) => finishPasskey(credential, name, signal),
          rename: (id, name, signal) => renamePasskey(id, name, signal),
          remove: (id, password, signal) => removePasskey(id, password, signal),
        }
      : undefined,
    changePassword: ({ currentPassword, newPassword }, signal) =>
      changePassword(currentPassword, newPassword, signal),
    signOut: async () => {
      await signOut();
    },
    totp: {
      enabled: (signal) => totpEnabled(signal),
      begin: (password, signal) => beginTotp(password, signal),
      confirm: (code, signal) => confirmTotp(code, signal),
      remove: ({ password, code }, signal) => disableTotp(password, code, signal),
    },
    copy: {
      title: t('account.title'),
      currentPassword: t('account.currentPassword'),
      required: t('account.required'),
      cancel: t('account.cancel'),
      rateLimited: (seconds) =>
        seconds === undefined ? t('account.rateLimited') : t('account.rateLimitedFor', { seconds }),
      passwordWrong: t('account.passwordWrong'),
      password: {
        heading: t('account.password.heading'),
        newPassword: t('account.password.newPassword'),
        hint: t('account.password.hint'),
        change: t('account.password.change'),
        save: t('account.password.save'),
        saved: t('account.password.saved'),
      },
      // The section shows only with the passkeys capability, which is set on
      // the origin passkeys are bound to.
      passkeys: {
        heading: t('account.passkeys.heading'),
        intro: t('account.passkeys.intro'),
        none: t('account.passkeys.none'),
        add: t('account.passkeys.add'),
        name: t('account.passkeys.name'),
        defaultName: t('account.passkeys.defaultName'),
        save: t('account.passkeys.save'),
        created: (at) => t('account.passkeys.created', { date: formatDay(at) }),
        lastUsed: (at) => t('account.passkeys.lastUsed', { date: formatDay(at) }),
        rename: t('account.passkeys.rename'),
        remove: t('account.passkeys.remove'),
        removeConfirm: (name) => t('account.passkeys.removeConfirm', { name }),
        added: t('account.passkeys.added'),
        renamed: t('account.passkeys.renamed'),
        removed: t('account.passkeys.removed'),
        cancelled: t('account.passkeys.cancelled'),
        needsHostName: t('account.passkeys.needsHostName'),
        unsupported: t('account.passkeys.unsupported'),
      },
      totp: {
        heading: t('account.totp.heading'),
        on: t('account.totp.on'),
        off: t('account.totp.off'),
        setUp: t('account.totp.setUp'),
        secret: t('account.totp.secret'),
        code: t('account.totp.code'),
        verify: t('account.totp.verify'),
        remove: t('account.totp.remove'),
        enabled: t('account.totp.enabled'),
        removed: t('account.totp.removed'),
        codeWrong: t('account.totp.codeWrong'),
      },
      signOut: {
        heading: t('account.signOut.heading'),
        button: t('account.signOut.button'),
      },
    },
    testIds: ACCOUNT_TEST_IDS,
  };
}

/**
 * The administrator's own security: the password, passkeys, the authenticator
 * app and sign-out. Passkeys are offered only on the origin they are bound
 * to; elsewhere the section says where they work. Signing out raises the
 * disconnect event, which the auth gate answers by showing sign-in.
 */
export function AccountSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const passkeys = usePasskeyOrigin();
  return (
    <>
      {passkeys.status === 'wrong-origin' ? (
        <p data-testid="account-passkey-wrong-origin" className="text-sm text-text-muted">
          {t('account.passkeys.wrongOrigin', { origin: passkeys.origin })}
        </p>
      ) : null}
      <AccountSecurity
        adapter={accountAdapter(t, passkeys.status === 'available')}
        onSignedOut={() => undefined}
      />
    </>
  );
}
