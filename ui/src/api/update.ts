import { request, requestJson } from './requestCore';
import { NO_RETRY, requestWithStepUp } from './stepUp';

/**
 * The in-place update (ADR 0012). The daemon saves the update mode, looks for
 * a newer release unless the mode is off, and queues an install; a root-owned
 * trigger on the host verifies and installs it.
 */

/** off: no update request at all; check: look and show; automatic: also install daily. */
export type UpdateMode = 'off' | 'check' | 'automatic';

export interface UpdateSettings {
  mode: UpdateMode;
  /** "github", an https:// mirror, or an air-gapped directory; set on the host. */
  source: string;
}

export interface UpdateAvailability {
  checkedAt: string;
  running: string;
  latest?: string;
  available: boolean;
  /** The release notes page; absent for a mirror or a directory. */
  notesUrl?: string;
  /** Why the last check failed, when it did. */
  error?: string;
}

export type UpdateOutcome =
  | 'installed'
  | 'up_to_date'
  | 'rolled_back'
  | 'failed'
  | 'run_active'
  /** An administrator's rollback. */
  | 'reverted'
  /** An automatic run found only the release an administrator rolled back. */
  | 'held'
  /** Under way, or cut off: see UpdateState.cutShort. */
  | 'unsettled';

export interface UpdateAttempt {
  at: string;
  outcome: UpdateOutcome;
  from: string;
  to?: string;
  error?: string;
}

export interface UpdateState {
  settings: UpdateSettings;
  /** Null while the mode is off or before the first check. */
  availability: UpdateAvailability | null;
  /** Null until the update has run once. */
  lastAttempt: UpdateAttempt | null;
  /** The last attempt began and never ended, by a power failure say. */
  cutShort: boolean;
  requestPending: boolean;
  /** A simulation is running; an update waits for it to stop. */
  runActive: boolean;
}

const UPDATE_PATH = '/api/v1/update';

export const fetchUpdateState = () => request<UpdateState>(UPDATE_PATH);

export const saveUpdateMode = (mode: UpdateMode) =>
  requestJson<UpdateState>(`${UPDATE_PATH}/settings`, { mode }, { method: 'PUT' }, NO_RETRY);

export const checkForUpdate = () =>
  request<UpdateState>(`${UPDATE_PATH}/check`, { method: 'POST' }, NO_RETRY);

/** Queue the install, confirmed with the administrator's password (ADR 0010). */
export const installUpdate = (password: string) =>
  requestWithStepUp<UpdateState>(password, `${UPDATE_PATH}/install`, {}, { method: 'POST' });
