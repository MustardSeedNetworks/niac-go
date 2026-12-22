import { request } from './requestCore';

/** API tokens the daemon does not accept, and the file they are in. */
export interface ApiTokenStatus {
  /** Entries in the format of an earlier release. */
  notAccepted: number;
  /** Why the file does not load; no token in it works. */
  problem?: string;
  file?: string;
}

export const fetchApiTokenStatus = (signal: AbortSignal) =>
  request<ApiTokenStatus>('/api/v1/api-tokens', { signal });
