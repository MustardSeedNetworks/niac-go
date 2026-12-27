import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../../api/actionError';
import type { FabricDiagnostic, SimulationPreflightReport } from '../../api/fabric-types';
import { findingsInPageLanguage } from '../../api/findingText';
import { useActionPermission } from '../../contexts/ScopeContext';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { HostWarnings } from '../../ui/HostWarnings';
import { SmallText } from '../../ui/Typography';

/**
 * Checks without starting. A token that may not start cannot check either, so
 * it sees only the disabled Start and its reason, not a second dead button.
 */
export function CheckOnlyButton({
  onClick,
  checking,
  disabled,
}: {
  onClick: () => void;
  checking: boolean;
  disabled: boolean;
}) {
  const { t } = useTranslation('pages');
  if (useActionPermission('start').disabled) return null;
  return (
    <ActionButton
      action="start"
      variant="ghost"
      data-testid="wizard-preflight-check"
      onClick={onClick}
      loading={checking}
      disabled={disabled}
    >
      {t('newSimWizard.preflight.checkLabel')}
    </ActionButton>
  );
}

/**
 * Why the last Start was refused. It stays beside Start until the operator
 * changes the binding or starts again, rather than flashing past as a toast.
 */
export function StartError({ error }: { error: unknown }) {
  if (error === undefined || error === null) return null;
  return <ActionFailure error={toActionError(error)} data-testid="start-error" />;
}

/**
 * What Start is doing while it works. Checking and starting a 300-device pack
 * takes seconds, and a button that only spins reads as stuck.
 */
export function StartProgress({ checking, starting }: { checking: boolean; starting: boolean }) {
  const { t } = useTranslation('pages');
  if (!checking && !starting) return null;
  return (
    <SmallText role="status" aria-live="polite" data-testid="start-progress">
      {starting
        ? t('newSimWizard.preflight.startingProgress')
        : t('newSimWizard.preflight.checkingProgress')}
    </SmallText>
  );
}

/**
 * Why Start will ask before it runs: an administrator approves the interface
 * once, as part of the start; anyone else is told who can.
 */
export function ApprovalNotice({
  needsApproval,
  isAdmin,
  interfaceName,
}: {
  needsApproval: boolean;
  isAdmin: boolean;
  interfaceName: string;
}) {
  const { t } = useTranslation('pages');
  if (!needsApproval) return null;
  return isAdmin ? (
    <SmallText className="text-status-warning" data-testid="wizard-no-policy-notice">
      {t('newSimWizard.preflight.noPolicyNotice', { interface: interfaceName })}
    </SmallText>
  ) : (
    <SmallText
      className="text-status-warning-strong"
      data-testid="interface-needs-approval"
      role="status"
    >
      {t('newSimWizard.preflight.needsAdminApproval', { interface: interfaceName })}
    </SmallText>
  );
}

/**
 * The quick start's connection fields. An interface that needs approval gets
 * its binding in the approval dialog, so there is nothing to show until then.
 */
export function ConnectionOptions({
  needsApproval,
  children,
}: {
  needsApproval: boolean;
  children: ReactNode;
}) {
  return needsApproval ? null : <div data-testid="quick-connection-options">{children}</div>;
}

/**
 * Whether the attachment is worth a picker. The quick start leaves it out when
 * the scenario declares only one, which every shipped pack does.
 */
export function attachmentPickable(
  layout: 'card' | 'bar' | 'quick',
  names: string[] | null,
): boolean {
  return layout !== 'quick' || names === null || names.length > 1;
}

/** One line of what blocks the start. Without a fix of its own it names the setting at fault. */
function diagnosticLine({ field, message, hint, text }: FabricDiagnostic, language: string) {
  const [finding] = findingsInPageLanguage([{ reason: message, ...(text && { text }) }], language);
  const reason = finding?.reason ?? message;
  return hint || !field ? reason : `${field}: ${reason}`;
}

/** What the last preflight found: the safe summary, or every diagnostic with its fix. */
export function PreflightReportView({
  report,
  showSafe,
}: {
  report: SimulationPreflightReport;
  showSafe: boolean;
}) {
  const { t, i18n } = useTranslation('pages');
  return (
    <>
      {report?.safe && showSafe && (
        <div
          className="rounded-lg border border-status-success/40 bg-status-success/10 pad-sm"
          role="status"
        >
          <SmallText className="text-status-success-strong">
            {t('newSimWizard.preflight.safe', { count: report.topology.networks?.length ?? 0 })}
          </SmallText>
          <SmallText className="mt-tight block text-text-secondary">
            {t('newSimWizard.preflight.physicalVlanSummary', {
              vlan: report.topology.binding.physicalVlan ?? t('newSimWizard.preflight.untagged'),
            })}
          </SmallText>
        </div>
      )}
      <HostWarnings warnings={report?.warnings} data-testid="preflight-host-warnings" />
      {report && !report.safe && (
        <div
          className="rounded-lg border-2 border-status-error bg-status-error/15 pad"
          role="alert"
        >
          <p className="font-semibold text-status-error-strong">
            {t('newSimWizard.preflight.unsafeTitle')}
          </p>
          <ul className="mt-tight list-disc pl-5 text-sm text-status-error-strong">
            {(report.diagnostics ?? []).map((diagnostic) => (
              <li key={`${diagnostic.code}-${diagnostic.field}`}>
                <span data-testid="preflight-diagnostic">
                  {diagnosticLine(diagnostic, i18n.language)}
                </span>
                {diagnostic.hint && (
                  <span className="block text-text-primary" data-testid="preflight-diagnostic-hint">
                    {t('newSimWizard.preflight.diagnosticHint', { hint: diagnostic.hint })}
                  </span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </>
  );
}
