import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { Toggle } from '@mustardseednetworks/ui-shared/Toggle';
import type { TFunction } from 'i18next';
import { type ReactElement, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import { stepUpRefusal } from '../api/stepUp';
import {
  checkForUpdate,
  fetchUpdateState,
  installUpdate,
  saveUpdateSettings,
  type UpdateAttempt,
  type UpdateState,
} from '../api/update';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { StepUpPasswordField } from '../ui/StepUpPasswordField';

/**
 * Settings > About > Updates (ADR 0012). Both opt-ins start off, and while
 * they are off NIAC makes no update request. With checking on, a newer
 * release shows here with its notes and, for an administrator, an Install
 * button. NIAC is usually running a simulation, and an update never stops
 * one: the notice says the install waits for it.
 */
export function UpdateSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const dialogLabels = useDialogLabels();
  const { isAdmin } = useScope();
  const [state, setState] = useState<UpdateState | null>(null);
  const [error, setError] = useState<ActionErrorWire | null>(null);
  const [busy, setBusy] = useState(false);
  const [installing, setInstalling] = useState(false);
  const [password, setPassword] = useState('');
  const [installError, setInstallError] = useState<ActionErrorWire | null>(null);

  const load = useCallback(() => {
    fetchUpdateState()
      .then(setState)
      .catch((err: unknown) => setError(toActionError(err)));
  }, []);
  useEffect(load, [load]);

  const run = async (action: () => Promise<UpdateState>) => {
    setBusy(true);
    setError(null);
    try {
      setState(await action());
    } catch (err) {
      setError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  const setCheck = (check: boolean) =>
    run(async () => {
      const saved = await saveUpdateSettings(check, check && (state?.settings.automatic ?? false));
      // Turning checking on looks at once rather than at the next 6-hour round.
      return check ? checkForUpdate() : saved;
    });
  const setAutomatic = (automatic: boolean) => run(() => saveUpdateSettings(true, automatic));

  const closeInstall = () => {
    setPassword('');
    setInstallError(null);
    setInstalling(false);
  };
  const confirmInstall = async () => {
    if (password === '' || busy) return;
    const entered = password;
    setPassword('');
    setBusy(true);
    setInstallError(null);
    try {
      setState(await installUpdate(entered));
      setInstalling(false);
    } catch (err) {
      setInstallError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  const settings = state?.settings;
  const availability = state?.availability ?? null;
  const attempt = state?.lastAttempt ?? null;

  return (
    <div className="stack-sm" data-testid="update-settings">
      <p className="text-xs text-text-muted">{t('updates.what')}</p>
      {settings && (
        <>
          <Toggle
            label={t('updates.check')}
            description={t('updates.checkDescription')}
            checked={settings.check}
            disabled={!isAdmin || busy}
            onChange={(checked) => void setCheck(checked)}
            data-testid="update-check-toggle"
          />
          <Toggle
            label={t('updates.automatic')}
            description={t('updates.automaticDescription')}
            checked={settings.automatic}
            disabled={!isAdmin || busy || !settings.check}
            onChange={(checked) => void setAutomatic(checked)}
            data-testid="update-automatic-toggle"
          />
          {!isAdmin && (
            <p className="text-xs text-text-muted" data-testid="update-admin-only">
              {t('updates.adminOnly')}
            </p>
          )}
          {settings.source !== 'github' && (
            <p className="text-xs text-text-muted" data-testid="update-source">
              {t('updates.source', { source: settings.source })}
            </p>
          )}
        </>
      )}

      {settings?.check && availability?.available && (
        <div
          className="stack-sm rounded-lg border border-surface-border bg-surface-hover p-3"
          data-testid="update-notice"
        >
          <p className="text-sm text-text-primary">
            {t('updates.available', { latest: availability.latest, running: availability.running })}
          </p>
          {availability.notesUrl && (
            <a
              href={availability.notesUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs text-brand-primary-strong underline"
              data-testid="update-notes-link"
            >
              {t('updates.notes')}
            </a>
          )}
          {state?.runActive && (
            <p className="text-xs text-text-muted" data-testid="update-run-active">
              {t('updates.runActive')}
            </p>
          )}
          {state?.requestPending ? (
            <p className="text-xs text-text-muted" data-testid="update-requested">
              {state.runActive ? t('updates.requestedWaiting') : t('updates.requested')}
            </p>
          ) : isAdmin ? (
            <Button
              variant="primary"
              size="sm"
              onClick={() => setInstalling(true)}
              disabled={busy}
              data-testid="update-install-open"
            >
              {t('updates.install')}
            </Button>
          ) : (
            <p className="text-xs text-text-muted" data-testid="update-install-admin-only">
              {t('updates.installAdminOnly')}
            </p>
          )}
        </div>
      )}

      {settings?.check && availability && !availability.available && !availability.error && (
        <p className="text-xs text-text-muted" data-testid="update-up-to-date">
          {t('updates.upToDate', { running: availability.running })}
        </p>
      )}
      {settings?.check && availability?.error && (
        <p className="text-xs text-status-warning" data-testid="update-check-error">
          {t('updates.checkFailed', { error: availability.error })}
        </p>
      )}
      {settings?.check && isAdmin && (
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void run(checkForUpdate)}
          loading={busy}
          data-testid="update-check-now"
        >
          {t('updates.checkNow')}
        </Button>
      )}
      {attempt && (
        <p className="text-xs text-text-muted" data-testid="update-last-attempt">
          {attemptText(t, attempt)}
          {attempt.error ? ` ${attempt.error}` : ''}
        </p>
      )}
      <ActionFailure error={error} data-testid="update-error" />

      <Modal
        open={installing}
        onClose={closeInstall}
        title={t('updates.confirmTitle')}
        closeLabel={dialogLabels.closeLabel}
        busy={busy}
        closeOnBackdrop={false}
        data-testid="update-install-dialog"
        footer={
          <>
            <Button onClick={closeInstall} disabled={busy} data-autofocus="">
              {dialogLabels.cancelLabel}
            </Button>
            <Button
              variant="primary"
              onClick={() => void confirmInstall()}
              loading={busy}
              disabled={password === ''}
              data-testid="update-install-confirm"
            >
              {t('updates.install')}
            </Button>
          </>
        }
      >
        <div className="stack">
          <p data-testid="update-install-warning">
            {state?.runActive ? t('updates.confirmWaits') : t('updates.confirmRestarts')}
          </p>
          <StepUpPasswordField
            error={stepUpRefusal(installError)}
            value={password}
            onChange={setPassword}
            disabled={busy}
            onSubmit={() => void confirmInstall()}
          />
          <ActionFailure
            error={stepUpRefusal(installError) === undefined ? installError : null}
            data-testid="update-install-error"
          />
        </div>
      </Modal>
    </div>
  );
}

/** What the host's last update attempt did, in the operator's words. */
function attemptText(t: TFunction<'settings'>, attempt: UpdateAttempt): string {
  const values = {
    from: attempt.from,
    to: attempt.to ?? '',
    at: new Date(attempt.at).toLocaleString(),
  };
  switch (attempt.outcome) {
    case 'installed':
      return t('updates.outcome.installed', values);
    case 'up_to_date':
      return t('updates.outcome.up_to_date', values);
    case 'rolled_back':
      return t('updates.outcome.rolled_back', values);
    case 'failed':
      return t('updates.outcome.failed', values);
    case 'run_active':
      return t('updates.outcome.run_active', values);
  }
}
