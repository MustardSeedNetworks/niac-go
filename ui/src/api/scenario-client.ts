import { deduplicatedGet, requestJson } from './requestCore';

export interface ScenarioSite {
  code: string;
  octet: number;
  location: string;
}

export interface ScenarioCounts {
  siteWanRouters: number;
  firewalls: number;
  coreSwitches: number;
  distributionSwitches: number;
  accessSwitches: number;
  serverSwitches: number;
  accessPointsPerAccess: number;
  workstationsPerAccess: number;
  wirelessControllers: number;
}

export interface ScenarioGenerateRequest {
  sites: ScenarioSite[];
  counts: ScenarioCounts;
  domain: string;
  snmpCommunity: string;
  attachmentName: string;
  endpointProfile?:
    | 'enterprise'
    | 'hospital'
    | 'warehouse'
    | 'manufacturing'
    | 'retail'
    | 'service-provider';
  /** How the access tier is organized. Absent means every access switch
   * dual-homes into the distribution pair; 'ring' closes them into one ring
   * that meets distribution at two points; 'collapsed-core' lands them on the
   * core with no distribution tier; 'chain' daisy-chains them off one uplink. */
  accessLayer?: 'ring' | 'collapsed-core' | 'chain';
  /** Interfaces the pack deliberately runs hot, replacing the generated band.
   * At or above 80% Link-Live raises an interface Warning, which is what makes
   * a guided demo have something to find. */
  congestion?: {
    device: string;
    interface: string;
    inUtilization: number;
    outUtilization: number;
  }[];
}

/** The frozen parity contract a pack pins: counts and digests only. */
export interface ScenarioParity {
  deviceCount: number;
  networkCount: number;
  linkCount: number;
  deviceNamesSha256: string;
  networksSha256: string;
  linksSha256: string;
  /** Digest of the ifTable truth a collector polls: speed, duplex, both
   * statuses and the utilization band. Pinned alongside the others so an edit
   * that moves an interface a consumer reads trips the contract. */
  interfacesSha256: string;
  /** Digest of every device's effective protocol config (DHCP, DNS, LLDP, CDP,
   * SNMP and the endpoint services), so a change to what a device answers on
   * the wire trips the contract even when names, links and interfaces hold. */
  protocolConfigSha256: string;
}

/**
 * What one consumer collector should find. An absent collector key means the
 * scenario authors nothing that collector reads, which is a different claim
 * from a count of zero.
 */
export interface ScenarioObservation {
  devices: number;
  rows?: number;
}

/**
 * A reading the scenario serves from its first poll, with no fault injected,
 * that a consumer's rule must report: the rule, the device, and the hrStorage
 * row it is about.
 */
export interface ScenarioBaselineCondition {
  rule: string;
  device: string;
  storageIndex: number;
  storageDescr: string;
}

/**
 * The generated scenario's full manifest. It carries the parity fields inline
 * plus the derived identity, interface truth, observations, timing, and
 * baseline conditions.
 */
export interface ScenarioManifest extends ScenarioParity {
  schemaVersion: number;
  identity: {
    requestSha256: string;
    domain: string;
    accessLayer?: string;
    endpointProfile?: string;
  };
  interfaces: {
    count: number;
    sha256: string;
    congested?: {
      device: string;
      interface: string;
      inUtilization: number;
      outUtilization: number;
    }[];
  };
  expectedObservations: Record<string, ScenarioObservation>;
  timing: {
    lldpIntervalSeconds?: number;
    cdpIntervalSeconds?: number;
    fdpIntervalSeconds?: number;
    neighborsStableAfterSeconds: number;
  };
  baselineConditions: ScenarioBaselineCondition[];
  /** Described, enabled ports that read down from the first poll. */
  downInterfaces: { device: string; interface: string }[];
  /** Devices a pack's own findings cut off, which answer nothing. */
  silentDevices: string[];
}

export interface ScenarioGenerateResponse {
  content: string;
  manifest: ScenarioManifest;
}

export interface ScenarioPack {
  id: string;
  version: string;
  manifestVersion: number;
  name: string;
  description: string;
  mapPurpose: 'presentation' | 'stress';
  request: ScenarioGenerateRequest;
  manifest: ScenarioParity;
}

export interface ScenarioDeviceProfile {
  role: string;
  deviceType: string;
  vendor: string;
  model: string;
  platform: string;
  software: string;
  sysObjectId: string;
  walkName?: string;
  interfaceCount?: number;
  supportedSnmpData?: string[];
  interfaces?: Array<{
    name: string;
    type: string;
    mtu?: number;
    speed?: number;
    adminStatus?: string;
    operStatus?: string;
  }>;
  source?: string;
}

/**
 * The fleet generator's starting point.
 *
 * Hospital rather than enterprise: it is the pack the wire test, the
 * Link-Live comparator work and the demo scenarios all use, so the default
 * lands a new author on the network the rest of the product is tuned around.
 */
export const defaultScenarioRequest = (): ScenarioGenerateRequest => ({
  sites: [
    { code: 'COS', octet: 240, location: 'Colorado Springs, CO' },
    { code: 'EVT', octet: 241, location: 'Everett, WA' },
    { code: 'EHV', octet: 242, location: 'Eindhoven, Netherlands' },
    { code: 'LON', octet: 243, location: 'London, UK' },
  ],
  counts: {
    siteWanRouters: 2,
    firewalls: 2,
    coreSwitches: 2,
    distributionSwitches: 4,
    accessSwitches: 16,
    serverSwitches: 2,
    accessPointsPerAccess: 2,
    workstationsPerAccess: 4,
    wirelessControllers: 2,
  },
  domain: 'demo.lab',
  snmpCommunity: 'NetAllyDemo',
  attachmentName: 'cyberscope',
  endpointProfile: 'hospital',
});

const validDomain = (domain: string) =>
  domain.length > 0 &&
  domain.length <= 237 &&
  domain.trim() === domain &&
  domain.split('.').every((label) => /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$/.test(label));

const utf8Length = (value: string) => new TextEncoder().encode(value).length;

// Per-site endpoint ceilings, mirroring internal/scenario's maxSiteAccessPoints
// and maxSiteWorkstations.
export const maxSiteAccessPoints = 154;
export const maxSiteWorkstations = 180;

export const isScenarioRequestValid = (request: ScenarioGenerateRequest) => {
  if (request.sites.length < 1 || request.sites.length > 4 || !validDomain(request.domain)) {
    return false;
  }
  if (!request.snmpCommunity.trim() || utf8Length(request.snmpCommunity) > 255) return false;
  if (!request.attachmentName.trim() || utf8Length(request.attachmentName) > 64) return false;
  if (
    request.endpointProfile !== undefined &&
    ![
      'enterprise',
      'hospital',
      'warehouse',
      'manufacturing',
      'retail',
      'service-provider',
    ].includes(request.endpointProfile)
  ) {
    return false;
  }

  const codes = new Set<string>();
  const octets = new Set<number>();
  for (const site of request.sites) {
    if (!/^[A-Z][A-Z0-9]{1,7}$/.test(site.code) || codes.has(site.code)) return false;
    if (
      !Number.isInteger(site.octet) ||
      site.octet < 1 ||
      site.octet > 253 ||
      octets.has(site.octet)
    ) {
      return false;
    }
    if (!site.location.trim() || utf8Length(site.location) > 128) return false;
    codes.add(site.code);
    octets.add(site.octet);
  }

  const counts = request.counts;
  if (!Object.values(counts).every(Number.isInteger)) return false;
  return (
    counts.siteWanRouters === counts.firewalls &&
    counts.siteWanRouters === counts.coreSwitches &&
    counts.siteWanRouters >= 1 &&
    counts.siteWanRouters <= 2 &&
    counts.distributionSwitches >= 2 &&
    counts.distributionSwitches <= 8 &&
    counts.distributionSwitches % 2 === 0 &&
    counts.accessSwitches >= 1 &&
    counts.accessSwitches <= 20 &&
    counts.serverSwitches >= 1 &&
    counts.serverSwitches <= 8 &&
    counts.accessPointsPerAccess >= 0 &&
    counts.accessPointsPerAccess <= 9 &&
    counts.workstationsPerAccess >= 0 &&
    // 33, not the platform's 48: every access switch reserves four ports as a
    // spare-port pool for the tester (AP-3), and internal/scenario derives the
    // same bound from sparePortFirst. A higher ceiling here would offer counts
    // the daemon then refuses.
    counts.workstationsPerAccess <= 33 &&
    counts.wirelessControllers >= 0 &&
    counts.wirelessControllers <= 8 &&
    counts.accessSwitches * counts.accessPointsPerAccess <= maxSiteAccessPoints &&
    counts.accessSwitches * counts.workstationsPerAccess <= maxSiteWorkstations
  );
};

export interface ScenarioProfiles {
  profiles: ScenarioDeviceProfile[];
  /** Files of captured profiles that this version of NIAC cannot use. */
  unread?: string[];
}

export const fetchScenarioProfiles = () =>
  deduplicatedGet<ScenarioProfiles>('/api/v1/scenario/profiles');

export const fetchScenarioPacks = () => deduplicatedGet<ScenarioPack[]>('/api/v1/scenario/packs');

export const generateScenario = (payload: ScenarioGenerateRequest) =>
  requestJson<ScenarioGenerateResponse>('/api/v1/scenario/generate', payload, {
    method: 'POST',
  });
