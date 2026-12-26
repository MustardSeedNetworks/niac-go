import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Skeleton } from '@mustardseednetworks/ui-shared/Skeleton';
import { type ReactNode, useMemo, useState } from 'react';
import { Trans, useTranslation } from 'react-i18next';
import { updateAlerts } from '../api/client';
import { isApiError } from '../api/errors';
import type { AlertConfig, AlertPolicy } from '../api/types';
import { useAppState } from '../contexts/AppContext';
import { useEdits } from '../hooks/useEdits';
import { useAlertsResource } from '../hooks/usePageResources';
import { useResourceError } from '../hooks/useResourceError';
import { useToast } from '../hooks/useToast';
import { ActionButton } from '../ui/ActionButton';
import { P, SmallText } from '../ui/Typography';

/**
 * Alerts page — configure packet-threshold + webhook alerting for the
 * running daemon. Wires GET/PUT /api/v1/alerts. Updates take effect
 * immediately; no daemon restart required.
 */
export function AlertsPage() {
  const { t } = useTranslation('pages');
  // The error count only decorates the alert card's helper text, so a failed
  // stats poll is a toast rather than a blocked page -- but it is not nothing:
  // silently showing zero recent errors reads as "all clear".
  const { data: stats, error } = useAppState('stats');
  useResourceError(error, t('alerts.statsFailed'));
  const errorCount = stats?.stack.errors ?? 0;

  return (
    <div className="stack-xl">
      <AlertConfigCard recentErrors={errorCount} />
    </div>
  );
}

/** The policy as its fields show it, with the version they were filled from. */
interface PolicyFields {
  threshold: string;
  webhook: string;
  revision: string;
}

const policyFields = (policy: AlertPolicy | null): PolicyFields => ({
  threshold: policy?.packetsThreshold ? String(policy.packetsThreshold) : '',
  webhook: policy?.webhookUrl ?? '',
  revision: policy?.revision ?? '',
});

const samePolicy = (a: PolicyFields, b: PolicyFields) =>
  a.threshold === b.threshold && a.webhook === b.webhook && a.revision === b.revision;

/**
 * Alert Config Card - Configure alert thresholds and webhooks
 */
function AlertConfigCard({ recentErrors }: { recentErrors: number }) {
  const { t } = useTranslation('pages');
  const { data, loading, error, refetch } = useAlertsResource();
  const edits = useEdits(
    useMemo(() => policyFields(data), [data]),
    samePolicy,
  );
  const { threshold, webhook } = edits.value;
  const { dirty } = edits;
  const [saving, setSaving] = useState(false);
  // Success-only: save failures are surfaced as toasts, not a page banner.
  const [savedMessage, setSavedMessage] = useState<string | null>(null);
  const { showError } = useToast();

  const commit = async () => {
    if (!dirty || saving) {
      return;
    }
    setSaving(true);
    setSavedMessage(null);
    try {
      const payload: AlertConfig = {
        packetsThreshold: threshold ? Number(threshold) : 0,
        webhookUrl: webhook.trim(),
      };
      const policy = await updateAlerts(payload, edits.base.revision);
      edits.saved(edits.value, policyFields(policy));
      await refetch();
      setSavedMessage(t('alerts.page.saved'));
    } catch (err) {
      showError(err);
      // Reset then loads the policy that is in force, not the one that is gone.
      if (isApiError(err) && err.code === 'conflict') await refetch();
    } finally {
      setSaving(false);
    }
  };

  const reset = () => {
    edits.discard();
    setSavedMessage(null);
  };

  return (
    <Card title={t('alerts.alertPolicy')}>
      <div className="stack-lg">
        <P className="text-text-secondary">
          <Trans
            i18nKey="alerts.page.intro"
            ns="pages"
            components={{
              code: <code />,
              policy: <SecurityPolicyLink />,
            }}
          />
        </P>
        <SmallText className="text-text-muted">
          {t('alerts.recentErrors')} <strong className="text-text-secondary">{recentErrors}</strong>
        </SmallText>
        {loading && (
          <div role="status" aria-label={t('alerts.loadingAlerts')}>
            <Skeleton className="h-10 w-full" />
          </div>
        )}
        {error && <Alert tone="error">{t('alerts.loadError', { message: error.message })}</Alert>}
        {data && (
          <>
            <div className="grid gap-4 md:grid-cols-2">
              <FormField
                label={t('alerts.page.packetThresholdLabel')}
                hint={t('alerts.page.packetThresholdHelp')}
              >
                {(control) => (
                  <Input
                    {...control}
                    data-testid="alert-packet-threshold"
                    type="number"
                    min="0"
                    placeholder="100000"
                    value={threshold}
                    onChange={(event) => {
                      const next = event.target.value;
                      edits.change((fields) => ({ ...fields, threshold: next }));
                      setSavedMessage(null);
                    }}
                  />
                )}
              </FormField>
              <FormField
                label={t('alerts.page.webhookUrlLabel')}
                hint={t('alerts.page.webhookUrlHelp')}
              >
                {(control) => (
                  <Input
                    {...control}
                    data-testid="alert-webhook-url"
                    placeholder={
                      data.webhookSet && !data.webhookUrl
                        ? `https://${data.webhookHost}/…`
                        : 'https://hooks.example.com/niac'
                    }
                    value={webhook}
                    onChange={(event) => {
                      const next = event.target.value;
                      edits.change((fields) => ({ ...fields, webhook: next }));
                      setSavedMessage(null);
                    }}
                  />
                )}
              </FormField>
            </div>
            {savedMessage && (
              <Alert tone="success" data-testid="alert-saved">
                {savedMessage}
              </Alert>
            )}
            <div className="flex flex-wrap gap-2">
              <ActionButton
                action="edit"
                variant="primary"
                disabled={!dirty || saving}
                onClick={commit}
                data-testid="alert-save"
                title={t('alerts.page.saveHelp')}
              >
                {saving ? t('alerts.page.savingButton') : t('alerts.page.saveButton')}
              </ActionButton>
              <ActionButton
                variant="secondary"
                disabled={!dirty || saving}
                onClick={reset}
                data-testid="alert-reset"
                title={t('alerts.page.resetHelp')}
              >
                {t('alerts.page.resetButton')}
              </ActionButton>
            </div>
          </>
        )}
      </div>
    </Card>
  );
}

// Trans fills the link text from the locale string.
function SecurityPolicyLink({ children }: { children?: ReactNode }) {
  return (
    <a
      href="https://github.com/krisarmstrong/niac-go/blob/main/SECURITY.md"
      className="text-brand-accent underline"
    >
      {children}
    </a>
  );
}

export default AlertsPage;
