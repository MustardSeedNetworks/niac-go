import { request } from './requestCore';

/** Whether the API token file loads. */
export interface ApiTokenStatus {
  /** Why the file does not load; no token in it works. */
  problem?: string;
  file?: string;
}

export const fetchApiTokenStatus = (signal: AbortSignal) =>
  request<ApiTokenStatus>('/api/v1/api-tokens', { signal });
