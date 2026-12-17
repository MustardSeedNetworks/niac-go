import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type { TFunction } from 'i18next';
import { type FormEvent, type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  completeRecovery,
  completeSetup,
  login,
  type RecoveryStatus,
  type SetupStatus,
} from '../../api/auth';
import { ApiError } from '../../api/errors';
import { TrustCertificate } from '../TrustCertificate';
import { AuthCard, AuthError } from './AuthCard';
import { HostCommand } from './HostCommand';

/**
 * The message for a failed auth call. A password the policy rejected carries
 * the server's own wording (it names the rule); everything else maps to a
 * fixed string, so an unexpected server message is never shown verbatim.
 */
function failureMessage(
  err: unknown,
  t: TFunction<'common'>,
  byCode: Record<string, string>,
  refusedField?: string,
): string {
  if (!(err instanceof ApiError)) return t('auth.connectionFailed');
  if (err.code === 'invalid_input') return err.message;
  if (err.status === 429) return t('auth.busy');
  // A 403 is a refused setup code or recovery token only when it names that
  // field; the Host-header guard answers 403 too.
  if (err.code === 'permission_denied' && err.field !== refusedField)
    return t('auth.connectionFailed');
  return byCode[err.code] ?? t('auth.connectionFailed');
}

/** The local time an RFC 3339 expiry falls at, for the code and token hints. */
function expiryTime(expiresAt: string | undefined): string {
  return expiresAt ? new Date(expiresAt).toLocaleTimeString() : '';
}

function PasswordFields({
  password,
  confirm,
  onPassword,
  onConfirm,
  mismatch,
}: {
  password: string;
  confirm: string;
  onPassword: (v: string) => void;
  onConfirm: (v: string) => void;
  mismatch: boolean;
}) {
  const { t } = useTranslation('common');
  return (
    <>
      <FormField label={t('auth.password')} hint={t('auth.passwordHint')} required>
        {(control) => (
          <Input
            {...control}
            data-testid="new-password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => onPassword(e.target.value)}
          />
        )}
      </FormField>
      <FormField
        label={t('auth.confirmPassword')}
        error={mismatch ? t('auth.passwordMismatch') : undefined}
        required
      >
        {(control) => (
          <Input
            {...control}
            data-testid="confirm-password"
            type="password"
            autoComplete="new-password"
            value={confirm}
            onChange={(e) => onConfirm(e.target.value)}
          />
        )}
      </FormField>
    </>
  );
}

interface LoginFormProps {
  /** A notice to show above the form (a reset password, an ended session). */
  notice: string;
  recovery: RecoveryStatus | null;
  onSignedIn: () => void;
  onRecover: () => void;
}

export function LoginForm({
  notice,
  recovery,
  onSignedIn,
  onRecover,
}: LoginFormProps): ReactElement {
  const { t } = useTranslation('common');
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await login(username, password);
      setPassword('');
      onSignedIn();
    } catch (err: unknown) {
      setError(failureMessage(err, t, { unauthenticated: t('auth.login.invalid') }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthCard
      title={t('auth.login.title')}
      subtitle={t('auth.login.subtitle')}
      titleTestId="login-title"
    >
      <form className="mt-6 flex flex-col gap-4" onSubmit={submit}>
        {notice ? (
          <p role="status" data-testid="login-notice" className="text-sm text-text-secondary">
            {notice}
          </p>
        ) : null}
        <FormField label={t('auth.username')} required>
          {(control) => (
            <Input
              {...control}
              data-testid="login-username"
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('auth.password')} required>
          {(control) => (
            <Input
              {...control}
              data-testid="login-password"
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          )}
        </FormField>
        <AuthError message={error} testId="login-error" />
        <Button
          type="submit"
          variant="primary"
          data-testid="login-submit"
          className="w-full"
          loading={busy}
          disabled={!username || !password}
        >
          {busy ? t('auth.login.submitting') : t('auth.login.submit')}
        </Button>
        {recovery?.active ? (
          <button
            type="button"
            data-testid="forgot-password"
            onClick={onRecover}
            className="text-sm text-text-muted hover:text-brand-primary"
          >
            {t('auth.login.forgotPassword')}
          </button>
        ) : recovery?.triggerStep ? (
          <div data-testid="recovery-how-to" className="flex flex-col gap-2">
            <p className="text-xs text-text-muted">{t('auth.recovery.howTo')}</p>
            <HostCommand step={recovery.triggerStep} testId="recovery-trigger-command" />
          </div>
        ) : null}
      </form>
      <details className="mt-4 text-xs text-text-muted" data-testid="sign-in-trust-certificate">
        <summary className="cursor-pointer hover:text-brand-primary">
          {t('trustCertificate.signInLink')}
        </summary>
        <div className="mt-2">
          <TrustCertificate />
        </div>
      </details>
    </AuthCard>
  );
}

interface SetupFormProps {
  status: SetupStatus;
  onSetUp: () => void;
}

export function SetupForm({ status, onSetUp }: SetupFormProps): ReactElement {
  const { t } = useTranslation('common');
  const [code, setCode] = useState('');
  const [username, setUsername] = useState(status.defaultUsername ?? 'admin');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const mismatch = confirm !== '' && confirm !== password;
  const expires = expiryTime(status.expiresAt);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (mismatch) return;
    setBusy(true);
    setError('');
    try {
      await completeSetup({ code: code.trim(), username, password });
      onSetUp();
    } catch (err: unknown) {
      setError(
        failureMessage(
          err,
          t,
          {
            permission_denied: t('auth.setup.codeInvalid'),
            conflict: t('auth.setup.alreadySetUp'),
          },
          'code',
        ),
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthCard
      title={t('auth.setup.title')}
      subtitle={t('auth.setup.subtitle')}
      titleTestId="setup-title"
    >
      <form className="mt-6 flex flex-col gap-4" onSubmit={submit}>
        {status.setupCodeStep && (
          <HostCommand step={status.setupCodeStep} testId="setup-code-command" />
        )}
        <FormField
          label={t('auth.setup.codeLabel')}
          hint={t('auth.setup.codeHint', { time: expires })}
          required
        >
          {(control) => (
            <Input
              {...control}
              data-testid="setup-code"
              autoComplete="one-time-code"
              spellCheck={false}
              className="font-mono"
              value={code}
              onChange={(e) => setCode(e.target.value)}
            />
          )}
        </FormField>
        <FormField label={t('auth.username')} required>
          {(control) => (
            <Input
              {...control}
              data-testid="setup-username"
              autoComplete="username"
              autoCapitalize="none"
              spellCheck={false}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          )}
        </FormField>
        <PasswordFields
          password={password}
          confirm={confirm}
          onPassword={setPassword}
          onConfirm={setConfirm}
          mismatch={mismatch}
        />
        <AuthError message={error} testId="setup-error" />
        <Button
          type="submit"
          variant="primary"
          data-testid="setup-submit"
          className="w-full"
          loading={busy}
          disabled={!code.trim() || !username || !password || confirm !== password}
        >
          {busy ? t('auth.setup.submitting') : t('auth.setup.submit')}
        </Button>
        <p className="text-xs text-text-muted">{t('auth.setup.headlessHint')}</p>
      </form>
    </AuthCard>
  );
}

interface RecoveryFormProps {
  status: RecoveryStatus;
  onRecovered: () => void;
  onBack: () => void;
}

export function RecoveryForm({ status, onRecovered, onBack }: RecoveryFormProps): ReactElement {
  const { t } = useTranslation('common');
  const [token, setToken] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const mismatch = confirm !== '' && confirm !== password;
  const expires = expiryTime(status.expiresAt);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (mismatch) return;
    setBusy(true);
    setError('');
    try {
      await completeRecovery({ token: token.trim(), password });
      onRecovered();
    } catch (err: unknown) {
      setError(
        failureMessage(err, t, { permission_denied: t('auth.recovery.tokenInvalid') }, 'token'),
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthCard
      title={t('auth.recovery.title')}
      subtitle={t('auth.recovery.subtitle')}
      titleTestId="recovery-title"
    >
      <form className="mt-6 flex flex-col gap-4" onSubmit={submit}>
        {status.tokenStep && (
          <HostCommand step={status.tokenStep} testId="recovery-token-command" />
        )}
        <FormField
          label={t('auth.recovery.tokenLabel')}
          hint={t('auth.recovery.tokenHint', { time: expires })}
          required
        >
          {(control) => (
            <Input
              {...control}
              data-testid="recovery-token"
              autoComplete="one-time-code"
              spellCheck={false}
              className="font-mono"
              value={token}
              onChange={(e) => setToken(e.target.value)}
            />
          )}
        </FormField>
        <PasswordFields
          password={password}
          confirm={confirm}
          onPassword={setPassword}
          onConfirm={setConfirm}
          mismatch={mismatch}
        />
        <AuthError message={error} testId="recovery-error" />
        <Button
          type="submit"
          variant="primary"
          data-testid="recovery-submit"
          className="w-full"
          loading={busy}
          disabled={!token.trim() || !password || confirm !== password}
        >
          {busy ? t('auth.recovery.submitting') : t('auth.recovery.submit')}
        </Button>
        <button
          type="button"
          onClick={onBack}
          className="text-sm text-text-muted hover:text-brand-primary"
        >
          {t('auth.recovery.back')}
        </button>
      </form>
    </AuthCard>
  );
}
