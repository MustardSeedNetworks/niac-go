import { request } from './requestCore';

/** What in the API token file does not work. */
export interface ApiTokenStatus {
  /** Why the file does not load; no token in it works. */
  problem?: string;
  /** The entries NIAC cannot use. */
  unusable?: string[];
  file?: string;
}

export const fetchApiTokenStatus = (signal: AbortSignal) =>
  request<ApiTokenStatus>('/api/v1/api-tokens', { signal });
