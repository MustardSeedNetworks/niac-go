import { warnOnce } from '../utils/diagnostics';
import { ApiError, type ApiErrorDetail } from './errors';

/**
 * Server error payloads are JSON in one of two shapes: the legacy
 * `{error: "config_read_failed", message, hint, details: [{field, issue}],
 * requestId}` and foundation's apierr `{code, message, hint, field, details:
 * [{field, reason}], requestId}`. Surface the message field as the throwable's
 * .message so callers don't end up rendering the raw JSON blob, copy the code
 * (or legacy error) and field into ApiError so feature pages can branch on the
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
        field?: string;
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
        parsed.field,
      );
    } catch (error) {
      // Body wasn't JSON — fall through to raw text.
      warnOnce('error-body-not-json', error);
    }
  }
  return new ApiError(text || fallback || 'Request failed', status);
}

/** An apierr finding's field carries its source position: "field (line 7, column 3)" or "line 7". */
const POSITION = /^(?:(.*) \()?line (\d+)(?:, column (\d+))?\)?$/;

/** The per-input findings of either shape, each as `issue`, with any source position as `line`/`column`. */
function findings(details: unknown): ApiErrorDetail[] {
  if (!Array.isArray(details)) return [];
  return (details as (Partial<ApiErrorDetail> & { reason?: string })[]).flatMap(
    ({ reason, ...rest }) => {
      const issue = rest.issue ?? reason;
      if (issue === undefined) return [];
      const position = rest.line === undefined ? rest.field?.match(POSITION) : null;
      if (!position) return [{ ...rest, issue }];
      return [
        {
          ...rest,
          field: position[1] || undefined,
          issue,
          line: Number(position[2]),
          ...(position[3] ? { column: Number(position[3]) } : {}),
        },
      ];
    },
  );
}
