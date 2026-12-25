import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import type { TFunction } from 'i18next';
import { type FormEvent, type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { completeRecovery, type KeptTokens, type RecoveryStatus } from '../../api/auth';
import { ApiError } from '../../api/errors';
import { formatClock } from '../../utils/format';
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
  return expiresAt ? formatClock(expiresAt) : '';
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

interface RecoveryFormProps {
  status: RecoveryStatus;
  onRecovered: (kept: KeptTokens) => void;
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
      onRecovered(await completeRecovery({ token: token.trim(), password }));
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
        <Button variant="link" size="sm" onClick={onBack}>
          {t('auth.recovery.back')}
        </Button>
      </form>
    </AuthCard>
  );
}
