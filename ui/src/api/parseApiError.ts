import { apiErrorFromBody } from '@mustardseednetworks/auth-ui/errors';
import { warnOnce } from '../utils/diagnostics';
import { ApiError } from './errors';
import { inPageLanguage } from './refusalText';

/**
 * Server error payloads are roots apierr bodies: `{code, message, hint,
 * field, details: [{field, reason, text}], requestId}` (ADR 0006). auth-ui's
 * `apiErrorFromBody` normalises them; this keeps the message as the
 * throwable's .message so callers don't render the raw JSON blob. A body that
 * is not JSON, or carries no message, keeps its own text or the caller's
 * fallback: auth-ui's stand-in sentence is not translated. A refusal the page
 * knows is worded in its language; its findings are worded where they are shown.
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
      wire.details,
      wire.requestId,
      wire.hint,
      wire.field,
      wire.text,
    );
  }
  return new ApiError(text || fallback || 'Request failed', status);
}
