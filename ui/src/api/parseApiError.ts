import { warnOnce } from '../utils/diagnostics';
import { ApiError, type ApiErrorDetail } from './errors';

/**
 * Server error payloads are foundation apierr bodies: `{code, message, hint,
 * field, details: [{field, reason}], requestId}` (ADR 0006). Surface the
 * message as the throwable's .message so callers don't end up rendering the
 * raw JSON blob, copy the code and field into ApiError so feature pages can
 * branch on the failure kind, and read a finding's `reason` as its `issue`.
 */
export function parseApiError(text: string, status: number, fallback = ''): ApiError {
  if (text) {
    try {
      const parsed = JSON.parse(text) as {
        code?: string;
        message?: string;
        details?: { field?: string; reason?: string }[];
        requestId?: string;
        hint?: string;
        field?: string;
      };
      const message = parsed.message || fallback || text;
      const code = parsed.code || 'API_ERROR';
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

/** The per-input findings, each as `issue`, with any source position as `line`/`column`. */
function findings(details: { field?: string; reason?: string }[] | undefined): ApiErrorDetail[] {
  if (!Array.isArray(details)) return [];
  return details.flatMap(({ field, reason }) => {
    if (reason === undefined) return [];
    const position = field?.match(POSITION);
    if (!position) return [field === undefined ? { issue: reason } : { field, issue: reason }];
    return [
      {
        ...(position[1] ? { field: position[1] } : {}),
        issue: reason,
        line: Number(position[2]),
        ...(position[3] ? { column: Number(position[3]) } : {}),
      },
    ];
  });
}
