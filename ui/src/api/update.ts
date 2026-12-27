import type { HostShell } from '@mustardseednetworks/auth-ui/hoststep';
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
  /**
   * "github", an https:// mirror, or an air-gapped directory; set on the host. Anyone but
   * an administrator gets "own" for the last two.
   */
  source: string;
}

export interface UpdateAvailability {
  checkedAt: string;
  running: string;
  latest?: string;
  available: boolean;
  /** The release notes page; absent for a mirror or a directory. */
  notesUrl?: string;
  /** The last check failed. */
  failed: boolean;
  /** Why it did; for an administrator. */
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
  /** A rollback that could not run at once; it does not wait. */
  | 'rollback_refused'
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
  /** Why it was undone, or `in_use`: another copy had the data. Absent otherwise. */
  cause?: UndoneCause | 'in_use';
  /** The process of that other copy, when it is known; for an administrator, as is `error`. */
  process?: number;
  /** There was an error or a process, which this reader does not get. */
  detailsHidden?: boolean;
}

export type UndoneCause = 'start_limit' | 'start_silent' | 'cut_short' | 'no_room' | 'failed';

/** A newer release whose update failed on this host and was undone. */
export interface UndoneUpdate {
  version: string;
  at: string;
  cause: UndoneCause;
  /** Automatic updates leave it alone, until `until` or a newer release. False while the mode is off. */
  held: boolean;
  until?: string;
  /** For `no_room`: how many bytes have to be free before it is tried again. */
  room?: number;
}

export interface UpdateRollback {
  /** The release that comes back. */
  version: string;
  replacedBy: string;
  /** When the update ran; the data goes back to how it was then. */
  at: string;
}

export interface UpdateState {
  settings: UpdateSettings;
  /** Null while the mode is off or before the first check. */
  availability: UpdateAvailability | null;
  /** Null until the update has run once. */
  lastAttempt: UpdateAttempt | null;
  /** The last attempt began and never ended, by a power failure say. */
  cutShort: boolean;
  /** The last attempt has not ended, waits and goes on by itself; never with cutShort. */
  waiting: boolean;
  /** Null while nothing newer was undone. */
  undone: UndoneUpdate | null;
  requestPending: boolean;
  /** The pending request is to go back, not to install. */
  rollbackPending: boolean;
  /** The last update, while it can be taken back. */
  rollback: UpdateRollback | null;
  /** A simulation is running; an update waits for it to stop. */
  runActive: boolean;
  /** Why an install or a rollback would not be taken; null while the updater is ready. */
  updater: UpdaterDown | UpdaterUnavailable | null;
}

/** What anyone but an administrator gets for UpdaterDown. */
export interface UpdaterUnavailable {
  state: 'unavailable';
}

/** What starts the updater on the host (`name`) and does not work. */
export interface UpdaterDown {
  state: 'missing' | 'off' | 'failed';
  name: string;
  /** Switches it on, or starts it again; absent when it is missing. */
  fix?: string;
  /** Shows why it failed. */
  log?: string;
  shell?: HostShell;
}

const UPDATE_PATH = '/api/v1/update';

export const fetchUpdateState = () => request<UpdateState>(UPDATE_PATH);

export const saveUpdateMode = (mode: UpdateMode) =>
  requestJson<UpdateState>(`${UPDATE_PATH}/settings`, { mode }, { method: 'PUT' }, NO_RETRY);

export const checkForUpdate = () =>
  request<UpdateState>(`${UPDATE_PATH}/check`, { method: 'POST' }, NO_RETRY);

/** The last lines an undone release logged; only for an administrator's browser. */
export const fetchUndoneLog = async (): Promise<readonly string[]> =>
  (await request<{ lines: string[] }>(`${UPDATE_PATH}/undone/log`)).lines;

/** Queue the install, confirmed with the administrator's password (ADR 0010). */
export const installUpdate = (password: string) =>
  requestWithStepUp<UpdateState>(password, `${UPDATE_PATH}/install`, {}, { method: 'POST' });

/**
 * Queue going back to `version`, confirmed with the password too. NIAC refuses
 * it if that is no longer the version it kept.
 */
export const rollBackUpdate = (password: string, version: string) =>
  requestWithStepUp<UpdateState>(
    password,
    `${UPDATE_PATH}/rollback`,
    { version },
    { method: 'POST' },
  );
