/**
 * i18n.parity.test.ts — locks en/es locale parity in CI with the fleet's gate
 * (ui-shared describeI18nParity): the same namespace files and key paths in
 * both languages, every declared namespace covered, and the do-not-translate
 * terms below kept verbatim in es. The files come from the locale directories,
 * never a hand list.
 *
 * Product/module names are excluded because they collide with common English
 * vocabulary.
 */

import { describeI18nParity } from '@mustardseednetworks/ui-shared/test/i18nParity';
import { namespaces } from './index';

const glob = {
  en: import.meta.glob('../../../internal/i18n/locales/en/*.json', {
    eager: true,
    import: 'default',
  }),
  es: import.meta.glob('../../../internal/i18n/locales/es/*.json', {
    eager: true,
    import: 'default',
  }),
};

/**
 * Standard terms that must NEVER be translated: acronyms, RFC numbers,
 * protocol names, metrics, units and NIAC's domain nouns.
 */
const DNT_TERMS = [
  // Standards
  'RFC 2544',
  'Y.1564',
  'Y.1731',
  'RFC 2889',
  'RFC 6349',
  'MEF',
  'TSN',
  // Protocols & acronyms
  'ARP',
  'DHCP',
  'DNS',
  'BGP',
  'OSPF',
  'SNMP',
  'VLAN',
  'WebSocket',
  'TCP',
  'UDP',
  'ICMP',
  'LLDP',
  'CDP',
  'TLS',
  'SSH',
  // Capture / replay formats & tooling kept verbatim
  'PCAP',
  'PCAPNG',
  'BPF',
  'JSON',
  'CSV',
  // Metrics, abbreviations, units
  'SNR',
  'FLR',
  'FDV',
  'CIR',
  'EIR',
  'Mbps',
  'Gbps',
  'pps',
  'dBm',
  'MTU',
  'MAC',
  'jitter',
  'throughput',
  'latency',
  // Domain nouns kept verbatim app-wide (the Library "Walks" section, the
  // "Walk Analyzer", device-editor "walk file"). es must not render these as
  // "recorrido". Both forms: singular "walk"/"Walk" and plural "walks"/"Walks".
  'walk',
  'Walks',
  // 802.1Q term of art. Most es strings already kept it verbatim ("puertos
  // trunk", "trunk/LAG", "trunk_ports"); two had drifted to "troncal", which
  // reads inconsistently beside the untranslated "VLAN" in the same controls.
  // Matching is case-insensitive, so this one entry covers "Trunk" too.
  'trunk',
];

describeI18nParity({
  reference: glob.en,
  translations: { es: glob.es },
  namespaces,
  doNotTranslate: DNT_TERMS,
});
