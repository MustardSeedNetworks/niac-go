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
export function useStopSimulation() {
  const { refetch } = useSimulationStatus();
  const [pending, setPending] = useState<SimulationStatus | null>(null);
  const [stoppingId, setStoppingId] = useState<string | null>(null);
  const failure = useActionFailure([pending?.sessionId]);

  const request = useCallback((session: SimulationStatus) => setPending(session), []);
  const cancel = useCallback(() => setPending(null), []);

  const confirm = useCallback(async () => {
    if (!pending) return;
    const target = pending;
    setPending(null);
    setStoppingId(target.sessionId ?? '');
    failure.clear();
    try {
      await stopSimulation(target.sessionId);
      await refetch();
    } catch (err) {
      failure.fail(err);
    } finally {
      setStoppingId(null);
    }
  }, [pending, refetch, failure.clear, failure.fail]);

  return { pending, request, cancel, confirm, stopping: stoppingId !== null, failure };
}
