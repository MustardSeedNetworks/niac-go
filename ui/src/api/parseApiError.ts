import { warnOnce } from '../utils/diagnostics';
import { ApiError, type ApiErrorDetail } from './errors';

/**
 * Server error payloads are JSON in one of two shapes: the legacy
 * `{error: "config_read_failed", message, hint, details: [{field, issue}],
 * requestId}` and foundation's apierr `{code, message, hint, details:
 * [{field, reason}], requestId}`. Surface the message field as the throwable's
 * .message so callers don't end up rendering the raw JSON blob, copy the code
 * (or legacy error) field into ApiError.code so feature pages can branch on the
 * failure kind, and read a finding's `reason` as its `issue`.
 */
export function parseApiError(text: string, status: number, fallback = ''): ApiError {
  if (text) {
    try {
      const parsed = JSON.parse(text) as {
        code?: string;
        error?: string;
        message?: string;
        details?: unknown;
        requestId?: string;
        hint?: string;
      };
      const message = parsed.message || fallback || text;
      const code = parsed.code || parsed.error || 'API_ERROR';
      return new ApiError(
        message,
        status,
        code,
        findings(parsed.details),
        parsed.requestId,
        parsed.hint,
      );
    } catch (error) {
      // Body wasn't JSON — fall through to raw text.
      warnOnce('error-body-not-json', error);
    }
  }
  return new ApiError(text || fallback || 'Request failed', status);
}

/** The per-input findings of either shape, each as `issue`. */
function findings(details: unknown): ApiErrorDetail[] {
  if (!Array.isArray(details)) return [];
  return (details as (Partial<ApiErrorDetail> & { reason?: string })[]).flatMap(
    ({ reason, ...rest }) => {
      const issue = rest.issue ?? reason;
      return issue === undefined ? [] : [{ ...rest, issue }];
    },
  );
}
