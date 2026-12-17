import { waitForRestart } from '@mustardseednetworks/auth-ui/restart';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { type ReactElement, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { probeVersion } from '../api/restart';
import { ActionFailure } from '../ui/ActionFailure';

/** How often /__version is asked while NIAC restarts. */
const POLL_INTERVAL_MS = 1000;
/** After this long without the restarted daemon, the operator is told what to check. */
const GIVE_UP_AFTER_MS = 120_000;
/** The abort reason the deadline gives the wait. */
const GAVE_UP = Symbol('gave up');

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
    const deadline = setTimeout(() => controller.abort(GAVE_UP), GIVE_UP_AFTER_MS);
    waitForRestart({
      since,
      probe: probeVersion,
      signal: controller.signal,
      intervalMs: POLL_INTERVAL_MS,
    }).then(onBack, (reason: unknown) => {
      // Unmounting aborts too; only the deadline gives up.
      if (reason === GAVE_UP) setGaveUp(true);
    });
    return () => {
      clearTimeout(deadline);
      controller.abort();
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
