import { Card } from '@mustardseednetworks/ui-shared/Card';
import { useTranslation } from 'react-i18next';
import { forgetSavedSession } from '../../api/client';
import type { FailedRecoverySession, SimulationRecovery } from '../../api/types';
import { EndSessionDialog } from '../../components/simulation/EndSessionDialog';
import { useEndSession } from '../../hooks/useEndSession';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { SmallText } from '../../ui/Typography';

interface SavedSessionRecoveryCardProps {
  recovery: SimulationRecovery;
  /** Called after a session is forgotten so the status behind `recovery` reloads. */
  onForgotten: () => void;
}

const sessionIdOf = (session: FailedRecoverySession) => session.sessionId;

/**
 * The saved sessions the daemon could not restore at startup. Nothing here
 * blocks a new start; the card exists so a stale record, for example one whose
 * USB adapter is unplugged, can be forgotten without editing a root-owned file.
 */
export function SavedSessionRecoveryCard({ recovery, onForgotten }: SavedSessionRecoveryCardProps) {
  const { t } = useTranslation('pages');
  const forget = useEndSession({
    idOf: sessionIdOf,
    end: forgetSavedSession,
    refusal: 'forget_unsaved',
    onEnded: onForgotten,
  });

  const failed = recovery.failed ?? [];
  if (recovery.state !== 'failed' || failed.length === 0) return null;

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
                disabled={forget.ending}
                onClick={() => void forget.request(session)}
                aria-label={t('runtime.recovery.forgetLabel', { session: session.sessionId })}
                data-testid={`forget-saved-session-${session.sessionId}`}
              >
                {t('runtime.recovery.forget')}
              </ActionButton>
            </li>
          ))}
        </ul>
        <ActionFailure error={forget.failure.error} data-testid="forget-saved-session-error" />
      </div>
      <EndSessionDialog
        kind="forget"
        pending={forget.pending}
        ending={forget.ending}
        saveFailure={forget.saveFailure}
        onConfirm={forget.confirm}
        onCancel={forget.cancel}
        title={t('runtime.recovery.confirmTitle')}
        message={t('runtime.recovery.confirmMessage', {
          session: forget.pending?.target.sessionId ?? '',
        })}
        confirmLabel={t('runtime.recovery.forget')}
      />
    </Card>
  );
}
