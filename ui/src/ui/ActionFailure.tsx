import { ActionError, type ActionErrorValue } from '@mustardseednetworks/ui-shared/ActionError';
import { useTranslation } from 'react-i18next';

interface ActionFailureProps {
  /** From `useActionFailure`; null renders nothing. */
  error: ActionErrorValue | null;
  /** Retry the action that failed, when running it again is safe. */
  onRetry?: () => void;
  /** Names this failure among the others on the page (`start-error`). */
  'data-testid'?: string;
  className?: string;
}

/**
 * Why an action the operator just took failed, inline next to that action:
 * message, what to do, the request ID to find the daemon log line, and Retry
 * where it is offered. The shared `ActionError` with niac's labels.
 */
export function ActionFailure({ error, onRetry, className, ...rest }: ActionFailureProps) {
  const { t } = useTranslation('common');
  const common = {
    error,
    className,
    'data-testid': rest['data-testid'],
    hintLabel: t('actionError.hintLabel'),
    requestIdLabel: t('actionError.requestId'),
    copyLabel: t('actionError.copy'),
    copiedLabel: t('actionError.copied'),
    copyFailedLabel: t('actionError.copyFailed'),
  };
  return onRetry ? (
    <ActionError {...common} onRetry={onRetry} retryLabel={t('actionError.retry')} />
  ) : (
    <ActionError {...common} />
  );
}
