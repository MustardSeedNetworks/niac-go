import {
  apiErrorFromBody,
  type ApiErrorDetail as WireDetail,
} from '@mustardseednetworks/auth-ui/errors';
import { warnOnce } from '../utils/diagnostics';
import { ApiError, type ApiErrorDetail } from './errors';
import { inPageLanguage } from './refusalText';

/**
 * Server error payloads are roots apierr bodies: `{code, message, hint,
 * field, details: [{field, reason}], requestId}` (ADR 0006). auth-ui's
 * `apiErrorFromBody` normalises them; this keeps the message as the
 * throwable's .message so callers don't render the raw JSON blob, and reads
 * each finding's source position. A body that is not JSON, or carries no
 * message, keeps its own text or the caller's fallback: auth-ui's stand-in
 * sentence is not translated. A refusal the page knows is worded in its
 * language.
 */
export function parseApiError(text: string, status: number, fallback = ''): ApiError {
  let body: unknown;
  try {
    body = text ? JSON.parse(text) : undefined;
  } catch (error) {
    warnOnce('error-body-not-json', error);
  }
  if (typeof body === 'object' && body !== null && 'message' in body && body.message) {
    const wire = inPageLanguage(apiErrorFromBody(status, body));
    return new ApiError(
      wire.message,
      status,
      wire.code,
      findings(wire.details),
      wire.requestId,
      wire.hint,
      wire.field,
      wire.text,
    );
  }
  return new ApiError(text || fallback || 'Request failed', status);
}

/** An apierr finding's field carries its source position: "field (line 7, column 3)" or "line 7". */
const POSITION = /^(?:(.*) \()?line (\d+)(?:, column (\d+))?\)?$/;

/** The per-input findings, each as `issue`, with any source position as `line`/`column`. */
function findings(details: readonly WireDetail[] | undefined): ApiErrorDetail[] {
  if (details === undefined) return [];
  return details.flatMap(({ field, reason }) => {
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
