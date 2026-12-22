import { request } from './requestCore';

/** Tokens in the token file that the daemon does not accept, and which file. */
export interface ApiTokenStatus {
  notAccepted: number;
  file?: string;
}

export const fetchApiTokenStatus = (signal: AbortSignal) =>
  request<ApiTokenStatus>('/api/v1/api-tokens', { signal });
