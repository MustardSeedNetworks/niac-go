import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useCallback, useEffect, useRef, useState } from 'react';
import { toActionError } from '../api/actionError';
import { TimeoutError } from '../api/errors';
import { request } from '../api/requestCore';

export type ConnectionState = 'connected' | 'disconnected' | 'checking';

export interface ConnectionCheck {
  status: ConnectionState;
  /** Why the last check failed, for the Settings > Daemon panel; null while connected. */
  error: ActionErrorValue | null;
  /** Checks now instead of waiting for the next interval. */
  recheck: () => void;
}

const CHECK_INTERVAL_MS = 15_000;
const TIMEOUT_MS = 5_000;

export function useConnectionStatus(): ConnectionCheck {
  const [status, setStatus] = useState<ConnectionState>('checking');
  const [error, setError] = useState<ActionErrorValue | null>(null);
  const checkNow = useRef<() => void>(() => undefined);
  useEffect(() => {
    let disposed = false;
    let controller: AbortController;
    let timeout: ReturnType<typeof setTimeout>;
    const check = async () => {
      controller = new AbortController();
      let timedOut = false;
      timeout = setTimeout(() => {
        timedOut = true;
        controller.abort();
      }, TIMEOUT_MS);
      try {
        await request('/api/v1/version', { signal: controller.signal });
        if (disposed) return;
        setStatus('connected');
        setError(null);
      } catch (err) {
        if (disposed) return;
        setStatus('disconnected');
        setError(toActionError(timedOut ? new TimeoutError() : err));
      } finally {
        clearTimeout(timeout);
      }
    };
    checkNow.current = () => void check();
    void check();
    const interval = setInterval(check, CHECK_INTERVAL_MS);
    return () => {
      disposed = true;
      clearInterval(interval);
      clearTimeout(timeout);
      controller.abort();
    };
  }, []);
  const recheck = useCallback(() => checkNow.current(), []);
  return { status, error, recheck };
}
