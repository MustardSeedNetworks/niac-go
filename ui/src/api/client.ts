import { SIBLINGS_PATH } from '@mustardseednetworks/ui-shared/AppSwitcher';
import type { InterfaceFaultPayload } from './api-response-types';
import type {
  AttachmentApproval,
  AttachmentApprovalResponse,
  AttachmentChange,
  AttachmentPin,
  AttachmentPoliciesResponse,
  AttachmentPolicy,
  ObservedClient,
  SimulationAttachments,
} from './fabric-types';
import { deduplicatedGet, request, requestBlob, requestJson, requestText } from './requestCore';
import { requestJsonWithProgress } from './requestUpload';
import { requestWithStepUp } from './stepUp';
import type {
  AlertConfig,
  AlertPolicy,
  CloneDeviceRequest,
  ConfigDocument,
  ConfigSchema,
  ConfigUpdateRequest,
  CreateDeviceRequest,
  DebugLevelResponse,
  DeviceBatchDeleteRequest,
  DeviceBatchDeleteResponse,
  DeviceDetailResponse,
  DeviceInterface,
  DeviceListResponse,
  DeviceMutationResponse,
  DeviceSummary,
  ErrorInjectionInfo,
  HistoryRecord,
  InterfacesResponse,
  ModelDescriptor,
  NeighborRecord,
  PcapAnalysisResult,
  PcapUploadRequest,
  PcapUploadResponse,
  ReplayRequest,
  ReplayState,
  SegmentSummary,
  SessionSummary,
  SimulationPreflightReport,
  SimulationPreflightRequest,
  SimulationRequest,
  SimulationStatus,
  StackStatsResponse,
  StandaloneCaptureRequest,
  StandaloneCaptureStatus,
  SynthesizeWalkRequest,
  SynthesizeWalkResponse,
  TopologyGraph,
  UpdateDebugLevelRequest,
  UpdateDeviceRequest,
  VersionInfo,
  WalkAnalyzeResponse,
  WalkBatchValidationResponse,
  WalkValidationResponse,
} from './types';

/**
 * Thin API endpoint wrappers. Each function below is just a typed
 * shorthand for one path + method, leaving auth, CSRF, retry, case
 * conversion, and request deduplication to requestCore.ts.
 *
 * Functions are grouped by domain (stats / config / replay / alerts
 * / files / scenarios / etc.); call sites import directly from this file.
 */

// =====================================================================
// Stats, devices, history, neighbors, config
// =====================================================================

// Runtime reads name the session they mean. NIAC can run several scenarios at
// once, so "the current simulation" is ambiguous: without a session ID the
// answer depends on which scenario happens to be selected, and two tabs looking
// at different scenarios would silently read each other's state.
const sessionPath = (sessionId: string, resource: string) =>
  `/api/v1/sessions/${encodeURIComponent(sessionId)}/${resource}`;

export const fetchSessions = () => deduplicatedGet<SessionSummary[]>('/api/v1/sessions');
export const fetchStats = (sessionId: string) =>
  deduplicatedGet<StackStatsResponse>(sessionPath(sessionId, 'stats'));
export const fetchDevices = (sessionId: string) =>
  deduplicatedGet<DeviceSummary[]>(sessionPath(sessionId, 'devices'));
// ADR 0008: multi-VLAN segments grouping the same devices the devices resource
// reports flat. A flat (non-segmented) config still reports one untagged
// segment, so the shape is uniform.
export const fetchSegments = (sessionId: string) =>
  deduplicatedGet<SegmentSummary[]>(sessionPath(sessionId, 'segments'));
export const fetchHistory = () => deduplicatedGet<HistoryRecord[]>('/api/v1/history');
export const fetchHistoryPage = (before?: number) =>
  deduplicatedGet<HistoryRecord[]>(`/api/v1/history${before ? `?before=${before}` : ''}`);
export const fetchNeighbors = (sessionId: string) =>
  deduplicatedGet<NeighborRecord[]>(sessionPath(sessionId, 'neighbors'));
export const fetchSessionClients = (sessionId: string) =>
  deduplicatedGet<ObservedClient[]>(sessionPath(sessionId, 'clients'));
// Restarts the session on the new pin, so every unpinned client is placed afresh.
export const pinSessionClient = (sessionId: string, pin: AttachmentPin) =>
  requestJson<AttachmentPin>(sessionPath(sessionId, 'pins'), pin, { method: 'POST' });
export const fetchConfig = () => deduplicatedGet<ConfigDocument>('/api/v1/config');
export const updateConfig = (payload: ConfigUpdateRequest, revision: string) =>
  requestJson<ConfigDocument>('/api/v1/config', payload, {
    method: 'PUT',
    headers: { 'If-Match': `"${revision}"` },
  });

// =====================================================================
// PCAP replay
// =====================================================================

export const fetchReplayStatus = () => deduplicatedGet<ReplayState>('/api/v1/replay');
export const startReplay = (payload: ReplayRequest) =>
  requestJson<ReplayState>('/api/v1/replay', payload, { method: 'POST' });
export const stopReplay = () => request<ReplayState>('/api/v1/replay', { method: 'DELETE' });

// =====================================================================
// Fleet
// =====================================================================

export const fetchSiblings = () => deduplicatedGet<unknown>(SIBLINGS_PATH);

// =====================================================================
// Alerts
// =====================================================================

export const fetchAlerts = () => deduplicatedGet<AlertPolicy>('/api/v1/alerts');
export const updateAlerts = (payload: AlertConfig, revision: string) =>
  requestJson<AlertPolicy>('/api/v1/alerts', payload, {
    method: 'PUT',
    headers: { 'If-Match': `"${revision}"` },
  });

// =====================================================================
// Files + SNMP walks
// =====================================================================

export const validateWalk = (filename: string) =>
  requestJson<WalkValidationResponse>('/api/v1/walk/validate', { filename }, { method: 'POST' });
export const fixWalk = (filename: string) =>
  requestJson<WalkValidationResponse>('/api/v1/walk/fix', { filename }, { method: 'POST' });

/**
 * Validate every walk file referenced by the running config in one call.
 * Used by the "Validate all" control on the walk validator page so operators
 * don't have to check each device's walk file one at a time.
 */
export const validateAllWalks = () =>
  requestJson<WalkBatchValidationResponse>('/api/v1/walk/validate-all', {}, { method: 'POST' });

/**
 * Parse a walk file into device identity, interface inventory, and
 * LLDP/CDP neighbors. Same filename resolution as validate/fix: a
 * library-relative name ("cisco/c3900.walk") or a config-dir path.
 */
export const analyzeWalk = (filename: string) =>
  requestJson<WalkAnalyzeResponse>('/api/v1/walk/analyze', { filename }, { method: 'POST' });

// =====================================================================
// Config merge + import
// =====================================================================

/**
 * Merge two YAML configs with the same code as `niac config merge`. Every
 * section of both is kept; `replaced` lists the base entries whose content the
 * overlay replaced. Configs that do not combine are refused with a 409.
 */
export const mergeConfigs = (payload: { base: string; overlay: string }) =>
  requestJson<{
    merged: string;
    baseDevices: number;
    overlayDevices: number;
    mergedDevices: number;
    replaced: { section: string; name: string }[];
  }>('/api/v1/config/merge', payload, { method: 'POST' });

/**
 * Import a config in one of the supported formats and get back normalised
 * YAML. format="java-dsl" handles legacy `.cfg` files (equivalent to
 * `niac config export`); format="yaml" passes through with validation only.
 */
export const importConfig = (payload: { format: 'yaml' | 'java-dsl'; content: string }) =>
  requestJson<{ yaml: string; devices: number }>('/api/v1/config/import', payload, {
    method: 'POST',
  });

// =====================================================================
// Version, topology, error injection
// =====================================================================

export const fetchVersion = () => deduplicatedGet<VersionInfo>('/api/v1/version');
export const fetchTopology = (sessionId: string) =>
  deduplicatedGet<TopologyGraph>(sessionPath(sessionId, 'topology'));

// Server-side topology export. The daemon renders the running topology as
// Graphviz DOT or GraphML (for Graphviz / yEd / gephi interop) — richer than
// the client-side JSON snapshot. Returns the raw document text.
export const exportTopology = (format: 'dot' | 'graphml') =>
  requestText(`/api/v1/topology/export?format=${format}`);
// The live packet view holds the last 100 frames in the browser, truncated to
// 256 bytes each for the hex pane. This asks the daemon for what its own ring
// retains — whole frames, with the fabric decision as a pcapng packet comment —
// so what the inspector shows can reach Wireshark.
export const exportSessionCapture = (
  sessionId: string,
  options: { filter?: string; last?: number } = {},
) => {
  const query = new URLSearchParams();
  if (options.filter) query.set('filter', options.filter);
  if (options.last !== undefined) query.set('last', String(options.last));
  const suffix = query.size > 0 ? `?${query}` : '';

  return requestBlob(`${sessionPath(sessionId, 'capture/export')}${suffix}`);
};

/** NIAC's certificate for the browser's own OS to install: a macOS profile or a .crt. */
export const downloadCertificate = (format: 'macos' | 'crt') =>
  requestBlob(`/api/v1/certificate?format=${format}`);

export const fetchErrorTypes = () => deduplicatedGet<ErrorInjectionInfo>('/api/v1/errors');

// Content library endpoint wrappers (walks/pcaps listing, revert/sanitize,
// and the unified networks store — #548, #897 L4) live in
// library-client.ts, imported directly by call sites (Biome's
// noBarrelFile/noReExportAll bans re-exporting them from here).

/**
 * Baseline walk synthesis (#546 p2). GET the (vendor, model) catalog to
 * populate the device editor's "Synthesize baseline walk" picker; POST
 * generates a walk for the given device from the chosen profile, writes
 * it into the library, preserves any prior original, and attaches it to
 * the device's walk_file server-side. See
 * docs/design/2026-05-baseline-walk-synthesis.md for the full contract.
 */
export const fetchSynthesizeWalkModels = () =>
  deduplicatedGet<ModelDescriptor[]>('/api/v1/synthesize-walk/models');

export const synthesizeWalk = (hostname: string, payload: SynthesizeWalkRequest) =>
  requestJson<SynthesizeWalkResponse>(
    `/api/v1/devices/${encodeURIComponent(hostname)}/synthesize-walk`,
    payload,
    { method: 'POST' },
  );

/**
 * Per-device interface list (#897 p5f). Feeds the Error-Injection panel's
 * interface picker so it's a dropdown scoped to the selected device rather
 * than free text that silently no-ops on a typo.
 */
export const fetchDeviceInterfaces = (hostname: string) =>
  deduplicatedGet<DeviceInterface[]>(`/api/v1/devices/${encodeURIComponent(hostname)}/interfaces`);

/**
 * Per-type device editor schema (#546 part 1). The daemon serves a
 * small static table describing which sections of the device editor
 * apply to each device type; the editor hides the rest. Falls back
 * to the "unknown" schema (show everything) on the daemon side, so
 * an unknown type never breaks the form.
 */
export interface DeviceEditorSchema {
  type: string;
  label: string;
  visibleSections: string[];
}
export const fetchDeviceEditorSchema = (deviceType: string) =>
  deduplicatedGet<DeviceEditorSchema>(`/api/v1/device-schemas/${encodeURIComponent(deviceType)}`);
export const fetchDeviceEditorSchemas = () =>
  deduplicatedGet<DeviceEditorSchema[]>('/api/v1/device-schemas');

export const injectError = (
  payload: {
    device: string;
    interface: string;
    errorType: string;
  } & InterfaceFaultPayload,
) =>
  requestJson<{
    success: boolean;
    message: string;
    device: string;
    interface: string;
    errorType: string;
    value?: number;
    address?: string;
    prefixBits?: number;
  }>('/api/v1/errors', payload, { method: 'POST' });

/** Run one operation against a device now. Unlike a fault this arms nothing:
 * the device does the thing once and the effect shows up in what it reports. */
export const executeDeviceAction = (device: string, action: string) =>
  requestJson<{ device: string; action: string; status: string }>(
    '/api/v1/errors/actions',
    { device, action },
    { method: 'POST' },
  );

export const clearError = (device: string, iface: string, errorType: string) =>
  request<{
    success: boolean;
    message: string;
    device: string;
    interface: string;
    errorType: string;
  }>(
    `/api/v1/errors?device=${encodeURIComponent(device)}&interface=${encodeURIComponent(iface)}&errorType=${encodeURIComponent(errorType)}`,
    { method: 'DELETE' },
  );

export const clearAllErrors = () =>
  request<{ success: boolean; message: string }>('/api/v1/errors', {
    method: 'DELETE',
  });

// =====================================================================
// Interfaces, runtime + simulation lifecycle
// =====================================================================

export const fetchInterfaces = () => deduplicatedGet<InterfacesResponse>('/api/v1/interfaces');

// Fetch only usable interfaces (ethernet, WiFi, loopback)
export const fetchUsableInterfaces = () =>
  deduplicatedGet<InterfacesResponse>('/api/v1/interfaces?filter=usable');
export const fetchSimulationStatus = () => deduplicatedGet<SimulationStatus>('/api/v1/simulation');
export const fetchAttachmentPolicies = () =>
  deduplicatedGet<AttachmentPoliciesResponse>('/api/v1/attachment-policies');
/** Approve one interface binding for simulated traffic, confirmed with the administrator's password. */
export const approveAttachment = (approval: AttachmentApproval, password: string) =>
  requestWithStepUp<AttachmentApprovalResponse>(password, '/api/v1/attachment-policies', approval, {
    method: 'POST',
  });
/** Change one approval to another mode or other VLANs, confirmed with the password. */
export const changeAttachment = (change: AttachmentChange, password: string) =>
  requestWithStepUp<AttachmentApprovalResponse>(password, '/api/v1/attachment-policies', change, {
    method: 'PUT',
  });
/** Withdraw one approval, confirmed with the password. */
export const removeAttachment = (policy: AttachmentPolicy, password: string) =>
  requestWithStepUp<AttachmentApprovalResponse>(password, '/api/v1/attachment-policies', policy, {
    method: 'DELETE',
  });
// Reading, checking and starting a scenario compiles it, which for a
// 300-device pack on a busy host takes longer than an ordinary request's 30 s
// budget. The daemon gives these responses two minutes (slowResponseTimeout);
// the browser waits a little longer than that, so a slow answer is shown as an
// answer, never as an unreachable daemon (#3393).
const SCENARIO_REQUEST_TIMEOUT_MS = 150_000;

export const fetchSimulationAttachments = (payload: SimulationRequest) =>
  requestJson<SimulationAttachments>(
    '/api/v1/simulation/attachments',
    payload,
    { method: 'POST' },
    undefined,
    SCENARIO_REQUEST_TIMEOUT_MS,
  );
export const preflightSimulation = (payload: SimulationPreflightRequest) =>
  requestJson<SimulationPreflightReport>(
    '/api/v1/simulation/preflight',
    payload,
    { method: 'POST' },
    undefined,
    SCENARIO_REQUEST_TIMEOUT_MS,
  );
export const startSimulation = (payload: SimulationRequest) =>
  requestJson<SimulationStatus>(
    '/api/v1/simulation',
    payload,
    { method: 'POST' },
    undefined,
    SCENARIO_REQUEST_TIMEOUT_MS,
  );
/** Refused for a scenario that is saved nowhere, unless `discardUnsaved`. */
export const stopSimulation = (sessionId?: string, discardUnsaved = false) =>
  request<{ status: string }>(`/api/v1/simulation${endSessionQuery(sessionId, discardUnsaved)}`, {
    method: 'DELETE',
  });
/** Whether ending the session would delete the only copy of its scenario. */
export const fetchSimulationUnsaved = (sessionId?: string) => {
  const query = endSessionQuery(sessionId, false);
  return request<{ unsaved: boolean }>(`/api/v1/simulation/unsaved${query}`);
};

function endSessionQuery(sessionId: string | undefined, discardUnsaved: boolean): string {
  const query = new URLSearchParams();
  if (sessionId) query.set('sessionId', sessionId);
  if (discardUnsaved) query.set('discardUnsaved', 'true');
  return query.size > 0 ? `?${query.toString()}` : '';
}
// Drops a saved session that failed recovery (admin scope on the daemon).
// Refused for a scenario that is saved nowhere, unless `discardUnsaved`.
export const forgetSavedSession = (sessionId: string | undefined, discardUnsaved = false) =>
  request<{ status: string }>(
    `/api/v1/simulation/recovery${endSessionQuery(sessionId, discardUnsaved)}`,
    {
      method: 'DELETE',
    },
  );

// =====================================================================
// Standalone packet capture (PCAP Inspector "sniff without a sim" mode)
// =====================================================================

export const fetchCaptureStatus = () => deduplicatedGet<StandaloneCaptureStatus>('/api/v1/capture');
export const startStandaloneCapture = (payload: StandaloneCaptureRequest) =>
  requestJson<StandaloneCaptureStatus>('/api/v1/capture', payload, {
    method: 'POST',
  });
export const stopStandaloneCapture = () =>
  request<{ status: string }>('/api/v1/capture', {
    method: 'DELETE',
  });

// =====================================================================
// Global debug level
// =====================================================================

export const fetchDebugLevel = () => deduplicatedGet<DebugLevelResponse>('/api/v1/debug/level');

export const updateDebugLevel = (payload: UpdateDebugLevelRequest) =>
  requestJson<DebugLevelResponse>('/api/v1/debug/level', payload, { method: 'PUT' });

// =====================================================================
// PCAP analyser
// =====================================================================

export const uploadPcap = (payload: PcapUploadRequest) =>
  requestJson<PcapUploadResponse>('/api/v1/pcap/upload', payload, { method: 'POST' });

/**
 * uploadPcapWithProgress is uploadPcap's progress-reporting sibling — used
 * by the uploader UI so it can render a determinate progress bar while the
 * (potentially large, base64-inflated) capture is in flight.
 */
export const uploadPcapWithProgress = (
  payload: PcapUploadRequest,
  onProgress: (percent: number) => void,
  signal?: AbortSignal,
) =>
  requestJsonWithProgress<PcapUploadResponse>('/api/v1/pcap/upload', payload, onProgress, signal);

export const fetchPcapAnalysis = (analysisId: string) =>
  request<PcapAnalysisResult>(`/api/v1/pcap/${encodeURIComponent(analysisId)}`);

// =====================================================================
// Device configuration (CRUD on saved devices)
// =====================================================================

export const fetchConfigDevices = () =>
  deduplicatedGet<DeviceListResponse>('/api/v1/config/devices');

export const fetchConfigDevice = (hostname: string) =>
  request<DeviceDetailResponse>(`/api/v1/config/devices/${encodeURIComponent(hostname)}`);

/**
 * Create and update both send the authored YAML document, not the camelCase
 * projection.
 *
 * The editor used to POST the whole fetched `Device` back. That replayed
 * server-computed fields as if they were settable, and `DeviceUpdateRequest`
 * declares no `hostname` — which every fetched device carries — so with the
 * strict decoder every update of an existing device answered
 * `400 invalid_request` and named no field. Sending the document the daemon
 * itself serialized removes the whole class: there is one shape, and the
 * daemon parses it with the same loader it uses for a config file.
 */
export const createDevice = (hostname: string, rawYaml: string) =>
  requestJson<DeviceMutationResponse>(
    '/api/v1/config/devices',
    { hostname, rawYaml } satisfies CreateDeviceRequest,
    { method: 'POST' },
  );

export const updateDevice = (hostname: string, rawYaml: string, revision: string) =>
  requestJson<DeviceDetailResponse>(
    `/api/v1/config/devices/${encodeURIComponent(hostname)}`,
    { rawYaml } satisfies UpdateDeviceRequest,
    { method: 'PUT', headers: { 'If-Match': `"${revision}"` } },
  );

export const deleteDevice = (hostname: string) =>
  request<DeviceMutationResponse>(`/api/v1/config/devices/${encodeURIComponent(hostname)}`, {
    method: 'DELETE',
  });

export const deleteDevices = (hostnames: string[]) =>
  requestJson<DeviceBatchDeleteResponse>(
    '/api/v1/config/devices',
    { hostnames } satisfies DeviceBatchDeleteRequest,
    { method: 'DELETE' },
  );

export const cloneDevice = (hostname: string, payload: CloneDeviceRequest) =>
  requestJson<DeviceMutationResponse>(
    `/api/v1/config/devices/${encodeURIComponent(hostname)}/clone`,
    payload,
    { method: 'POST' },
  );

export const fetchConfigSchema = () => deduplicatedGet<ConfigSchema>('/api/v1/config/schema');
