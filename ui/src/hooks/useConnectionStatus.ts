import type { ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import {
  type ConnectionProbe,
  type ConnectionState,
  useConnectionStatus as useSharedConnectionStatus,
} from '@mustardseednetworks/ui-shared/useConnectionStatus';
import { useMemo } from 'react';
import { toActionError } from '../api/actionError';
import { TimeoutError } from '../api/errors';
import { request } from '../api/requestCore';

export interface ConnectionCheck {
  status: ConnectionState;
  /** Why the last check failed, for the Settings > Daemon panel; null while connected. */
  error: ActionErrorValue | null;
  /** Checks now instead of waiting for the next interval. */
  recheck: () => void;
}

// Through niac's request path, so the check carries the session and gets the
// same refresh and retry handling as every other API call.
const probe: ConnectionProbe = async (signal) => {
  await request('/api/v1/version', { signal });
};

/** The shared check abandons a slow probe with a TimeoutError DOMException. */
function isTimeout(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'TimeoutError';
}

export function useConnectionStatus(): ConnectionCheck {
  const { status, error, recheck } = useSharedConnectionStatus(probe);
  const actionError = useMemo(
    () => (error === null ? null : toActionError(isTimeout(error) ? new TimeoutError() : error)),
    [error],
  );
  return { status, error: actionError, recheck };
}
