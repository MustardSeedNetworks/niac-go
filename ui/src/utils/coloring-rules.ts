import { COLOR_INPUT_FALLBACK } from '../theme/coloringRuleSwatches';
import { warnOnce } from './diagnostics';
import { safeGetItem, safeSetItem } from './storage';

// Versioned because the field vocabulary moved to Wireshark's names: rules
// saved under the old key use fields that no longer parse.
const STORAGE_KEY = 'niac-coloring-rules-v2';

/**
 * One colouring rule. Colours are CSS colour values: a default rule names a
 * theme token (`var(--color-packet-udp-bg)`) so it follows light and dark; a
 * colour the operator picks is a literal hex.
 */
export interface ColoringRule {
  id: string;
  name: string;
  filter: string;
  foreground: string;
  background: string;
  enabled: boolean;
}

function wiresharkRule(id: string, name: string, filter: string, token: string): ColoringRule {
  return {
    id: `rule-${id}`,
    name,
    filter,
    foreground: `var(--color-packet-${token}-fg)`,
    background: `var(--color-packet-${token}-bg)`,
    enabled: true,
  };
}

/**
 * Wireshark's default colouring rules (its colorfilters file), in its order
 * (first match wins), for every rule whose filter NIAC's dissector can
 * evaluate. Left out: Bad TCP and Checksum Errors (no TCP analysis or checksum
 * validation), HSRP/OSPF state changes, SCTP, DCERPC, System Event (protocols
 * not dissected) and IPv6 hop limit (no IPv6 prefix matching). Where a filter
 * names protocols NIAC does not dissect, those terms are dropped; filters that
 * use slices or bitwise AND are rewritten with the equivalent fields.
 */
const DEFAULT_RULES: ColoringRule[] = [
  wiresharkRule('stp-change', 'Spanning Tree Topology Change', 'stp.type == 0x80', 'stp-change'),
  wiresharkRule(
    'icmp-errors',
    'ICMP errors',
    'icmp.type in { 3..5, 11 } || icmpv6.type in { 1..4 }',
    'icmp-error',
  ),
  wiresharkRule('arp', 'ARP', 'arp', 'arp'),
  wiresharkRule('icmp', 'ICMP', 'icmp || icmpv6', 'icmp'),
  wiresharkRule('tcp-rst', 'TCP RST', 'tcp.flags.reset eq 1', 'tcp-rst'),
  wiresharkRule(
    'ttl',
    'IPv4 TTL low or unexpected',
    '(ip.dst != 224.0.0.0/4 && ip.ttl < 5) || (ip.dst == 224.0.0.0/24 && ip.dst != 224.0.0.251 && ip.ttl != 1)',
    'ttl',
  ),
  wiresharkRule('smb', 'SMB', 'smb || netbios', 'smb'),
  wiresharkRule('http', 'HTTP', 'http || tcp.port == 80', 'http'),
  wiresharkRule('routing', 'Routing', 'cdp', 'routing'),
  wiresharkRule(
    'tcp-synfin',
    'TCP SYN/FIN',
    'tcp.flags.syn == 1 || tcp.flags.fin == 1',
    'tcp-synfin',
  ),
  wiresharkRule('tcp', 'TCP', 'tcp', 'tcp'),
  wiresharkRule('udp', 'UDP', 'udp', 'udp'),
  wiresharkRule('broadcast', 'Broadcast', 'eth.dst.ig == 1', 'broadcast'),
];

/** Load coloring rules from localStorage or return defaults. */
export function loadColoringRules(): ColoringRule[] {
  const stored = safeGetItem(STORAGE_KEY);
  if (stored) {
    try {
      const parsed = JSON.parse(stored) as ColoringRule[];
      if (Array.isArray(parsed) && parsed.length > 0) {
        return parsed;
      }
    } catch (error) {
      // A corrupt entry is the same as none: fall through to the defaults.
      warnOnce('coloring-rules-parse', error);
    }
  }
  return getDefaultRules();
}

export function saveColoringRules(rules: ColoringRule[]): void {
  safeSetItem(STORAGE_KEY, JSON.stringify(rules));
}

export function getDefaultRules(): ColoringRule[] {
  return DEFAULT_RULES.map((rule) => ({ ...rule }));
}

export function generateRuleId(): string {
  return `rule-${Date.now()}-${Math.random().toString(36).substring(2, 7)}`;
}

/**
 * The hex a colour input can show for a rule colour. `<input type="color">`
 * only takes #rrggbb, so a token is read back from the current theme.
 */
export function colorInputValue(color: string): string {
  const token = /^var\((--[\w-]+)\)$/.exec(color)?.[1];
  if (!token) return color;
  const resolved = getComputedStyle(document.documentElement).getPropertyValue(token).trim();
  return /^#[0-9a-fA-F]{6}$/.test(resolved) ? resolved : COLOR_INPUT_FALLBACK;
}
