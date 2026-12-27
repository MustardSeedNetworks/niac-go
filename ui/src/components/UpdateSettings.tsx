import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { RadioGroup } from '@mustardseednetworks/ui-shared/RadioGroup';
import type { TFunction } from 'i18next';
import { type ReactElement, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import { stepUpRefusal } from '../api/stepUp';
import {
  checkForUpdate,
  fetchUpdateState,
  installUpdate,
  rollBackUpdate,
  saveUpdateMode,
  type UpdateAttempt,
  type UpdateMode,
  type UpdateRollback,
  type UpdateState,
} from '../api/update';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { StepUpPasswordField } from '../ui/StepUpPasswordField';
import { formatTime } from '../utils/format';
import { UndoneUpdate } from './UndoneUpdate';
import { UpdaterDown } from './UpdaterDown';

const MODES: readonly UpdateMode[] = ['off', 'check', 'automatic'];

function isUpdateMode(value: string): value is UpdateMode {
  return (MODES as readonly string[]).includes(value);
}

// The undone notice says the same and more, so the attempt that led to it, or
// that passed the release over since, is not repeated below it. Another copy that
// had the data is news that the notice does not have.
function attemptBesideUndone({ lastAttempt, undone }: UpdateState): UpdateAttempt | null {
  const told =
    lastAttempt?.cause !== 'in_use' &&
    (lastAttempt?.outcome === 'held' || lastAttempt?.cause !== undefined);
  return told && undone !== null && lastAttempt?.to === undone.version ? null : lastAttempt;
}

/**
 * Settings > About > Updates (ADR 0012). The mode is Off (no update request
 * at all), Check and notify (the default once setup is complete), or Install
 * automatically. Unless it is off, a newer release shows here with its notes
 * and, for an administrator, an Install button. NIAC is usually running a
 * simulation, and an update never stops one: the notice says the install
 * waits for it.
 */
export function UpdateSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const dialogLabels = useDialogLabels();
  const { isAdmin } = useScope();
  const [state, setState] = useState<UpdateState | null>(null);
  const [error, setError] = useState<ActionErrorWire | null>(null);
  const [busy, setBusy] = useState(false);
  const [asking, setAsking] = useState<'install' | 'rollback' | null>(null);
  const [password, setPassword] = useState('');
  const [askError, setAskError] = useState<ActionErrorWire | null>(null);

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

  const setMode = (mode: UpdateMode) =>
    run(async () => {
      const wasOff = state?.settings.mode === 'off';
      const saved = await saveUpdateMode(mode);
      // Turning updates on looks at once rather than at the next 6-hour round.
      return wasOff && mode !== 'off' ? checkForUpdate() : saved;
    });

  const close = () => {
    setPassword('');
    setAskError(null);
    setAsking(null);
  };
  const confirm = async () => {
    if (password === '' || busy) return;
    const entered = password;
    setPassword('');
    setBusy(true);
    setAskError(null);
    try {
      setState(
        await (asking === 'rollback'
          ? rollBackUpdate(entered, rollback?.version ?? '')
          : installUpdate(entered)),
      );
      setAsking(null);
    } catch (err) {
      const failure = toActionError(err);
      const now =
        stepUpRefusal(failure) === undefined
          ? await fetchUpdateState().catch((unread: unknown) => {
              setError(toActionError(unread));
              return null;
            })
          : null;
      if (now?.updater) {
        // The notice on the page says the same, in the user's language, and what helps.
        setState(now);
        setAsking(null);
      } else if (asking === 'rollback' && failure.code === 'conflict') {
        // What was confirmed is out of date: show what holds now, to be confirmed anew.
        setAsking(null);
        setError(failure);
        load();
      } else {
        setAskError(failure);
      }
    } finally {
      setBusy(false);
    }
  };

  const settings = state?.settings;
  const checking = settings !== undefined && settings.mode !== 'off';
  const availability = state?.availability ?? null;
  const attempt = state?.lastAttempt ?? null;
  const rollback = state?.rollback ?? null;

  return (
    <div className="stack-sm" data-testid="update-settings">
      <p className="text-xs text-text-muted">{t('updates.what')}</p>
      {settings && (
        <>
          <RadioGroup
            label={t('updates.modeLabel')}
            name="update-mode"
            value={settings.mode}
            onValueChange={(mode) => {
              if (isUpdateMode(mode)) void setMode(mode);
            }}
            disabled={!isAdmin || busy}
            options={[
              {
                value: 'off',
                label: t('updates.off'),
                description: t('updates.offDescription'),
                'data-testid': 'update-mode-off',
              },
              {
                value: 'check',
                label: t('updates.check'),
                description: t('updates.checkDescription'),
                'data-testid': 'update-mode-check',
              },
              {
                value: 'automatic',
                label: t('updates.automatic'),
                description: t('updates.automaticDescription'),
                'data-testid': 'update-mode-automatic',
              },
            ]}
            data-testid="update-mode"
          />
          {!isAdmin && (
            <p className="text-xs text-text-muted" data-testid="update-admin-only">
              {t('updates.adminOnly')}
            </p>
          )}
          <Source source={settings.source} />
        </>
      )}

      {state?.updater && (state.rollback || (checking && availability?.available)) && (
        <UpdaterDown down={state.updater} />
      )}
      {state?.undone && <UndoneUpdate undone={state.undone} mode={state.settings.mode} />}
      {checking && availability?.available && (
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
              className="block w-fit text-xs text-brand-primary-strong underline"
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
          {state?.requestPending && !state.rollbackPending ? (
            <p className="text-xs text-text-muted" data-testid="update-requested">
              {state.runActive ? t('updates.requestedWaiting') : t('updates.requested')}
            </p>
          ) : isAdmin ? (
            <Button
              variant="primary"
              size="sm"
              onClick={() => setAsking('install')}
              disabled={busy || state?.rollbackPending}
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

      {checking && availability && !availability.available && !availability.failed && (
        <p className="text-xs text-text-muted" data-testid="update-up-to-date">
          {t('updates.upToDate', { running: availability.running })}
        </p>
      )}
      {checking && availability?.failed && <CheckFailed error={availability.error} />}
      {checking && isAdmin && (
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
      {attempt && state?.cutShort && (
        <Alert tone="error" title={t('updates.cutShort')} data-testid="update-cut-short">
          <p>{t('updates.cutShortDescription', { to: attempt.to ?? '' })}</p>
        </Alert>
      )}
      <LastAttempt
        attempt={state && attemptBesideUndone(state)}
        waiting={state?.waiting ?? false}
      />
      {state?.rollback && (
        <Rollback
          state={state}
          rollback={state.rollback}
          canAsk={isAdmin}
          busy={busy}
          onAsk={() => setAsking('rollback')}
        />
      )}
      <ActionFailure error={error} data-testid="update-error" />

      <Modal
        open={asking !== null}
        onClose={close}
        title={
          asking === 'rollback'
            ? t('updates.rollbackConfirmTitle', { version: rollback?.version ?? '' })
            : t('updates.confirmTitle')
        }
        closeLabel={dialogLabels.closeLabel}
        busy={busy}
        closeOnBackdrop={false}
        data-testid={asking === 'rollback' ? 'update-rollback-dialog' : 'update-install-dialog'}
        footer={
          <>
            <Button onClick={close} disabled={busy} data-autofocus="">
              {dialogLabels.cancelLabel}
            </Button>
            <Button
              variant={asking === 'rollback' ? 'destructive' : 'primary'}
              onClick={() => void confirm()}
              loading={busy}
              disabled={password === ''}
              data-testid={
                asking === 'rollback' ? 'update-rollback-confirm' : 'update-install-confirm'
              }
            >
              {asking === 'rollback'
                ? t('updates.rollback', { version: rollback?.version ?? '' })
                : t('updates.install')}
            </Button>
          </>
        }
      >
        <div className="stack">
          {asking === 'rollback' ? (
            <Alert tone="warning" data-testid="update-rollback-warning">
              <p>{t('updates.rollbackWarning', rollbackValues(rollback))}</p>
              <p>{t('updates.rollbackLeaked')}</p>
            </Alert>
          ) : (
            <p data-testid="update-install-warning">
              {state?.runActive ? t('updates.confirmWaits') : t('updates.confirmRestarts')}
            </p>
          )}
          <StepUpPasswordField
            error={stepUpRefusal(askError)}
            value={password}
            onChange={setPassword}
            disabled={busy}
            onSubmit={() => void confirm()}
          />
          <ActionFailure
            error={stepUpRefusal(askError) === undefined ? askError : null}
            data-testid="update-install-error"
          />
        </div>
      </Modal>
    </div>
  );
}

function rollbackValues(rollback: UpdateRollback | null) {
  return {
    version: rollback?.version ?? '',
    replacedBy: rollback?.replacedBy ?? '',
    at: rollback ? formatTime(rollback.at) : '',
  };
}

/** The last update, which an administrator can take back while none waits. */
function Rollback(props: {
  state: UpdateState;
  rollback: UpdateRollback;
  canAsk: boolean;
  busy: boolean;
  onAsk: () => void;
}): ReactElement {
  const { t } = useTranslation('settings');
  const { state, busy } = props;
  const values = rollbackValues(props.rollback);
  return (
    <div className="stack-sm" data-testid="update-rollback">
      <p className="text-xs text-text-muted">{t('updates.rollbackWhat', values)}</p>
      {state.rollbackPending ? (
        <p className="text-xs text-text-muted" data-testid="update-rollback-requested">
          {t('updates.rollbackRequested')}
        </p>
      ) : (
        props.canAsk && (
          <Button
            variant="destructive"
            size="sm"
            onClick={props.onAsk}
            disabled={busy || state.runActive || state.requestPending}
            data-testid="update-rollback-open"
          >
            {t('updates.rollback', values)}
          </Button>
        )
      )}
      {props.canAsk && state.runActive && !state.rollbackPending && (
        <p className="text-xs text-text-muted" data-testid="update-rollback-run-active">
          {t('updates.rollbackRunActive')}
        </p>
      )}
    </div>
  );
}

function Source({ source }: { source: string }): ReactElement | null {
  const { t } = useTranslation('settings');
  if (source === 'github') {
    return null;
  }
  return (
    <p className="text-xs text-text-muted" data-testid="update-source">
      {source === 'own' ? t('updates.sourceOwn') : t('updates.source', { source })}
    </p>
  );
}

function CheckFailed({ error }: { error: string | undefined }): ReactElement {
  const { t } = useTranslation('settings');
  return (
    <p className="text-xs text-status-warning" data-testid="update-check-error">
      {error
        ? t('updates.checkFailed', { error })
        : `${t('updates.checkFailedNoReason')} ${t('updates.detailsForAdmin')}`}
    </p>
  );
}

function LastAttempt({
  attempt,
  waiting,
}: {
  attempt: UpdateAttempt | null;
  waiting: boolean;
}): ReactElement | null {
  const { t } = useTranslation('settings');
  if (attempt === null) {
    return null;
  }
  return (
    <p className="text-xs text-text-muted" data-testid="update-last-attempt">
      {waiting ? t('updates.waiting', { to: attempt.to ?? '' }) : attemptText(t, attempt)}
      {attemptReason(t, attempt)}
      {attempt.detailsHidden && ` ${t('updates.detailsForAdmin')}`}
    </p>
  );
}

function attemptReason(t: TFunction<'settings'>, attempt: UpdateAttempt): string {
  if (attempt.cause !== 'in_use') {
    return attempt.error ? ` ${attempt.error}` : '';
  }
  return attempt.process
    ? ` ${t('updates.outcome.in_use_process', { process: String(attempt.process) })}`
    : ` ${t('updates.outcome.in_use')}`;
}

/** What the host's last update attempt did, in the operator's words. */
function attemptText(t: TFunction<'settings'>, attempt: UpdateAttempt): string {
  const values = {
    from: attempt.from,
    to: attempt.to ?? '',
    at: formatTime(attempt.at),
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
    case 'reverted':
      return t('updates.outcome.reverted', values);
    case 'rollback_refused':
      return t('updates.outcome.rollback_refused', values);
    case 'held':
      return t('updates.outcome.held', values);
    case 'unsettled':
      return t('updates.outcome.unsettled', values);
  }
}
