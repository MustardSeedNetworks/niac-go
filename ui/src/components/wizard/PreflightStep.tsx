import { type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../../api/actionError';
import {
  approveAttachment,
  fetchAttachmentPolicies,
  fetchSimulationAttachments,
  preflightSimulation,
} from '../../api/client';
import type {
  AttachmentMode,
  AttachmentPolicy,
  SimulationPreflightReport,
  SimulationPreflightRequest,
} from '../../api/fabric-types';
import type { SimulationRequest } from '../../api/types';
import { useScope } from '../../contexts/ScopeContext';
import { useActionFailure } from '../../hooks/useActionFailure';
import type { ActionErrorValue } from '../../shared/ActionError';
import { Card } from '../../shared/Card';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { H2, SmallText } from '../../ui/Typography';
import { ApproveInterfaceDialog } from './ApproveInterfaceDialog';
import { bindingOptions } from './attachment-options';

interface PreflightStepProps {
  request: SimulationRequest;
  onStart: (request: SimulationPreflightRequest) => void;
  starting?: boolean;
  /** Why the last Start was refused. It stays beside Start until the operator
   * changes the binding or starts again, rather than flashing past as a toast. */
  startError?: unknown;
  /** Called when the operator changes anything the refusal was about. */
  onBindingChange?: () => void;
  /** `bar` puts Start first and drops the card and heading, for the
   * Simulation page's sticky action bar; `card` is the wizard's step;
   * `quick` is the Dashboard's quick start: one large Start, and the binding
   * folded under "Connection options" because the defaults fit a tester
   * plugged straight in. */
  layout?: 'card' | 'bar' | 'quick';
}

const ACCESS_VLAN_DEFAULT = 200;

// The quick start's Start is the page's one big action; elsewhere it sits in a row.
const START_CLASS: Record<'card' | 'bar' | 'quick', string | undefined> = {
  card: undefined,
  bar: undefined,
  quick: 'w-full px-8 py-3 text-base sm:w-auto',
};

const inputClass =
  'rounded border border-surface-border bg-bg-elevated px-3 py-row text-sm text-text-primary';

export function PreflightStep({
  request,
  onStart,
  starting = false,
  startError,
  onBindingChange,
  layout = 'card',
}: PreflightStepProps) {
  const { t } = useTranslation('pages');
  const { isAdmin } = useScope();
  const [attachment, setAttachment] = useState('');
  const [mode, setMode] = useState<AttachmentMode>('access');
  const [accessVlan, setAccessVlan] = useState(ACCESS_VLAN_DEFAULT);
  const [sessionId, setSessionId] = useState(
    request.sessionId ?? `scenario-${ACCESS_VLAN_DEFAULT}`,
  );
  const [report, setReport] = useState<SimulationPreflightReport | null>(null);
  const [approvedPayload, setApprovedPayload] = useState<SimulationPreflightRequest | null>(null);
  // The server enumerates validation failures one per offending field (#1461);
  // ActionFailure lists them all, with the next step and the request ID. It
  // stays until the binding changes (`invalidate` clears it).
  const checkFailure = useActionFailure([]);
  const [checking, setChecking] = useState(false);
  const requestSequence = useRef(0);

  // The binding was three guesses before AP-0: a free-text attachment
  // defaulting to `tester` that no generated pack answers to, plus a mode and a
  // VLAN the operator's policies were never asked about. Both halves are read
  // from the daemon here instead.
  const [policies, setPolicies] = useState<AttachmentPolicy[] | null>(null);
  const [attachmentNames, setAttachmentNames] = useState<string[] | null>(null);
  const [routed, setRouted] = useState(true);
  const [discovering, setDiscovering] = useState(true);
  // Why the attachment lookup failed, shown so the operator is not left with a
  // disabled button and no reason.
  const [discoveryFailure, setDiscoveryFailure] = useState<{ cause: unknown } | null>(null);

  const discoveryError = useMemo(
    () => (discoveryFailure ? toActionError(discoveryFailure.cause) : null),
    [discoveryFailure],
  );

  const { interface: interfaceName, configData, configPath, scenarioName } = request;

  useEffect(() => {
    let current = true;
    fetchAttachmentPolicies()
      .then((response) => {
        if (current) setPolicies(response.policies ?? []);
      })
      .catch(() => {
        if (current) setPolicies([]);
      });
    return () => {
      current = false;
    };
  }, []);

  useEffect(() => {
    let current = true;
    setDiscovering(true);
    setDiscoveryFailure(null);
    fetchSimulationAttachments({ interface: interfaceName, configData, configPath, scenarioName })
      .then((response) => {
        if (!current) return;
        setRouted(response.routed);
        setAttachmentNames(response.attachments ?? []);
        setAttachment(response.attachments?.[0] ?? '');
      })
      .catch((err: unknown) => {
        // The configuration could not be read. Say why; the typed field below
        // keeps the screen usable meanwhile.
        if (!current) return;
        setAttachmentNames(null);
        setRouted(true);
        setDiscoveryFailure({ cause: err });
      })
      .finally(() => {
        if (current) setDiscovering(false);
      });
    return () => {
      current = false;
    };
  }, [interfaceName, configData, configPath, scenarioName]);

  const options = useMemo(
    () => bindingOptions(policies ?? [], interfaceName),
    [policies, interfaceName],
  );
  const approvedVlans = options.vlansByMode[mode];
  const hasPolicy = options.modes.length > 0;
  // Until both answers are in, the binding fields would show defaults the
  // daemon may refuse -- the very guessing AP-0 removes. Wait instead.
  const resolving = policies === null || discovering;

  // Snap the binding onto the operator's approvals as soon as they arrive, so
  // the fields never sit on a combination the daemon would refuse.
  useEffect(() => {
    const [fallback] = options.modes;
    if (fallback === undefined) return;
    setMode((current) => (options.modes.includes(current) ? current : fallback));
  }, [options]);

  useEffect(() => {
    const [fallback] = approvedVlans;
    if (fallback === undefined) return;
    setAccessVlan((current) => (approvedVlans.includes(current) ? current : fallback));
  }, [approvedVlans]);

  // Each label is looked up by a literal key: the extraction gate reads t()
  // calls statically, and an interpolated key silently drops the string
  // from every catalog.
  const modeLabel = (available: AttachmentMode): string => {
    switch (available) {
      case 'access':
        return t('newSimWizard.preflight.accessMode');
      case 'trunk':
        return t('newSimWizard.preflight.trunkMode');
      case 'direct':
        return t('newSimWizard.preflight.directMode');
    }
  };

  const payload: SimulationPreflightRequest = {
    ...request,
    attachment,
    attachmentMode: mode,
    ...(mode === 'trunk' ? { sessionId } : {}),
    ...(mode === 'access' || mode === 'trunk' ? { accessVlan } : {}),
  };

  const invalidate = () => {
    requestSequence.current += 1;
    setReport(null);
    setApprovedPayload(null);
    checkFailure.clear();
    setChecking(false);
    onBindingChange?.();
  };

  const selectMode = (next: AttachmentMode) => {
    setMode(next);
    const [fallback] = options.vlansByMode[next];
    if (fallback !== undefined && !options.vlansByMode[next].includes(accessVlan)) {
      selectVlan(fallback, next);
    }
    invalidate();
  };

  const selectVlan = (vlan: number, forMode: AttachmentMode = mode) => {
    setAccessVlan(vlan);
    if (forMode === 'trunk') setSessionId(`scenario-${vlan}`);
  };

  // Preflight one binding and remember it as startable when it is safe.
  // Resolves true only for the binding still current when the answer lands.
  const runPreflight = async (target: SimulationPreflightRequest): Promise<boolean> => {
    const sequence = requestSequence.current + 1;
    requestSequence.current = sequence;
    setChecking(true);
    checkFailure.clear();
    try {
      const result = await preflightSimulation(target);
      if (requestSequence.current !== sequence) return false;
      setReport(result);
      setApprovedPayload(result.safe ? target : null);
      return result.safe;
    } catch (err) {
      if (requestSequence.current !== sequence) return false;
      setReport(null);
      setApprovedPayload(null);
      checkFailure.fail(err);
      return false;
    } finally {
      if (requestSequence.current === sequence) setChecking(false);
    }
  };

  const vlanIsApproved = approvedVlans.length > 0;

  // An interface no policy names is approved once, by an administrator, as
  // part of starting on it; the daemon records it, so the next start just runs.
  const needsApproval = !hasPolicy && !resolving;
  const [approveOpen, setApproveOpen] = useState(false);
  const [approving, setApproving] = useState(false);
  const [approveError, setApproveError] = useState<ActionErrorValue | null>(null);

  const approveAndStart = async (policy: AttachmentPolicy, password: string) => {
    setApproving(true);
    setApproveError(null);
    try {
      const response = await approveAttachment(policy, password);
      setPolicies(response.policies ?? []);
    } catch (err) {
      setApproveError(toActionError(err));
      return;
    } finally {
      setApproving(false);
    }
    setApproveOpen(false);
    const vlan = policy.mode === 'access' ? policy.accessVlan : policy.allowedVlans?.[0];
    setMode(policy.mode);
    if (vlan !== undefined) selectVlan(vlan, policy.mode);
    const approved: SimulationPreflightRequest = {
      ...request,
      attachment,
      attachmentMode: policy.mode,
      ...(policy.mode === 'trunk' ? { sessionId: `scenario-${vlan}` } : {}),
      ...(vlan !== undefined ? { accessVlan: vlan } : {}),
    };
    if (await runPreflight(approved)) onStart(approved);
  };

  // Start is the one action: it preflights the binding on screen and starts
  // when that passes. An interface no policy names asks an administrator first.
  const start = async () => {
    if (needsApproval) {
      setApproveError(null);
      setApproveOpen(true);
      return;
    }
    if (approvedPayload) {
      onStart(approvedPayload);
      return;
    }
    const target = payload;
    if (await runPreflight(target)) onStart(target);
  };

  const bindingInvalid =
    (routed && !attachment) ||
    (mode === 'trunk' && !/^[a-z0-9](?:[a-z0-9-]{0,38}[a-z0-9])?$/.test(sessionId)) ||
    ((mode === 'access' || mode === 'trunk') &&
      (!Number.isInteger(accessVlan) || accessVlan < 1 || accessVlan > 4094));

  const quick = layout === 'quick';
  const actions = (
    <>
      <div className="flex gap-default">
        <ActionButton
          variant="primary"
          action="start"
          data-testid="wizard-preflight-start"
          onClick={() => void start()}
          loading={starting || (checking && !approveOpen)}
          disabled={
            starting || checking || resolving || bindingInvalid || (needsApproval && !isAdmin)
          }
          className={START_CLASS[layout]}
        >
          {t('newSimWizard.preflight.startLabel')}
        </ActionButton>
        <ActionButton
          action="start"
          variant="ghost"
          data-testid="wizard-preflight-check"
          onClick={() => void runPreflight(payload)}
          loading={checking}
          disabled={discovering || bindingInvalid}
        >
          {t('newSimWizard.preflight.checkLabel')}
        </ActionButton>
      </div>
      <StartProgress checking={checking && !approveOpen} starting={starting} />
      {startError !== undefined && startError !== null && (
        <ActionFailure error={toActionError(startError)} data-testid="start-error" />
      )}
    </>
  );

  // In the bar and the quick start the binding fields share a row, so they
  // do not push the configuration list a screen further down.
  const bindingFields = (
    <div className={layout === 'card' ? 'stack-lg' : 'grid gap-default sm:grid-cols-3'}>
      {/* A flat scenario binds no attachment, so there is nothing to pick. */}
      {!resolving && routed && (
        <label htmlFor="preflight-attachment" className="grid gap-compact text-xs text-text-muted">
          {t('newSimWizard.preflight.attachmentLabel')}
          {attachmentNames === null ? (
            <input
              id="preflight-attachment"
              data-testid="wizard-attachment-name"
              value={attachment}
              onChange={(event) => {
                setAttachment(event.target.value);
                invalidate();
              }}
              className={inputClass}
            />
          ) : (
            <select
              id="preflight-attachment"
              data-testid="wizard-attachment-name"
              value={attachment}
              onChange={(event) => {
                setAttachment(event.target.value);
                invalidate();
              }}
              className={inputClass}
            >
              {attachmentNames.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </select>
          )}
        </label>
      )}
      {!resolving && (
        <label className="grid gap-compact text-xs text-text-muted">
          {t('newSimWizard.preflight.modeLabel')}
          <select
            data-testid="wizard-attachment-mode"
            value={mode}
            onChange={(event) => selectMode(event.target.value as AttachmentMode)}
            className={inputClass}
          >
            {(hasPolicy ? options.modes : (['access', 'trunk', 'direct'] as AttachmentMode[])).map(
              (available) => (
                <option key={available} value={available}>
                  {modeLabel(available)}
                </option>
              ),
            )}
          </select>
        </label>
      )}
      {!resolving && mode === 'trunk' && (
        <label className="grid gap-compact text-xs text-text-muted">
          {t('newSimWizard.preflight.sessionIdLabel')}
          <input
            data-testid="wizard-session-id"
            value={sessionId}
            onChange={(event) => {
              setSessionId(event.target.value);
              invalidate();
            }}
            className={inputClass}
          />
        </label>
      )}
      {!resolving && (mode === 'access' || mode === 'trunk') && (
        <label htmlFor="preflight-vlan" className="grid gap-compact text-xs text-text-muted">
          {vlanIsApproved
            ? t('newSimWizard.preflight.approvedVlanLabel')
            : t('newSimWizard.preflight.vlanLabel')}
          {vlanIsApproved ? (
            <select
              id="preflight-vlan"
              data-testid="wizard-access-vlan"
              value={accessVlan}
              onChange={(event) => {
                selectVlan(Number(event.target.value));
                invalidate();
              }}
              className={inputClass}
            >
              {approvedVlans.map((vlan) => (
                <option key={vlan} value={vlan}>
                  {vlan}
                </option>
              ))}
            </select>
          ) : (
            <input
              type="number"
              min={1}
              max={4094}
              id="preflight-vlan"
              data-testid="wizard-access-vlan"
              value={Number.isNaN(accessVlan) ? '' : accessVlan}
              onChange={(event) => {
                selectVlan(event.target.valueAsNumber);
                invalidate();
              }}
              className={inputClass}
            />
          )}
        </label>
      )}
    </div>
  );

  const body = (
    <div className="stack-lg">
      {layout !== 'card' ? (
        actions
      ) : (
        <div>
          <H2>{t('newSimWizard.preflight.title')}</H2>
          <SmallText>{t('newSimWizard.preflight.help')}</SmallText>
        </div>
      )}
      {needsApproval && isAdmin && (
        <SmallText className="text-status-warning" data-testid="wizard-no-policy-notice">
          {t('newSimWizard.preflight.noPolicyNotice', { interface: interfaceName })}
        </SmallText>
      )}
      {needsApproval && !isAdmin && (
        <SmallText
          className="text-status-warning-strong"
          data-testid="interface-needs-approval"
          role="status"
        >
          {t('newSimWizard.preflight.needsAdminApproval', { interface: interfaceName })}
        </SmallText>
      )}
      {resolving && (
        <SmallText data-testid="wizard-binding-loading">
          {t('newSimWizard.preflight.resolvingBinding')}
        </SmallText>
      )}
      <ConnectionOptions layout={layout} needsApproval={needsApproval}>
        {bindingFields}
      </ConnectionOptions>
      <ActionFailure error={discoveryError} data-testid="wizard-attachments-error" />
      <ActionFailure error={checkFailure.error} data-testid="wizard-preflight-error" />
      {/* The quick start goes straight to running on a pass, so only a
          refusal is news there. */}
      {report && <PreflightReportView report={report} showSafe={!quick} />}
      {layout === 'card' && actions}
    </div>
  );

  const dialog = (
    <ApproveInterfaceDialog
      open={approveOpen}
      interfaceName={interfaceName}
      approving={approving}
      error={approveError}
      onApprove={(policy, password) => void approveAndStart(policy, password)}
      onCancel={() => setApproveOpen(false)}
    />
  );

  return layout !== 'card' ? (
    <div data-testid={quick ? 'preflight-quick' : 'preflight-bar'}>
      {body}
      {dialog}
    </div>
  ) : (
    <Card>
      {body}
      {dialog}
    </Card>
  );
}

/**
 * What Start is doing while it works. Checking and starting a 300-device pack
 * takes seconds, and a button that only spins reads as stuck.
 */
function StartProgress({ checking, starting }: { checking: boolean; starting: boolean }) {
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
 * The binding fields, as the layout shows them. The quick start folds them
 * under "Connection options", and leaves them out for an interface that needs
 * approval, because the approval dialog asks for the binding.
 */
function ConnectionOptions({
  layout,
  needsApproval,
  children,
}: {
  layout: 'card' | 'bar' | 'quick';
  needsApproval: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation('pages');
  if (layout !== 'quick') return children;
  if (needsApproval) return null;
  return (
    <details data-testid="quick-connection-options">
      <summary className="cursor-pointer text-sm text-text-secondary">
        {t('newSimWizard.preflight.connectionOptions')}
      </summary>
      <div className="mt-heading">{children}</div>
    </details>
  );
}

/** What the last preflight found: the safe summary, or every diagnostic with its fix. */
function PreflightReportView({
  report,
  showSafe,
}: {
  report: SimulationPreflightReport;
  showSafe: boolean;
}) {
  const { t } = useTranslation('pages');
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
      {report && !report.safe && (
        <div
          className="rounded-lg border-2 border-status-error bg-status-error/15 pad-default"
          role="alert"
        >
          <p className="font-semibold text-status-error-strong">
            {t('newSimWizard.preflight.unsafeTitle')}
          </p>
          <ul className="mt-tight list-disc pl-5 text-sm text-status-error-strong">
            {(report.diagnostics ?? []).map((diagnostic) => (
              <li key={`${diagnostic.code}-${diagnostic.field}`}>
                <span data-testid="preflight-diagnostic">{diagnostic.message}</span>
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
