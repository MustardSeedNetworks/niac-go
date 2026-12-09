import { useCallback, useState } from 'react';
import { stopSimulation } from '../api/client';
import type { SimulationStatus } from '../api/types';
import { useActionFailure } from './useActionFailure';
import { useSimulationStatus } from './useSimulationStatus';

/**
 * useStopSimulation — the confirm-then-stop flow for one running session.
 * `request` opens the confirmation for a session, `confirm` stops it, and a
 * refusal stays in `failure` beside the Stop button until the session changes.
 */
export function useStopSimulation(onStopped?: () => void) {
  const { refetch } = useSimulationStatus();
  const [pending, setPending] = useState<SimulationStatus | null>(null);
  // The session being stopped ('' for the daemon's default), null when none.
  const [stoppingId, setStoppingId] = useState<string | null>(null);
  // The session Stop was last asked for. The refusal is about that session, so
  // it stays while the confirmation closes and goes when another is asked for.
  const [asked, setAsked] = useState<string | undefined>(undefined);
  const failure = useActionFailure([asked]);

  const request = useCallback((session: SimulationStatus) => {
    setAsked(session.sessionId);
    setPending(session);
  }, []);
  const cancel = useCallback(() => setPending(null), []);

  const confirm = useCallback(async () => {
    if (!pending) return;
    const target = pending;
    setPending(null);
    setStoppingId(target.sessionId ?? '');
    failure.clear();
    try {
      await stopSimulation(target.sessionId);
      onStopped?.();
      await refetch();
    } catch (err) {
      failure.fail(err);
    } finally {
      setStoppingId(null);
    }
  }, [pending, refetch, onStopped, failure.clear, failure.fail]);

  return { pending, request, cancel, confirm, stoppingId, stopping: stoppingId !== null, failure };
}
