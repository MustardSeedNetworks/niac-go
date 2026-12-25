import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Modal } from '@mustardseednetworks/ui-shared/Modal';
import { type ReactElement, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import {
  downloadLibraryBackup,
  isFileRefusal,
  type LibraryRestoreResponse,
  restoreLibrary,
  saveFile,
} from '../api/maintenance';
import { stepUpRefusal } from '../api/stepUp';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { StepUpPasswordField } from '../ui/StepUpPasswordField';

/**
 * Settings > Daemon: download the content library, and put a backup back. Both
 * are for administrators. The restore replaces the whole library, so it asks
 * for the password again (ADR 0010).
 */
export function LibraryBackupSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const { isAdmin } = useScope();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ActionErrorWire | null>(null);

  const download = async () => {
    setBusy(true);
    setError(null);
    try {
      saveFile(await downloadLibraryBackup(), 'niac-library');
    } catch (err) {
      const failure = toActionError(err);
      // The one precondition a backup has.
      setError(
        failure.code === 'precondition'
          ? { ...failure, message: t('backup.nothing'), hint: t('backup.nothingHint') }
          : failure,
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="stack-sm" data-testid="library-backup">
      <p className="text-xs text-text-muted">{t('backup.what')}</p>
      {isAdmin ? (
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="secondary"
            loading={busy}
            onClick={() => void download()}
            data-testid="library-backup-download"
          >
            {t('backup.download')}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setOpen(true)}
            data-testid="library-restore-open"
          >
            {t('backup.restore')}
          </Button>
        </div>
      ) : (
        <p className="text-xs text-text-muted" data-testid="library-backup-admin-only">
          {t('backup.adminOnly')}
        </p>
      )}
      <ActionFailure error={error} data-testid="library-backup-error" />
      {open && <RestoreDialog onClose={() => setOpen(false)} />}
    </div>
  );
}

function RestoreDialog({ onClose }: { onClose: () => void }): ReactElement {
  const { t } = useTranslation('settings');
  const dialogLabels = useDialogLabels();
  const [file, setFile] = useState<File | null>(null);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [restored, setRestored] = useState<LibraryRestoreResponse | null>(null);
  const [error, setError] = useState<ActionErrorWire | null>(null);
  const passwordRefusal = stepUpRefusal(error);

  const confirm = async () => {
    if (file === null || password === '' || busy) return;
    const entered = password;
    setPassword('');
    setBusy(true);
    setError(null);
    try {
      setRestored(await restoreLibrary(file, entered));
    } catch (err) {
      setError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      onClose={onClose}
      title={t('backup.restoreTitle')}
      closeLabel={dialogLabels.closeLabel}
      // Every page shows the library the restore replaced, so it ends in a reload.
      busy={busy || restored !== null}
      closeOnBackdrop={false}
      data-testid="library-restore-dialog"
      footer={
        restored !== null ? (
          <Button
            variant="primary"
            onClick={() => window.location.reload()}
            data-testid="library-restore-reload"
          >
            {t('backup.reload')}
          </Button>
        ) : (
          <>
            <Button onClick={onClose} disabled={busy}>
              {dialogLabels.cancelLabel}
            </Button>
            <Button
              variant="destructive"
              onClick={() => void confirm()}
              loading={busy}
              disabled={file === null || password === ''}
              data-testid="library-restore-confirm"
            >
              {t('backup.restoreConfirm')}
            </Button>
          </>
        )
      }
    >
      {restored !== null ? (
        <RestoreResult result={restored} />
      ) : (
        <div className="stack">
          <p>{t('backup.restoreWarning')}</p>
          <FormField
            label={t('backup.file')}
            error={isFileRefusal(error) ? `${error?.message} ${error?.hint}` : undefined}
            required
          >
            {(control) => (
              <Input
                {...control}
                type="file"
                accept=".tar.gz,.tgz,application/gzip"
                disabled={busy}
                onChange={(event) => setFile(event.target.files?.[0] ?? null)}
                data-testid="library-restore-file"
              />
            )}
          </FormField>
          <StepUpPasswordField
            error={passwordRefusal}
            value={password}
            onChange={setPassword}
            disabled={busy}
            onSubmit={() => void confirm()}
          />
          <ActionFailure
            error={passwordRefusal === undefined && !isFileRefusal(error) ? error : null}
            data-testid="library-restore-error"
          />
        </div>
      )}
    </Modal>
  );
}

function RestoreResult({ result }: { result: LibraryRestoreResponse }): ReactElement {
  const { t } = useTranslation('settings');
  const { skipped = [], skippedMore = 0 } = result;
  const names = skipped.join(', ');
  return (
    <div className="stack-sm">
      <p data-testid="library-restore-done">{t('backup.restored')}</p>
      {skipped.length > 0 && (
        <p className="text-status-warning" data-testid="library-restore-skipped">
          {skippedMore > 0
            ? t('backup.skippedMore', { names, more: skippedMore })
            : t('backup.skipped', { names })}{' '}
          {t('backup.skippedAdvice')}
        </p>
      )}
    </div>
  );
}
