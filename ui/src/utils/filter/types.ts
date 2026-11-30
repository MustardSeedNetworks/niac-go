/** Token types produced by the lexer */
export type TokenType =
  | 'FIELD'
  | 'LITERAL'
  | 'OPERATOR'
  | 'LOGICAL'
  | 'NOT'
  | 'LPAREN'
  | 'RPAREN'
  | 'LBRACE'
  | 'RBRACE'
  | 'COMMA'
  | 'EOF';

export interface Token {
  type: TokenType;
  value: string;
  position: number;
}

export type ComparisonOperator = '==' | '!=' | '>' | '<' | '>=' | '<=' | 'contains' | 'matches';

/** A member of `field in {…}`: a single value or an inclusive numeric range. */
export type SetMember = { value: string } | { low: number; high: number };

export type ASTNode =
  | { type: 'FieldExists'; field: string }
  | {
      type: 'Comparison';
      field: string;
      operator: ComparisonOperator;
      value: string;
    }
  | { type: 'Membership'; field: string; members: SetMember[] }
  | { type: 'Logical'; operator: '&&' | '||'; left: ASTNode; right: ASTNode }
  | { type: 'Not'; operand: ASTNode };

/**
 * Protocol names, as the bare word that matches a packet carrying the layer.
 * Each is the `field` of a layer line the daemon's dissector emits.
 */
export const PROTOCOLS: Record<string, string> = {
  frame: 'Frame',
  null: 'Null/Loopback (BSD loopback)',
  sll: 'Linux cooked capture',
  raw: 'Raw packet data',
  eth: 'Ethernet',
  llc: 'Logical-Link Control',
  vlan: '802.1Q Virtual LAN',
  arp: 'Address Resolution Protocol',
  ip: 'Internet Protocol Version 4',
  ipv6: 'Internet Protocol Version 6',
  icmp: 'Internet Control Message Protocol',
  icmpv6: 'Internet Control Message Protocol v6',
  udp: 'User Datagram Protocol',
  tcp: 'Transmission Control Protocol',
  dns: 'Domain Name System',
  snmp: 'Simple Network Management Protocol',
  lldp: 'Link Layer Discovery Protocol',
  cdp: 'Cisco Discovery Protocol',
  stp: 'Spanning Tree Protocol',
  data: 'Data',
};

/**
 * Protocols the daemon names in the Protocol column by well-known port but
 * does not dissect. The bare name matches on that column, so `dhcp` and
 * `http` work as they do in Wireshark, without any of their fields.
 */
export const PORT_NAMED_PROTOCOLS = [
  'dhcp',
  'dhcpv6',
  'ftp',
  'ftp-data',
  'http',
  'https',
  'imap',
  'mdns',
  'netbios',
  'ntp',
  'pop3',
  'rdp',
  'smb',
  'smtp',
  'ssh',
  'syslog',
  'telnet',
] as const;

/**
 * Fields Wireshark defines but does not show as tree lines: each matches if
 * any of its targets does (`ip.addr == x` is `ip.src == x || ip.dst == x`).
 */
export const FIELD_ALIASES: Record<string, readonly string[]> = {
  'eth.addr': ['eth.src', 'eth.dst'],
  'ip.addr': ['ip.src', 'ip.dst'],
  'ipv6.addr': ['ipv6.src', 'ipv6.dst'],
  'tcp.port': ['tcp.srcport', 'tcp.dstport'],
  'udp.port': ['udp.srcport', 'udp.dstport'],
};

/**
 * Every display-filter field the dissector can emit, with Wireshark's name.
 * A name outside this list (and PROTOCOLS / FIELD_ALIASES) is an error, as it
 * is in Wireshark, rather than a filter that silently matches nothing.
 * filterRegistry.test.ts checks every field in the golden capture is listed.
 */
export const FILTER_FIELDS: Record<string, string> = {
  'frame.comment': 'Packet comment (NIAC fabric decision)',
  'frame.time': 'Arrival time',
  'frame.time_relative': 'Seconds since the first frame',
  'frame.number': 'Frame number',
  'frame.len': 'Frame length on the wire',
  'frame.cap_len': 'Captured length',
  'frame.protocols': 'Protocols in frame',
  'null.family': 'Loopback address family',
  'sll.pkttype': 'Packet type',
  'sll.hatype': 'Link-layer address type',
  'sll.halen': 'Link-layer address length',
  'sll.src.eth': 'Source MAC',
  'sll.src.other': 'Source link-layer address',
  'sll.unused': 'Unused address bytes',
  'sll.etype': 'Protocol',
  'sll.reserved': 'Reserved',
  'sll.ifindex': 'Interface index',
  'eth.addr': 'Source or destination MAC',
  'eth.dst': 'Destination MAC',
  'eth.src': 'Source MAC',
  'eth.type': 'EtherType',
  'eth.len': '802.3 length',
  'eth.ig': 'Group (multicast/broadcast) address bit',
  'eth.dst.ig': 'Destination group address bit',
  'llc.dsap': 'DSAP',
  'llc.ssap': 'SSAP',
  'llc.control': 'Control field',
  'llc.oui': 'SNAP organization code',
  'llc.pid': 'SNAP protocol ID',
  'llc.cisco_pid': 'SNAP protocol ID (Cisco)',
  'vlan.priority': 'Priority (PCP)',
  'vlan.dei': 'Drop eligible indicator',
  'vlan.id': 'VLAN ID',
  'vlan.etype': 'Inner EtherType',
  'vlan.len': 'Inner 802.3 length',
  'arp.hw.type': 'Hardware type',
  'arp.proto.type': 'Protocol type',
  'arp.hw.size': 'Hardware size',
  'arp.proto.size': 'Protocol size',
  'arp.opcode': 'Opcode (1 request, 2 reply)',
  'arp.src.hw_mac': 'Sender MAC address',
  'arp.src.proto_ipv4': 'Sender IP address',
  'arp.dst.hw_mac': 'Target MAC address',
  'arp.dst.proto_ipv4': 'Target IP address',
  'ip.addr': 'Source or destination IPv4 address',
  'ip.version': 'IP version',
  'ip.hdr_len': 'Header length',
  'ip.dsfield': 'Differentiated services field',
  'ip.len': 'Total length',
  'ip.id': 'Identification',
  'ip.flags': 'Flags',
  'ip.frag_offset': 'Fragment offset',
  'ip.ttl': 'Time to live',
  'ip.proto': 'Protocol number',
  'ip.checksum': 'Header checksum',
  'ip.src': 'Source address',
  'ip.dst': 'Destination address',
  'ip.options': 'Options',
  'ipv6.addr': 'Source or destination IPv6 address',
  'ipv6.version': 'IP version',
  'ipv6.tclass': 'Traffic class',
  'ipv6.flow': 'Flow label',
  'ipv6.plen': 'Payload length',
  'ipv6.nxt': 'Next header',
  'ipv6.hlim': 'Hop limit',
  'ipv6.src': 'Source address',
  'ipv6.dst': 'Destination address',
  'ipv6.hopopts': 'Hop-by-hop options header',
  'ipv6.routing': 'Routing header',
  'ipv6.fraghdr': 'Fragment header',
  'ipv6.dstopts': 'Destination options header',
  'icmp.type': 'Type',
  'icmp.code': 'Code',
  'icmp.checksum': 'Checksum',
  'icmp.ident': 'Identifier',
  'icmp.seq': 'Sequence number',
  'icmpv6.type': 'Type',
  'icmpv6.code': 'Code',
  'icmpv6.checksum': 'Checksum',
  'icmpv6.echo.identifier': 'Echo identifier',
  'icmpv6.echo.sequence_number': 'Echo sequence number',
  'udp.port': 'Source or destination port',
  'udp.srcport': 'Source port',
  'udp.dstport': 'Destination port',
  'udp.length': 'Length',
  'udp.checksum': 'Checksum',
  'tcp.port': 'Source or destination port',
  'tcp.srcport': 'Source port',
  'tcp.dstport': 'Destination port',
  'tcp.len': 'Segment length',
  'tcp.seq_raw': 'Sequence number (raw)',
  'tcp.ack_raw': 'Acknowledgment number (raw)',
  'tcp.hdr_len': 'Header length',
  'tcp.flags': 'Flags',
  'tcp.flags.urg': 'Urgent flag',
  'tcp.flags.ack': 'Acknowledgment flag',
  'tcp.flags.push': 'Push flag',
  'tcp.flags.reset': 'Reset flag',
  'tcp.flags.syn': 'Syn flag',
  'tcp.flags.fin': 'Fin flag',
  'tcp.window_size_value': 'Window',
  'tcp.checksum': 'Checksum',
  'tcp.urgent_pointer': 'Urgent pointer',
  'tcp.options': 'Options',
  'dns.id': 'Transaction ID',
  'dns.flags': 'Flags',
  'dns.count.queries': 'Questions',
  'dns.count.answers': 'Answer RRs',
  'dns.count.auth_rr': 'Authority RRs',
  'dns.count.add_rr': 'Additional RRs',
  'dns.qry.name': 'Query name',
  'dns.qry.type': 'Query type',
  'dns.qry.class': 'Query class',
  'dns.resp.name': 'Answer name',
  'dns.resp.type': 'Answer type',
  'dns.resp.class': 'Answer class',
  'dns.resp.ttl': 'Answer TTL',
  'dns.resp.len': 'Answer data length',
  'dns.a': 'IPv4 address',
  'dns.aaaa': 'IPv6 address',
  'dns.cname': 'Canonical name',
  'dns.ns': 'Name server',
  'dns.ptr.domain_name': 'Domain name',
  'snmp.version': 'Version (0 v1, 1 v2c, 3 v3)',
  'snmp.community': 'Community',
  'snmp.data': 'PDU type',
  'snmp.request_id': 'Request ID',
  'snmp.error_status': 'Error status',
  'snmp.error_index': 'Error index',
  'snmp.non_repeaters': 'Non-repeaters',
  'snmp.max_repetitions': 'Max repetitions',
  'snmp.enterprise': 'Enterprise (v1 trap)',
  'snmp.agent_addr': 'Agent address (v1 trap)',
  'snmp.generic_trap': 'Generic trap (v1)',
  'snmp.specific_trap': 'Specific trap (v1)',
  'snmp.time_stamp': 'Time stamp (v1 trap)',
  'snmp.name': 'Object name (OID)',
  'snmp.value.null': 'Null value',
  'snmp.value.int': 'Integer value',
  'snmp.value.octets': 'Octet string value',
  'snmp.value.oid': 'OID value',
  'snmp.value.ipv4': 'IP address value',
  'snmp.value.counter': 'Counter32 value',
  'snmp.value.g32': 'Gauge32 value',
  'snmp.value.timeticks': 'TimeTicks value',
  'snmp.value.counter64': 'Counter64 value',
  'snmp.value.unknown': 'Value of an unknown type',
  'snmp.noSuchObject': 'noSuchObject',
  'snmp.noSuchInstance': 'noSuchInstance',
  'snmp.endOfMibView': 'endOfMibView',
  'lldp.tlv.type': 'TLV type',
  'lldp.tlv.len': 'TLV length',
  'lldp.chassis.subtype': 'Chassis ID subtype',
  'lldp.chassis.id': 'Chassis ID',
  'lldp.chassis.id.mac': 'Chassis ID (MAC)',
  'lldp.port.subtype': 'Port ID subtype',
  'lldp.port.id': 'Port ID',
  'lldp.port.id.mac': 'Port ID (MAC)',
  'lldp.time_to_live': 'Time to live',
  'lldp.port.desc': 'Port description',
  'lldp.tlv.system.name': 'System name',
  'lldp.tlv.system.desc': 'System description',
  'lldp.tlv.system_cap': 'System capabilities',
  'lldp.tlv.enable_system_cap': 'Enabled capabilities',
  'lldp.mgn.addr.ip4': 'Management address (IPv4)',
  'lldp.mgn.addr.ip6': 'Management address (IPv6)',
  'lldp.orgtlv.oui': 'Organization OUI',
  'cdp.version': 'Version',
  'cdp.ttl': 'Hold time',
  'cdp.checksum': 'Checksum',
  'cdp.tlv.type': 'TLV type',
  'cdp.tlv.len': 'TLV length',
  'cdp.deviceid': 'Device ID',
  'cdp.portid': 'Port ID',
  'cdp.platform': 'Platform',
  'cdp.software_version': 'Software version',
  'cdp.capabilities': 'Capabilities',
  'cdp.native_vlan': 'Native VLAN',
  'cdp.duplex': 'Duplex',
  'cdp.vtp_management_domain': 'VTP management domain',
  'cdp.nrgyz.ip_address': 'Address',
  'stp.protocol': 'Protocol identifier',
  'stp.version': 'Version identifier',
  'stp.type': 'BPDU type',
  'stp.flags': 'BPDU flags',
  'stp.root.hw': 'Root bridge MAC',
  'stp.root.cost': 'Root path cost',
  'stp.bridge.hw': 'Bridge MAC',
  'stp.port': 'Port identifier',
  'stp.msg_age': 'Message age',
  'stp.max_age': 'Max age',
  'stp.hello': 'Hello time',
  'stp.forward': 'Forward delay',
  'stp.version_1_length': 'Version 1 length',
};

/** Whether a name is something a filter may mention. */
export function isKnownName(name: string): boolean {
  return (
    name in FILTER_FIELDS ||
    name in PROTOCOLS ||
    (PORT_NAMED_PROTOCOLS as readonly string[]).includes(name)
  );
}
