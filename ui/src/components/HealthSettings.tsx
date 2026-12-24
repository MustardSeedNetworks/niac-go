import { Button } from '@mustardseednetworks/ui-shared/Button';
import { StatusPill } from '@mustardseednetworks/ui-shared/StatusPill';
import { type ReactElement, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../api/actionError';
import {
  downloadSupportBundle,
  fetchReadiness,
  type ReadinessResponse,
  saveFile,
} from '../api/maintenance';
import { useScope } from '../contexts/ScopeContext';
import { ActionFailure } from '../ui/ActionFailure';

/**
 * Settings > Daemon: the daemon's readiness checks, and the support bundle an
 * operator downloads when something is wrong. NIAC sends it nowhere. A daemon
 * with no scenario loaded is idle, not broken, so that check never reads as a
 * failure here.
 */
export function HealthSettings(): ReactElement {
  const { t } = useTranslation('settings');
  const { isAdmin, loading: scopeLoading, error: scopeError } = useScope();
  const [report, setReport] = useState<ReadinessResponse | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ActionErrorWire | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchReadiness(controller.signal)
      .then(setReport)
      .catch((err: unknown) => {
        if (!controller.signal.aborted) setError(toActionError(err));
      });
    return () => controller.abort();
  }, []);

  const download = async () => {
    setBusy(true);
    setError(null);
    try {
      saveFile(await downloadSupportBundle(), 'niac-support');
    } catch (err) {
      setError(toActionError(err));
    } finally {
      setBusy(false);
    }
  };

  const scenarioLoaded = report?.checks.config?.status === 'ok';
  const libraryOpen = report?.checks.library?.status === 'ok';
  return (
    <div className="stack-sm" data-testid="health-settings">
      {report && (
        <ul className="stack-sm text-sm">
          <li className="flex flex-wrap items-center gap-2" data-testid="health-library">
            <StatusPill
              tone={libraryOpen ? 'success' : 'error'}
              label={libraryOpen ? t('health.ok') : t('health.failed')}
            />
            <span>{libraryOpen ? t('health.library') : t('health.libraryFailed')}</span>
          </li>
          <li className="flex flex-wrap items-center gap-2" data-testid="health-config">
            <StatusPill
              tone={scenarioLoaded ? 'success' : 'unknown'}
              label={scenarioLoaded ? t('health.ok') : t('health.idle')}
            />
            <span>{scenarioLoaded ? t('health.scenario') : t('health.noScenario')}</span>
          </li>
        </ul>
      )}
      <p className="text-xs text-text-muted">{t('health.bundleWhat')}</p>
      {isAdmin ? (
        <div>
          <Button
            size="sm"
            variant="secondary"
            loading={busy}
            onClick={() => void download()}
            data-testid="support-bundle-download"
          >
            {t('health.bundleDownload')}
          </Button>
        </div>
      ) : (
        !scopeLoading && (
          <p className="text-xs text-text-muted" data-testid="support-bundle-admin-only">
            {scopeError ?? t('health.bundleAdminOnly')}
          </p>
        )
      )}
      <ActionFailure error={error} data-testid="health-error" />
    </div>
  );
}
