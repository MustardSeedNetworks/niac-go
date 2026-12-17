import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import { restartNiac } from '../api/restart';
import { stepUpRefusal } from '../api/stepUp';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { StepUpPasswordField } from '../ui/StepUpPasswordField';

/**
 * Restart NIAC from Settings > Daemon: administrators only, confirmed with the
 * password (ADR 0010). The dialog says first that restarting signs everyone
 * out; once the daemon accepts, AuthGate takes the screen until NIAC is back.
 */
export function RestartNiac(): ReactElement {
  const { t } = useTranslation('common');
  const dialogLabels = useDialogLabels();
  const { isAdmin } = useScope();
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ActionErrorWire | null>(null);

  const close = () => {
    setPassword('');
    setError(null);
    setOpen(false);
  };
  const confirm = async () => {
    if (password === '' || busy) return;
    const entered = password;
    setPassword('');
    setBusy(true);
    setError(null);
    try {
      await restartNiac(entered);
    } catch (err) {
      setError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="stack-sm" data-testid="restart-niac">
      <p className="text-xs text-text-muted">{t('restart.what')}</p>
      {isAdmin ? (
        <Button
          variant="secondary"
          size="sm"
          onClick={() => setOpen(true)}
          data-testid="restart-niac-open"
        >
          {t('restart.button')}
        </Button>
      ) : (
        <p className="text-xs text-text-muted" data-testid="restart-niac-admin-only">
          {t('restart.adminOnly')}
        </p>
      )}
      <Modal
        open={open}
        onClose={close}
        title={t('restart.confirmTitle')}
        closeLabel={dialogLabels.closeLabel}
        busy={busy}
        closeOnBackdrop={false}
        data-testid="restart-niac-dialog"
        footer={
          <>
            <Button onClick={close} disabled={busy} data-autofocus="">
              {dialogLabels.cancelLabel}
            </Button>
            <Button
              variant="destructive"
              onClick={() => void confirm()}
              loading={busy}
              disabled={password === ''}
              data-testid="restart-niac-confirm"
            >
              {t('restart.confirm')}
            </Button>
          </>
        }
      >
        <div className="stack">
          <p data-testid="restart-niac-warning">{t('restart.signsEveryoneOut')}</p>
          <StepUpPasswordField
            error={stepUpRefusal(error)}
            value={password}
            onChange={setPassword}
            disabled={busy}
            onSubmit={() => void confirm()}
          />
          <ActionFailure
            error={stepUpRefusal(error) === undefined ? error : null}
            data-testid="restart-niac-error"
          />
        </div>
      </Modal>
    </div>
  );
}
