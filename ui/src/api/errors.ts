/**
 * API Error Types
 *
 * Provides typed error classes and type guards for consistent
 * error handling across the frontend application.
 *
 * FIX #177: Inconsistent error handling
 */

import type { ApiErrorText } from '@mustardseednetworks/auth-ui/errors';

/** Field-level detail attached to an API error response (see internal/api ErrorDetail). */
export interface ApiErrorDetail {
  /** Stable finding code, when the source defines one (fabric DiagnosticCode). */
  readonly code?: string;
  readonly field?: string;
  readonly issue: string;
  readonly value?: string;
  /** 1-based source line, when known (e.g. YAML parse errors). */
  readonly line?: number;
  /** 1-based source column, when known. */
  readonly column?: number;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  /** Structured per-field detail, when the server included one (e.g. an
   * invalid BPF filter's libpcap compile error). */
  readonly details: readonly ApiErrorDetail[];
  /** The X-Request-ID the daemon logged this failure under, when it sent one,
   * so a report can be matched to the daemon log line. */
  readonly requestId?: string;
  /** The operator's next step, when the daemon knows one. */
  readonly hint?: string;
  /** The input at fault, when the daemon named one (a form key or header). */
  readonly field?: string;
  /** What the message says, for wording it again in another language. */
  readonly text?: ApiErrorText;

  constructor(
    message: string,
    status: number,
    code = 'API_ERROR',
    details: ApiErrorDetail[] = [],
    requestId?: string,
    hint?: string,
    field?: string,
    text?: ApiErrorText,
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.details = details;
    this.requestId = requestId;
    this.hint = hint;
    this.field = field;
    this.text = text;
  }
}

export class NetworkError extends ApiError {
  constructor(message = 'Network error: Unable to reach the server') {
    super(message, 0, 'NETWORK_ERROR');
    this.name = 'NetworkError';
  }
}

export class TimeoutError extends ApiError {
  constructor(message = 'Request timeout') {
    super(message, 0, 'TIMEOUT_ERROR');
    this.name = 'TimeoutError';
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}
