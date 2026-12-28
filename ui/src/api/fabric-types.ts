import type { ApiErrorText } from '@mustardseednetworks/auth-ui/errors';
import type { SimulationRequest } from './api-response-types';

export type AttachmentMode = 'direct' | 'access' | 'trunk';

/**
 * One approved physical binding: from the daemon's --attachment-policy flags,
 * its root-owned policy file, or an administrator's approval at start. A start
 * outside this set is refused with attachment_policy_denied, so the picker
 * offers these rather than free input.
 *
 * accessVlan carries the single approved VLAN in access mode; allowedVlans
 * carries the trunk's approved tag set. Direct mode carries neither.
 */
export interface AttachmentPolicy {
  interface: string;
  mode: AttachmentMode;
  accessVlan?: number;
  allowedVlans?: number[];
}

/** An approval request; replace lets it replace what it contradicts. */
export type AttachmentApproval = AttachmentPolicy & { replace?: boolean };

/**
 * An approval as the list reports it. fromFlag marks one from the daemon's
 * --attachment-policy flags, which only the daemon's command line changes.
 */
export type ApprovedAttachment = AttachmentPolicy & { fromFlag?: boolean };

/** Swap one approval for another on the same interface. */
export interface AttachmentChange {
  from: AttachmentPolicy;
  to: AttachmentPolicy;
}

export interface AttachmentApprovalResponse {
  policies: ApprovedAttachment[] | null;
  replaced: string[];
}

export interface AttachmentPoliciesResponse {
  policies: ApprovedAttachment[] | null;
}

/**
 * The attachments a prepared scenario declares. `routed` is false for a flat
 * scenario, which binds no attachment at all and so must not be asked for one.
 */
export interface SimulationAttachments {
  routed: boolean;
  attachments: string[] | null;
}

export type SimulationPreflightRequest = SimulationRequest & {
  attachment: string;
  attachmentMode: AttachmentMode;
};

export interface FabricBinding {
  attachment: string;
  interface: string;
  mode: 'direct' | 'access' | 'trunk';
  physicalVlan?: number;
  network: string;
  wireTagged: boolean;
}

export interface FabricNetwork {
  name: string;
  prefix: string;
  prefixV6?: string;
  virtualVlan?: number;
}

export interface FabricInterface {
  device: string;
  name: string;
  network: string;
  address: string;
  addressV6?: string;
}

export interface FabricRoute {
  device: string;
  destination: string;
  via: string;
  connected: boolean;
}

export interface FabricDhcpRelay {
  device: string;
  interface: string;
  address: string;
  server: string;
}

export interface FabricDhcpScope {
  device: string;
  network: string;
  start: string;
  end: string;
  router?: string;
  relay?: FabricDhcpRelay;
}

export interface AttachmentPort {
  device: string;
  interface: string;
  vlan?: number;
  network: string;
}

export interface AttachmentPin {
  mac: string;
  device: string;
  interface: string;
}

/**
 * A port-pool attachment with every free port resolved (internal/fabric). Each
 * port names its own device: a pool may span several switches.
 */
export interface CompiledAttachment {
  name: string;
  network: string;
  ports: AttachmentPort[] | null;
  pins?: AttachmentPin[];
}

export interface FabricDiagnostic {
  code: string;
  field: string;
  message: string;
  /** The operator's next step, when the daemon knows one. */
  hint?: string;
  /** Names `message`, for the page to word it. */
  text?: ApiErrorText;
}

/**
 * The daemon now seeds these collections so they marshal as `[]` (see
 * internal/fabric.NewTopology). They are still typed nullable because a Go nil
 * slice renders as `null`, and asserting non-null here is what let D6 ship: the
 * success branch did `topology.networks.length` and crashed the wizard on a
 * preflight that had *passed*. Keep the nullability so the compiler forces a
 * guard at every read, including against an older daemon.
 */
export interface SimulationPreflightReport {
  safe: boolean;
  topology: {
    binding: FabricBinding;
    networks: FabricNetwork[] | null;
    interfaces: FabricInterface[] | null;
    routes: FabricRoute[] | null;
    dhcpScopes: FabricDhcpScope[] | null;
    attachments: CompiledAttachment[] | null;
  };
  diagnostics: FabricDiagnostic[] | null;
  /** Host interference that does not block the start, each with its fix. */
  warnings?: FabricDiagnostic[];
}

export interface SimulationFabricStatus {
  topology: SimulationPreflightReport['topology'];
  forwarded: number;
  drops: number;
  /** Drops split by why each frame was dropped; absent while there are none. */
  dropReasons?: Record<string, number>;
  received: number;
  transmitted: number;
}

/**
 * One MAC seen sourcing traffic into a session (GET
 * /api/v1/sessions/{id}/clients). `device` and `interface` name the pool
 * port the client landed on; both are absent when the attachment names a
 * network rather than a pool, or when every pool port was already taken.
 * `vlan` is the wire tag the client's frames carried, absent when untagged.
 */
export interface ObservedClient {
  mac: string;
  ip?: string;
  device?: string;
  interface?: string;
  vlan?: number;
  firstSeen: string;
  lastSeen: string;
  expireAt: string;
  frames: number;
}
