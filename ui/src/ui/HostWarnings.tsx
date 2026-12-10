import { useTranslation } from 'react-i18next';
import type { FabricDiagnostic } from '../api/fabric-types';

interface HostWarningsProps {
  /** The daemon's warnings; none renders nothing. */
  warnings: FabricDiagnostic[] | undefined;
  'data-testid'?: string;
}

/**
 * Something on the NIAC host that interferes with a session that still runs,
 * each with the daemon's fix. A warning never blocks a start, so it sits beside
 * the result rather than in the refusal.
 */
export function HostWarnings({ warnings, ...rest }: HostWarningsProps) {
  const { t } = useTranslation('common');
  if (!warnings?.length) {
    return null;
  }
  return (
    <div
      className="rounded-lg border border-status-warning/40 bg-status-warning/10 pad-sm"
      role="status"
      data-testid={rest['data-testid'] ?? 'host-warnings'}
    >
      <p className="text-sm font-semibold text-text-primary">{t('hostWarnings.title')}</p>
      <ul className="mt-tight list-disc pl-5 text-sm text-text-primary">
        {warnings.map((warning) => (
          <li key={`${warning.code}-${warning.field}`}>
            <span data-testid="host-warning">{warning.message}</span>
            {warning.hint && (
              <span className="block text-text-secondary" data-testid="host-warning-hint">
                {t('actionError.hintLabel')}: {warning.hint}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
