import { type ReactElement, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { daemonStartedAt } from '../api/restart';
import { Button } from '../shared/Button';
import { ActionFailure } from '../ui/ActionFailure';

/** How often /__version is asked while NIAC restarts. */
const POLL_INTERVAL_MS = 1000;
/** After this long without the restarted daemon, the operator is told what to check. */
const GIVE_UP_AFTER_MS = 120_000;

interface RestartProgressProps {
  /** The startedAt of the daemon that was asked to restart. */
  since: string;
  /** The restarted daemon answers: every session has ended, so sign in. */
  onBack: () => void;
}

/**
 * The whole screen while NIAC restarts: what is happening, then sign-in once
 * /__version answers with a different startedAt. Waiting has an end: after
 * two minutes it says what to check, and can keep waiting.
 */
export function RestartProgress({ since, onBack }: RestartProgressProps): ReactElement {
  const { t } = useTranslation('common');
  const [gaveUp, setGaveUp] = useState(false);

  useEffect(() => {
    if (gaveUp) return;
    const controller = new AbortController();
    const deadline = Date.now() + GIVE_UP_AFTER_MS;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      const startedAt = await daemonStartedAt(controller.signal).catch(() => null);
      if (controller.signal.aborted) return;
      if (startedAt !== null && startedAt !== since) {
        onBack();
        return;
      }
      if (Date.now() >= deadline) {
        setGaveUp(true);
        return;
      }
      timer = setTimeout(() => void poll(), POLL_INTERVAL_MS);
    };
    void poll();
    return () => {
      controller.abort();
      clearTimeout(timer);
    };
  }, [since, onBack, gaveUp]);

  return (
    <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
      <div className="w-full max-w-md stack" data-testid="restart-progress">
        {gaveUp ? (
          <ActionFailure
            error={{ message: t('restart.slowMessage'), hint: t('restart.slowHint') }}
            data-testid="restart-progress-slow"
          />
        ) : (
          <>
            <p
              role="status"
              className="text-lg font-semibold"
              data-testid="restart-progress-status"
            >
              {t('restart.restarting')}
            </p>
            <p className="text-sm text-text-muted">{t('restart.restartingDetail')}</p>
          </>
        )}
        {gaveUp && (
          <Button onClick={() => setGaveUp(false)} data-testid="restart-progress-keep-waiting">
            {t('restart.keepWaiting')}
          </Button>
        )}
      </div>
    </main>
  );
}
