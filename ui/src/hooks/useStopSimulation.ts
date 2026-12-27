import { useCallback } from 'react';
import { stopSimulation } from '../api/client';
import type { SimulationStatus } from '../api/types';
import { useEndSession } from './useEndSession';
import { useSimulationStatus } from './useSimulationStatus';

const sessionIdOf = (session: SimulationStatus) => session.sessionId;

/** useStopSimulation — useEndSession for stopping one running session. */
export function useStopSimulation(onStopped?: () => void) {
  const { refetch } = useSimulationStatus();
  const onEnded = useCallback(async () => {
    onStopped?.();
    await refetch();
  }, [onStopped, refetch]);
  return useEndSession({
    idOf: sessionIdOf,
    end: stopSimulation,
    refusal: 'stop_unsaved',
    onEnded,
  });
}
