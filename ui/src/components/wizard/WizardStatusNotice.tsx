import { Card } from '@mustardseednetworks/ui-shared/Card';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../../api/errors';

export function WizardStatusNotice({ loading, error }: { loading: boolean; error: Error | null }) {
  const { t } = useTranslation('pages');
  const wrongMode = error instanceof ApiError && error.code === 'precondition';
  const unavailable = !error || (error instanceof ApiError && error.status === 0);
  return (
    <Card>
      <div>
        <div
          data-testid="wizard-status-notice"
          role={loading ? 'status' : 'alert'}
          className="stack"
        >
          <p>
            {loading
              ? t('newSimWizard.status.loading')
              : wrongMode
                ? t('newSimWizard.status.wrongMode')
                : unavailable
                  ? t('newSimWizard.status.unavailable')
                  : t('newSimWizard.status.failed')}
          </p>
          {wrongMode && <code>niac daemon</code>}
          {!loading && error && !wrongMode && <p>{error.message}</p>}
        </div>
      </div>
    </Card>
  );
}
