import { Card } from '@mustardseednetworks/ui-shared/Card';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { forgetSavedSession } from '../../api/client';
import type { FailedRecoverySession, SimulationRecovery } from '../../api/types';
import { useActionFailure } from '../../hooks/useActionFailure';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { useDialogLabels } from '../../ui/dialogLabels';
import { SmallText } from '../../ui/Typography';

interface SavedSessionRecoveryCardProps {
  recovery: SimulationRecovery;
  /** Called after a session is forgotten so the status behind `recovery` reloads. */
  onForgotten: () => void;
}

/**
 * The saved sessions the daemon could not restore at startup. Nothing here
 * blocks a new start; the card exists so a stale record, for example one whose
 * USB adapter is unplugged, can be forgotten without editing a root-owned file.
 */
export function SavedSessionRecoveryCard({ recovery, onForgotten }: SavedSessionRecoveryCardProps) {
  const { t } = useTranslation('pages');
  const dialogLabels = useDialogLabels();
  const [target, setTarget] = useState<FailedRecoverySession | null>(null);
  const [forgetting, setForgetting] = useState(false);

  const failed = recovery.failed ?? [];
  // Kept beside the list until the set of saved sessions changes.
  const forgetFailure = useActionFailure([failed.map((session) => session.sessionId).join(',')]);
  if (recovery.state !== 'failed' || failed.length === 0) return null;

  const confirmForget = async () => {
    if (!target) return;
    setForgetting(true);
    forgetFailure.clear();
    try {
      await forgetSavedSession(target.sessionId);
      onForgotten();
    } catch (err) {
      forgetFailure.fail(err);
    } finally {
      setForgetting(false);
      setTarget(null);
    }
  };

  return (
    <Card title={t('runtime.recovery.title')} data-testid="saved-session-recovery-card">
      <div className="stack">
        <SmallText>{t('runtime.recovery.help')}</SmallText>
        <ul className="stack-sm">
          {failed.map((session) => (
            <li
              key={session.sessionId}
              className="flex flex-wrap items-center justify-between gap-default rounded border border-surface-border px-3 py-row"
              data-testid={`saved-session-${session.sessionId}`}
            >
              <div>
                <p className="font-semibold text-text-primary">
                  {t('runtime.recovery.session', {
                    session: session.sessionId,
                    interface: session.interface,
                  })}
                </p>
                <SmallText className="text-text-muted">{session.reason}</SmallText>
              </div>
              <ActionButton
                action="admin"
                variant="secondary"
                onClick={() => setTarget(session)}
                aria-label={t('runtime.recovery.forgetLabel', { session: session.sessionId })}
                data-testid={`forget-saved-session-${session.sessionId}`}
              >
                {t('runtime.recovery.forget')}
              </ActionButton>
            </li>
          ))}
        </ul>
        <ActionFailure error={forgetFailure.error} data-testid="forget-saved-session-error" />
      </div>
      <ConfirmDialog
        {...dialogLabels}
        open={target !== null}
        onConfirm={() => void confirmForget()}
        onCancel={() => setTarget(null)}
        title={t('runtime.recovery.confirmTitle')}
        message={t('runtime.recovery.confirmMessage', { session: target?.sessionId ?? '' })}
        confirmLabel={t('runtime.recovery.forget')}
        confirming={forgetting}
      />
    </Card>
  );
}
