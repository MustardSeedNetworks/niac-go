import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { type ReactElement, useEffect, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { type ApiTokenStatus, fetchApiTokenStatus } from '../api/api-tokens';

/**
 * Shown on every Settings tab while the API token file holds tokens in the
 * format of earlier releases. The daemon runs without them after an upgrade, so
 * the scripts that use them fail until an administrator converts them. A failed
 * check shows nothing: it is not what the operator opened Settings for.
 */
export function ApiTokenNotice(): ReactElement | null {
  const { t } = useTranslation('settings');
  const [status, setStatus] = useState<ApiTokenStatus | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetchApiTokenStatus(controller.signal).then(setStatus, () => setStatus(null));
    return () => controller.abort();
  }, []);

  if (!status?.notAccepted) return null;
  return (
    <Alert tone="warning" data-testid="api-token-notice">
      <Trans
        i18nKey="apiTokens.notAccepted"
        ns="settings"
        t={t}
        count={status.notAccepted}
        values={{ file: status.file }}
        components={{ code: <code className="break-all" /> }}
      />
    </Alert>
  );
}
