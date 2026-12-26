import {
  type ApiError as ActionErrorWire,
  apiErrorFromBody,
  toApiError,
} from '@mustardseednetworks/auth-ui/errors';
import { SessionUndecidedError } from '@mustardseednetworks/auth-ui/refresh';
import i18n from '../i18n';

export type { ActionErrorWire };

import { ApiError } from './errors';

/**
 * Normalises whatever a failed action threw into roots' one error shape,
 * for `ActionError`. The daemon answers with apierr's `{code, details[{field,
 * reason}]}`; `parseApiError` has already read it into an `ApiError`, and this
 * hands its fields to roots' `apiErrorFromBody` so the code, details and
 * request id are normalised in one place.
 *
 * Failures that never reached the daemon (no response, a timeout, a cancelled
 * request) carry no server text, so they are worded here, in the active
 * language.
 */
export function toActionError(err: unknown): ActionErrorWire {
  if (err instanceof ApiError) return fromApiError(err);
  if (err instanceof SessionUndecidedError) {
    return err.code === 'network' ? unreachable('network') : err;
  }
  if (isAbort(err)) {
    return { code: 'aborted', message: i18n.t('common:actionError.aborted') };
  }
  if (err instanceof TypeError) return unreachable('network');
  if (err instanceof Error && err.message !== '') {
    return { code: 'internal', message: err.message, hint: i18n.t('common:actionError.retryHint') };
  }
  const wire = toApiError(err);
  return wire.code === 'internal'
    ? {
        ...wire,
        message: i18n.t('common:actionError.internal'),
        hint: i18n.t('common:actionError.retryHint'),
      }
    : wire;
}

/** A cancelled request: fetch rejects with a DOMException, which is not always an `Error`. */
function isAbort(err: unknown): boolean {
  return typeof err === 'object' && err !== null && Reflect.get(err, 'name') === 'AbortError';
}

function unreachable(code: 'network' | 'unreachable'): ActionErrorWire {
  const message =
    code === 'network'
      ? i18n.t('common:actionError.network')
      : i18n.t('common:actionError.timeout');
  return { code, message, hint: i18n.t('common:actionError.unreachableHint') };
}

function fromApiError(err: ApiError): ActionErrorWire {
  if (err.code === 'NETWORK_ERROR') return unreachable('network');
  if (err.code === 'TIMEOUT_ERROR') return unreachable('unreachable');
  return apiErrorFromBody(err.status, {
    text: err.text,
    code: err.code,
    message: err.message,
    hint: err.hint,
    field: err.field,
    requestId: err.requestId,
    details: err.details.map((detail) => ({
      field: detail.field,
      reason: detail.line
        ? i18n.t('common:actionError.line', { line: detail.line, issue: detail.issue })
        : detail.issue,
    })),
  });
}
