import { Card } from '@mustardseednetworks/ui-shared/Card';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type ActionErrorWire, toActionError } from '../../api/actionError';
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
import { useEdits } from '../../hooks/useEdits';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { H2, SmallText } from '../../ui/Typography';
import { ApproveInterfaceDialog } from './ApproveInterfaceDialog';
import {
  ALL_MODES,
  approvesBinding,
  bindingOptions,
  interfaceApprovals,
  onlyApprovalMissing,
} from './attachment-options';
import {
  ApprovalNotice,
  attachmentPickable,
  CheckOnlyButton,
  ConnectionOptions,
  PreflightReportView,
  StartError,
  StartProgress,
} from './PreflightParts';

/** How the session is put on the wire. */
interface Binding {
  mode: AttachmentMode;
  accessVlan: number;
  /** The session name somebody typed; until then it follows the VLAN. */
  typedSessionId: string | null;
}

const sameBinding = (a: Binding, b: Binding) =>
  a.mode === b.mode && a.accessVlan === b.accessVlan && a.typedSessionId === b.typedSessionId;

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
  quick: 'w-full sm:w-auto',
};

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
  // Until both answers are in, the binding fields would show defaults the
  // daemon may refuse -- the very guessing AP-0 removes. Wait instead.
  const resolving = policies === null || discovering;

  // The binding starts on the operator's first approval for this interface, so
  // the usual start needs no picking. Every mode stays offered: one the
  // interface is not approved for is approved at start.
  const firstApproval = useMemo<Binding>(() => {
    const mode = options.modes[0] ?? 'direct';
    return {
      mode,
      accessVlan: options.vlansByMode[mode][0] ?? ACCESS_VLAN_DEFAULT,
      typedSessionId: null,
    };
  }, [options]);
  const binding = useEdits(firstApproval, sameBinding);
  const { mode, accessVlan, typedSessionId } = binding.value;
  const sessionIdFor = (vlan: number) => typedSessionId ?? request.sessionId ?? `scenario-${vlan}`;
  const sessionId = sessionIdFor(accessVlan);
  const approvedVlans = options.vlansByMode[mode];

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
    binding.change((current) => ({ ...current, mode: next }));
    const [fallback] = options.vlansByMode[next];
    if (fallback !== undefined && !options.vlansByMode[next].includes(accessVlan)) {
      selectVlan(fallback);
    }
    invalidate();
  };

  const selectVlan = (vlan: number) => {
    binding.change((current) => ({ ...current, accessVlan: vlan }));
  };

  // Preflight one binding and remember it as startable when it is safe.
  // Resolves true only for the binding still current when the answer lands.
  const runPreflight = async (
    target: SimulationPreflightRequest,
  ): Promise<SimulationPreflightReport | null> => {
    const sequence = requestSequence.current + 1;
    requestSequence.current = sequence;
    setChecking(true);
    checkFailure.clear();
    try {
      const result = await preflightSimulation(target);
      if (requestSequence.current !== sequence) return null;
      setReport(result);
      setApprovedPayload(result.safe ? target : null);
      return result;
    } catch (err) {
      if (requestSequence.current !== sequence) return null;
      setReport(null);
      setApprovedPayload(null);
      checkFailure.fail(err);
      return null;
    } finally {
      if (requestSequence.current === sequence) setChecking(false);
    }
  };

  // A binding no policy approves is approved by an administrator as part of
  // starting on it; the daemon records it, so the next start just runs. On an
  // interface already approved another way, the approval replaces what the
  // new binding contradicts, so it is offered only once preflight shows the
  // approval is all that stands in the way.
  const currentApprovals = interfaceApprovals(policies ?? [], interfaceName);
  const needsApproval =
    !resolving && !approvesBinding(policies ?? [], interfaceName, mode, accessVlan);
  const [dialogKey, setDialogKey] = useState(0);
  const [approveOpen, setApproveOpen] = useState(false);
  const [approving, setApproving] = useState(false);
  const [approveError, setApproveError] = useState<ActionErrorWire | null>(null);

  const approveAndStart = async (policy: AttachmentPolicy, password: string) => {
    setApproving(true);
    setApproveError(null);
    try {
      const response = await approveAttachment(
        currentApprovals.length > 0 ? { ...policy, replace: true } : policy,
        password,
      );
      setPolicies(response.policies ?? []);
    } catch (err) {
      setApproveError(toActionError(err));
      return;
    } finally {
      setApproving(false);
    }
    setApproveOpen(false);
    const vlan = policy.mode === 'access' ? policy.accessVlan : policy.allowedVlans?.[0];
    binding.change((current) => ({ ...current, mode: policy.mode }));
    if (vlan !== undefined) selectVlan(vlan);
    const approved: SimulationPreflightRequest = {
      ...request,
      attachment,
      attachmentMode: policy.mode,
      ...(policy.mode === 'trunk' ? { sessionId: sessionIdFor(vlan ?? accessVlan) } : {}),
      ...(vlan !== undefined ? { accessVlan: vlan } : {}),
    };
    if ((await runPreflight(approved))?.safe) onStart(approved);
  };

  const openApproval = () => {
    setApproveError(null);
    setDialogKey((key) => key + 1);
    setApproveOpen(true);
  };

  // Start is the one action: it preflights the binding on screen and starts
  // when that passes. An interface no policy names asks an administrator first.
  const start = async () => {
    if (needsApproval && currentApprovals.length === 0) {
      openApproval();
      return;
    }
    if (approvedPayload) {
      onStart(approvedPayload);
      return;
    }
    const target = payload;
    const result = await runPreflight(target);
    if (result?.safe) onStart(target);
    else if (result && needsApproval && isAdmin && onlyApprovalMissing(result)) openApproval();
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
        <CheckOnlyButton
          onClick={() => void runPreflight(payload)}
          checking={checking}
          disabled={discovering || bindingInvalid}
        />
      </div>
      <StartProgress checking={checking && !approveOpen} starting={starting} />
      <StartError error={startError} />
    </>
  );

  // In the bar and the quick start the binding fields share a row, so they
  // do not push the configuration list a screen further down.
  const bindingFields = (
    <div className={layout === 'card' ? 'stack-lg' : 'grid gap-default sm:grid-cols-3'}>
      {/* A flat scenario binds no attachment, so there is nothing to pick. */}
      {!resolving && routed && attachmentPickable(layout, attachmentNames) && (
        <label htmlFor="preflight-attachment" className="grid gap-compact text-xs text-text-muted">
          {t('newSimWizard.preflight.attachmentLabel')}
          {attachmentNames === null ? (
            <Input
              id="preflight-attachment"
              data-testid="wizard-attachment-name"
              value={attachment}
              onChange={(event) => {
                setAttachment(event.target.value);
                invalidate();
              }}
            />
          ) : (
            <Select
              id="preflight-attachment"
              data-testid="wizard-attachment-name"
              value={attachment}
              onChange={(event) => {
                setAttachment(event.target.value);
                invalidate();
              }}
            >
              {attachmentNames.map((name) => (
                <option key={name} value={name}>
                  {name}
                </option>
              ))}
            </Select>
          )}
        </label>
      )}
      {!resolving && (
        <FormField label={t('newSimWizard.preflight.modeLabel')}>
          {(control) => (
            <Select
              {...control}
              data-testid="wizard-attachment-mode"
              value={mode}
              onChange={(event) => selectMode(event.target.value as AttachmentMode)}
            >
              {ALL_MODES.map((available) => (
                <option key={available} value={available}>
                  {modeLabel(available)}
                </option>
              ))}
            </Select>
          )}
        </FormField>
      )}
      {!resolving && mode === 'trunk' && (
        <FormField label={t('newSimWizard.preflight.sessionIdLabel')}>
          {(control) => (
            <Input
              {...control}
              data-testid="wizard-session-id"
              value={sessionId}
              onChange={(event) => {
                const next = event.target.value;
                binding.change((current) => ({ ...current, typedSessionId: next }));
                invalidate();
              }}
            />
          )}
        </FormField>
      )}
      {!resolving && (mode === 'access' || mode === 'trunk') && (
        <label htmlFor="preflight-vlan" className="grid gap-compact text-xs text-text-muted">
          {t('newSimWizard.preflight.vlanLabel')}
          <Input
            type="number"
            min={1}
            max={4094}
            id="preflight-vlan"
            list="preflight-approved-vlans"
            data-testid="wizard-access-vlan"
            value={Number.isNaN(accessVlan) ? '' : accessVlan}
            onChange={(event) => {
              selectVlan(event.target.valueAsNumber);
              invalidate();
            }}
          />
          <datalist id="preflight-approved-vlans">
            {approvedVlans.map((vlan) => (
              <option key={vlan} value={vlan} />
            ))}
          </datalist>
        </label>
      )}
    </div>
  );

  const body = (
    <div className="stack-lg">
      {quick ? (
        <div className="flex flex-wrap items-end gap-default">
          <ConnectionOptions needsApproval={!resolving && currentApprovals.length === 0}>
            {bindingFields}
          </ConnectionOptions>
          <div className="stack-xs">{actions}</div>
        </div>
      ) : layout === 'bar' ? (
        actions
      ) : (
        <div>
          <H2>{t('newSimWizard.preflight.title')}</H2>
          <SmallText>{t('newSimWizard.preflight.help')}</SmallText>
        </div>
      )}
      <ApprovalNotice
        needsApproval={needsApproval}
        isAdmin={isAdmin}
        interfaceName={interfaceName}
      />
      {resolving && (
        <SmallText data-testid="wizard-binding-loading">
          {t('newSimWizard.preflight.resolvingBinding')}
        </SmallText>
      )}
      {!quick && bindingFields}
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
      key={dialogKey}
      open={approveOpen}
      interfaceName={interfaceName}
      initialMode={mode}
      initialVlan={Number.isNaN(accessVlan) ? ACCESS_VLAN_DEFAULT : accessVlan}
      currentApprovals={currentApprovals}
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
