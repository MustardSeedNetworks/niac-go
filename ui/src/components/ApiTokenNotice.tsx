import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { type ReactElement, useEffect, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { type ApiTokenStatus, fetchApiTokenStatus } from '../api/api-tokens';

/**
 * Shown to an administrator on every Settings tab while the daemon accepts fewer
 * API tokens than expected, so scripts fail: the token file does not load, or it
 * holds tokens in the format of earlier releases. A failed check shows nothing:
 * it is not what the operator opened Settings for.
 */
export function ApiTokenNotice(): ReactElement | null {
  const { t } = useTranslation('settings');
  const [status, setStatus] = useState<ApiTokenStatus | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchApiTokenStatus(controller.signal).then(setStatus, () => setStatus(null));
    return () => controller.abort();
  }, []);

  const components = { code: <code className="break-all" /> };
  if (status?.problem) {
    return (
      <Alert tone="error" data-testid="api-token-notice">
        <Trans
          i18nKey="apiTokens.unreadable"
          ns="settings"
          t={t}
          values={{ file: status.file, problem: status.problem }}
          components={components}
        />
      </Alert>
    );
  }
  if (!status?.notAccepted) return null;
  return (
    <Alert tone="warning" data-testid="api-token-notice">
      <Trans
        i18nKey="apiTokens.notAccepted"
        ns="settings"
        t={t}
        count={status.notAccepted}
        values={{ file: status.file }}
        components={components}
      />
    </Alert>
  );
}
