import { useTranslation } from 'react-i18next';
import type { ApiErrorDetail } from '../api/errors';
import { SmallText } from './Typography';

interface ApiErrorMessageProps {
  message: string;
  /** Structured per-field detail the server sent, when it sent any. */
  details?: readonly ApiErrorDetail[];
  /** The operator's next step, when the server gave one. */
  hint?: string;
  /** The ID the daemon logged the failure under. */
  requestId?: string;
}

/**
 * Inline error text plus whatever the server said about *why* and what to do.
 *
 * The API enumerates its failures one per offending field — preflight
 * validation (#1461), walk capture (#1488) — and each inline surface used to
 * keep only `err.message` and throw the rest away, so the diagnosis travelled
 * the whole way over the wire and died at the last step (#1472, #1499). One
 * component so the next inline error surface renders the detail for free.
 */
export function ApiErrorMessage({ message, details = [], hint, requestId }: ApiErrorMessageProps) {
  const { t } = useTranslation('common');
  return (
    <div className="text-status-error" role="alert">
      <SmallText className="text-status-error" data-testid="api-error-message">
        {message}
      </SmallText>
      {details.length > 0 && (
        <ul className="mt-tight list-disc pl-5 text-sm text-status-error">
          {details.map((detail) => (
            <li key={`${detail.field ?? ''}-${detail.issue}`}>
              {detail.field ? `${detail.field}: ${detail.issue}` : detail.issue}
            </li>
          ))}
        </ul>
      )}
      {hint && (
        <SmallText className="mt-tight block text-text-primary" data-testid="api-error-hint">
          {t('apiError.hint', { hint })}
        </SmallText>
      )}
      {requestId && (
        <SmallText className="mt-tight block text-text-muted" data-testid="api-error-request-id">
          {t('apiError.requestId', { requestId })}
        </SmallText>
      )}
    </div>
  );
}
