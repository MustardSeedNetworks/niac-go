/**
 * @fileoverview NIAC - Help Content for WebUI
 * @description Authoritative help content for the Network In A Can web UI.
 *              Includes device-type guides, protocol reference, CLI command help,
 *              glossary, keyboard shortcuts, and FAQ. Both technical and
 *              layman-friendly explanations are included.
 *
 *              Structure mirrors stem/ui/src/data/help-content.ts so that both
 *              projects share an analogous shape (HelpItem / Parameter / Metric /
 *              Example / Category). NIAC's "tests" are simulated protocols,
 *              device personas, and CLI subcommands rather than RFC test suites.
 *
 * @copyright 2026 Mustard Seed Networks. All rights reserved.
 * @license BUSL-1.1
 * @maintainer kris.armstrong@icloud.com
 */

// ---------------------------------------------------------------------------
// Core interfaces (parity with stem)
// ---------------------------------------------------------------------------

/**
 * A single help "item" — a simulated device persona, a protocol handler,
 * a CLI subcommand, or a feature.
 */
export interface HelpItem {
  id: string;
  name: string;
  /** Standard / namespace (e.g. "RFC 826", "IEEE 802.1AB", "niac CLI"). */
  standard: string;
  /** Category id — must match an entry in `categories`. */
  category: string;
  summary: string;
  techDesc: string;
  laymanDesc: string;
  whenToUse: string;
  whenNotToUse: string;
  parameters: Parameter[];
  /** YAML config keys for protocol / device items; empty for commands. */
  configFields: ConfigField[];
  /** Output metrics or counters relevant to this item. */
  metrics: Metric[];
  examples: Example[];
  tips: string[];
  seeAlso: string[];
}

export interface Parameter {
  name: string;
  flag: string;
  type: string;
  defaultValue: string;
  required: boolean;
  techDesc: string;
  laymanDesc: string;
  example: string;
}

export interface ConfigField {
  /** Dotted YAML path from the top of the config, e.g. `devices[].lldp.ttl`. */
  path: string;
  type: string;
  defaultValue: string;
  required: boolean;
  description: string;
  example: string;
}

export interface Metric {
  name: string;
  unit: string;
  goodRange: string;
  badMeaning: string;
}

export interface Example {
  desc: string;
  command: string;
  output?: string;
}

export interface Category {
  id: string;
  name: string;
  fullName: string;
  summary: string;
  description: string;
  /** List of HelpItem ids that belong to this category. */
  items: string[];
  whenToUse: string;
}

export interface Shortcut {
  keys: string[];
  description: string;
  category: 'navigation' | 'actions' | 'general';
}

export interface FAQEntry {
  id: string;
  question: string;
  answer: string;
  tags: string[];
}

export interface Feature {
  title: string;
  description: string;
  path: string;
  badge?: string;
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

export const categories: Record<string, Category> = {
  devices: {
    id: 'devices',
    name: 'Devices',
    fullName: 'Simulated Device Personas',
    summary: 'Pre-defined device archetypes NIAC can pretend to be on the wire.',
    description: `NIAC simulates network devices by responding to wire-level protocols
on a chosen interface. A device persona is a YAML block under \`devices:\` that
combines a MAC address, one or more IP addresses, and a set of enabled
protocol handlers (ARP, ICMP, LLDP, CDP, SNMP, HTTP, etc.). The persona's
\`type\` field selects sensible defaults — e.g. a router advertises router
capabilities in LLDP and CDP, a switch advertises bridge capabilities and runs
STP, an IoT host stays minimal.`,
    items: [
      'device-router',
      'device-switch',
      'device-firewall',
      'device-server',
      'device-workstation',
      'device-ap',
      'device-iot',
      'device-unknown',
    ],
    whenToUse:
      'Building a YAML config from scratch, deciding what each box on the simulated network should look like to a discovery tool.',
  },
  protocols: {
    id: 'protocols',
    name: 'Protocols',
    fullName: 'Wire-Protocol Implementations',
    summary: 'The protocols NIAC speaks for simulated devices.',
    description: `Each simulated device opts into a set of protocol handlers.
Layer 2 protocols (ARP, LLDP, CDP, EDP, FDP, STP) make the device discoverable
to neighbors. Layer 3 (ICMPv4, ICMPv6, IPv4, IPv6) make it reachable.
Application-layer handlers (DHCPv4, DHCPv6, DNS, HTTP, FTP, NetBIOS, SNMP,
iperf3) make it useful to a tool that's poking it. Most handlers share a common
shape: a YAML block keyed by the protocol name with \`enabled: true\` and
protocol-specific fields. DHCPv4 and DNS have no switch of their own: the block
turns them on.`,
    items: [
      'proto-arp',
      'proto-icmpv4',
      'proto-icmpv6',
      'proto-ipv4',
      'proto-ipv6',
      'proto-dhcpv4',
      'proto-dhcpv6',
      'proto-dns',
      'proto-lldp',
      'proto-cdp',
      'proto-edp',
      'proto-fdp',
      'proto-stp',
      'proto-snmpv1',
      'proto-snmpv2c',
      'proto-snmpv3',
      'proto-http',
      'proto-tcp',
      'proto-udp',
      'proto-iperf3',
      'proto-netbios',
      'proto-ftp',
    ],
    whenToUse:
      'Deciding which protocol to enable on a device, debugging why a discovery tool isn’t seeing the simulated box, or extending a config to cover a new vendor scenario.',
  },
  topology: {
    id: 'topology',
    name: 'Topology',
    fullName: 'Multi-Device Topology Features',
    summary: 'VLANs, trunks, port-channels, and the topology view.',
    description: `NIAC isn’t just one device per process — a single YAML
config can describe a small network of simulated devices that share a single
host interface. Topology features include VLAN tagging on a per-device basis,
trunk ports carrying multiple VLANs, port-channels, and a graph
visualization in the web UI that draws the links declared in \`trunk_ports\`.`,
    items: ['topo-vlan', 'topo-trunk', 'topo-portchannel', 'topo-graph'],
    whenToUse:
      'Modeling something more interesting than a single device — a simulated access switch with three downstream IoT devices, a multi-VLAN core router, etc.',
  },
  commands: {
    id: 'commands',
    name: 'Commands',
    fullName: 'NIAC CLI Subcommands',
    summary: 'Every command of NIAC.',
    description: `NIAC is a single program. \`niac init\`, \`niac config generate\` and
\`niac scenario\` create configs, \`niac validate\` checks them, and \`niac daemon\`
runs simulations. \`niac status\`, \`niac monitor\`, \`niac logs tail\`, \`niac dump\`,
\`niac neighbors\` and \`niac topology export\` read from a running daemon.
\`niac analyze-pcap\`, \`niac analyze-walk\` and \`niac sanitize\` work on files.`,
    items: [
      'cmd-daemon',
      'cmd-daemon-once',
      'cmd-init',
      'cmd-generate',
      'cmd-validate',
      'cmd-scenario',
      'cmd-status',
      'cmd-monitor',
      'cmd-logs',
      'cmd-dump',
      'cmd-neighbors',
      'cmd-analyze-pcap',
      'cmd-analyze-walk',
      'cmd-sanitize',
      'cmd-topology',
      'cmd-service',
      'cmd-man',
      'cmd-completion',
    ],
    whenToUse:
      'Figuring out what flag does what, building scripts around NIAC, integrating with CI.',
  },
  analysis: {
    id: 'analysis',
    name: 'Analysis',
    fullName: 'Capture & Walk Analysis',
    summary: 'Offline tools that turn pcaps and SNMP walks into NIAC configs.',
    description: `Two analysis pipelines short-circuit the usual write-YAML-from-scratch
loop: \`analyze-pcap\` reads a packet capture and emits protocol counters plus a
draft device list inferred from observed MACs and IPs, and \`analyze-walk\`
reads an SNMP walk file (snmpwalk output) and reconstructs interface
inventories, neighbor tables, and routing relationships from the OIDs it
finds. Both are read-only by default.`,
    items: ['analysis-pcap', 'analysis-walk', 'analysis-sanitize'],
    whenToUse:
      'You have a packet capture or SNMP walk of a real device and want NIAC to roughly mimic it.',
  },
  errors: {
    id: 'errors',
    name: 'Errors',
    fullName: 'Fault Injection',
    summary: 'Make a simulated device misbehave to test monitoring tooling.',
    description: `Fault injection lets you push a running simulated device into a
faulted state without restarting the daemon. The Web UI and the API
set per-interface FCS errors, packet discards, interface errors, or utilization.
The simulated SNMP agent advances the corresponding interface counters, so a
monitoring tool polling the device will see the fault.`,
    items: ['err-fcs', 'err-discards', 'err-iferrors', 'err-util'],
    whenToUse:
      'Validating that an NMS, SIEM, or alerting platform actually reacts to faults, without breaking real hardware.',
  },
} as const;

// ---------------------------------------------------------------------------
// Devices
// ---------------------------------------------------------------------------

const deviceItems: HelpItem[] = [
  {
    id: 'device-router',
    name: 'Router',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'Simulates an L3 router with full discovery and management protocols.',
    techDesc:
      'A router persona enables ARP, ICMPv4/v6, and LLDP (capabilities: bridge, router) by default. CDP (capabilities: Router, IGMP) runs once it is enabled, and SNMP once the device has a community or SNMPv3 users. Typical configs add multiple IPs to model multiple subnets and enable cold-start or link-state notifications.',
    laymanDesc:
      'The "router" type tells NIAC to act like a Cisco-style routing box — it shows up in LLDP and CDP as a router, answers pings on every configured IP, and responds to SNMP polls for the standard router OIDs.',
    whenToUse:
      'Validating routing protocol discovery, NMS device-type detection for routers, or testing tooling that special-cases L3 devices.',
    whenNotToUse:
      'You only need a thing that responds to ping. Use the `host` or `unknown` type instead — less protocol noise on the wire.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"router"',
        required: true,
        description: 'Selects the router persona and its discovery-protocol defaults.',
        example: 'type: router',
      },
      {
        path: 'devices[].ips',
        type: 'string[]',
        defaultValue: '[]',
        required: true,
        description: 'One or more IPv4 / IPv6 addresses the router answers on.',
        example: 'ips: ["10.0.0.1", "192.168.1.1"]',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Write a config with one router and one switch',
        command: 'niac scenario use basic-network router.yaml',
      },
      {
        desc: 'Run it on en0',
        command: 'sudo niac daemon --once en0 router.yaml --attachment-policy en0=direct',
      },
      {
        desc: 'Validate a router config before running it',
        command: 'niac validate router.yaml',
        output: '✓ Configuration is valid: router.yaml',
      },
    ],
    tips: [
      'Use a non-routable MAC OUI (00:1A:2B:…) to avoid colliding with anything real.',
      'Pair with `snmp_agent.traps.enabled: true` to drive trap-receiver testing.',
      'Add at least one IP per VLAN you want the router to "own".',
    ],
    seeAlso: ['device-switch', 'proto-snmpv2c', 'proto-lldp', 'topo-vlan'],
  },
  {
    id: 'device-switch',
    name: 'Switch',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'Simulates an L2/L3 switch with STP, VLAN tagging, and discovery.',
    techDesc:
      'A switch persona enables ARP, ICMP and LLDP (capabilities: bridge, router) by default. STP (with bridge priority and root election) and CDP run once they are enabled, and SNMP once the device has a community or SNMPv3 users. Trunk ports carry tagged VLANs and one untagged, native VLAN.',
    laymanDesc:
      'The "switch" type makes NIAC act like a managed L2 switch. It runs spanning-tree, tags VLAN traffic, advertises bridge capabilities to neighbors, and answers SNMP for switch-style OIDs (bridge MIB, RFC 2674, etc.).',
    whenToUse:
      'Testing topology discovery, STP-aware tools, switch-type detection in an NMS, or VLAN configurations.',
    whenNotToUse:
      'Validating routing behavior — the switch persona doesn’t do routing; use a router or pair both.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"switch"',
        required: true,
        description: 'Selects the switch persona.',
        example: 'type: switch',
      },
      {
        path: 'devices[].stp.bridge_priority',
        type: 'integer',
        defaultValue: '32768',
        required: false,
        description: 'STP bridge priority. Lower wins root election.',
        example: 'bridge_priority: 4096',
      },
      {
        path: 'devices[].trunk_ports[].native_vlan',
        type: 'integer',
        defaultValue: 'none',
        required: false,
        description: 'Untagged VLAN on a trunk port.',
        example: 'trunk_ports:\n  - interface: Gi0/1\n    vlans: [10, 20]\n    native_vlan: 1',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Write a config with one switch and one router',
        command: 'niac scenario use basic-network switch.yaml',
      },
      {
        desc: 'Run it on en0',
        command: 'sudo niac daemon --once en0 switch.yaml --attachment-policy en0=direct',
      },
      {
        desc: 'Make this switch the STP root',
        command: '# devices[].stp: {enabled: true, bridge_priority: 4096}',
      },
    ],
    tips: [
      'STP root election uses bridge priority then MAC address — mirror real-world tiebreakers.',
      'Set distinct OUIs per vendor when simulating a multi-vendor lab.',
    ],
    seeAlso: ['proto-stp', 'proto-lldp', 'proto-cdp', 'topo-vlan'],
  },
  {
    id: 'device-firewall',
    name: 'Firewall',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'A router-like persona with firewall-style SNMP and capabilities.',
    techDesc:
      'NIAC treats firewall as a specialization of router: same L2/L3 protocols, but SNMP sysDescr and LLDP system description default to firewall-vendor strings, and CDP/LLDP advertise host capability rather than router/bridge.',
    laymanDesc:
      'Use the "firewall" type when your tooling does string-matching on sysDescr or asks "is this device a firewall?" Otherwise it behaves like a normal L3 box.',
    whenToUse:
      'NMS detects firewalls via sysDescr regex, or you want a clearly-labeled firewall in the topology view.',
    whenNotToUse:
      'You’re testing actual firewall packet inspection — NIAC doesn’t filter; it just answers protocol queries.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"firewall"',
        required: true,
        description: 'Selects firewall persona.',
        example: 'type: firewall',
      },
      {
        path: 'devices[].snmp_agent.sysdescr',
        type: 'string',
        defaultValue: 'from the walk file',
        required: false,
        description:
          'SNMP sysDescr string. Match a real vendor string to drive NMS device-type detection.',
        example: 'snmp_agent:\n  community: public\n  sysdescr: "Palo Alto Networks PA-3220"',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Palo Alto-flavored firewall',
        command:
          '# devices[].snmp_agent: {community: public, sysdescr: "Palo Alto Networks PA-3220"}\n# devices[].lldp: {enabled: true, system_description: "Palo Alto Networks PA-3220"}',
      },
      {
        desc: 'Cisco ASA-flavored firewall',
        command:
          '# devices[].snmp_agent: {community: public, sysdescr: "Cisco Adaptive Security Appliance Software Version 9.16"}',
      },
    ],
    tips: [
      'Real firewalls rarely run CDP — leave it off, as it is by default.',
      'Set sysObjectID (1.3.6.1.2.1.1.2.0) to a vendor-appropriate OID with `snmp_agent.add_mibs` to drive proper NMS device-type detection.',
    ],
    seeAlso: ['device-router', 'proto-snmpv2c'],
  },
  {
    id: 'device-server',
    name: 'Server',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'A general-purpose host with HTTP, SNMP, and configurable stateful SSH.',
    techDesc:
      'Server persona enables ARP, ICMP, optional HTTP (with custom endpoints), and SNMP with host-style sysDescr. Stateful SSH is available only when `devices[].ssh.enabled`, `username`, and `password_env` are configured. STP and CDP are disabled by default. Common adds: DNS server, FTP banner, NetBIOS for Windows-flavored hosts.',
    laymanDesc:
      'The "server" type makes NIAC act like a Linux or Windows server: pings work, HTTP answers, and management tooling sees a host — not a bridge or router.',
    whenToUse:
      'Simulating application servers, building inventory test fixtures, exercising server-discovery rules.',
    whenNotToUse:
      'You need real HTTP semantics (auth, sessions, full REST). NIAC’s HTTP server returns canned content per path.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"server"',
        required: true,
        description: 'Selects server persona.',
        example: 'type: server',
      },
      {
        path: 'devices[].http.endpoints',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Paths the HTTP server answers, each with its body.',
        example: 'http:\n  enabled: true\n  endpoints:\n    - {path: "/", body: "<h1>NIAC</h1>"}',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Write a hospital network, which has servers, to a file to edit',
        command: 'niac scenario generate hospital -o hospital.yaml',
      },
      {
        desc: 'Server with a JSON API',
        command:
          '# devices[].http: {enabled: true, endpoints: [{path: "/api/v1/status", content_type: application/json, body: \'{"ok":true}\'}]}',
      },
    ],
    tips: [
      'Set `server_name` in the `http` block to mimic Apache/nginx/IIS.',
      'NetBIOS makes the host show up in Windows network browsing — enable it for Windows-server feel.',
    ],
    seeAlso: ['proto-http', 'proto-netbios', 'proto-ftp'],
  },
  {
    id: 'device-workstation',
    name: 'Workstation',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'End-user host: ARP, ICMP, NetBIOS, minimal SNMP.',
    techDesc:
      'Workstation persona enables ARP and ICMP, optionally NetBIOS (for Windows-flavored boxes) and a minimal SNMP read-only agent if needed. STP and CDP are off; LLDP is off by default but can be enabled for "host-only" capability advertisement.',
    laymanDesc:
      'Use "workstation" for desktop / laptop endpoints. Answers ping, shows up in NetBIOS browsing, but doesn’t pretend to be infrastructure.',
    whenToUse: 'Populating a simulated office network with realistic endpoint density.',
    whenNotToUse:
      'You need to drive real client behavior (DHCP DISCOVER, mDNS, etc.) — NIAC is a responder, not an initiator.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"workstation"',
        required: true,
        description: 'Selects workstation persona.',
        example: 'type: workstation',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Win10 workstation with NetBIOS',
        command: '# devices[].netbios: {enabled: true, name: "WORKSTATION-01"}',
      },
      {
        desc: 'Mac workstation, no NetBIOS',
        command: '# leave the netbios block out: it is off by default',
      },
    ],
    tips: [
      'Workstations rarely run SNMP — leave it off unless you have an inventory tool that polls them.',
      'A NetBIOS-suffix-03 entry gives the host a Windows-friendly browse name.',
    ],
    seeAlso: ['proto-netbios', 'proto-arp', 'proto-icmpv4'],
  },
  {
    id: 'device-ap',
    name: 'Access Point',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'Wi-Fi AP: LLDP-advertised, SNMP for radio OIDs.',
    techDesc:
      'AP persona advertises LLDP capability `wlan-access-point` with its management address, runs CDP once it is enabled, and exposes SNMP under wireless-specific MIBs (CISCO-LWAPP-AP-MIB / IEEE 802.11 MIB) when a walk file is supplied.',
    laymanDesc:
      'The "ap" type makes NIAC look like a thin AP — advertises itself to the network as a Wi-Fi access point and answers wireless-controller polls.',
    whenToUse:
      'Validating wireless-management tooling (Cisco DNA, Aruba Central, etc.) without standing up a real AP.',
    whenNotToUse: 'You’re testing actual Wi-Fi RF behavior — NIAC has no 802.11 radio.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"ap"',
        required: true,
        description: 'Selects access-point persona.',
        example: 'type: ap',
      },
      {
        path: 'devices[].lldp.med.power',
        type: 'object',
        defaultValue: 'none',
        required: false,
        description: 'PoE power the access point asks its switch for.',
        example:
          'lldp:\n  enabled: true\n  med:\n    device_type: endpoint_class1\n    power: {device_type: pd, priority: high, value_tenth_watts: 154}',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Write a warehouse network, which has access points, to a file to edit',
        command: 'niac scenario generate warehouse -o warehouse.yaml',
      },
      {
        desc: 'AP with SNMP walk reflecting real radio counters',
        command: '# devices[].snmp_agent: {community: public, walk_file: aironet-9120.walk}',
      },
    ],
    tips: [
      'Use a wireless OUI prefix (e.g. 00:1C:2D for Cisco) to look authentic.',
      'Set `lldp.med.power` to advertise the PoE power it draws: `value_tenth_watts: 154` is 15.4 W (802.3af).',
    ],
    seeAlso: ['proto-lldp', 'proto-snmpv2c'],
  },
  {
    id: 'device-iot',
    name: 'IoT / Basic Host',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'Bare-minimum endpoint: ARP, ICMP, optional tiny HTTP.',
    techDesc:
      'The `host` type (alias `iot` in built-in scenarios) enables only ARP and ICMP by default. Useful for modeling sensor-class endpoints. Optionally enable HTTP with a single endpoint to mimic an IoT device’s telemetry endpoint, or a stripped LLDP TLV set for tools that expect every endpoint to announce itself.',
    laymanDesc:
      'The "iot" scenario is for cameras, sensors, badge readers — things that mostly just answer ping and maybe serve a tiny JSON API.',
    whenToUse:
      'Building dense networks of stub endpoints, or stress-testing tools that have to scan many low-talk devices.',
    whenNotToUse:
      'You need the device to actively report (CoAP, MQTT, syslog) — NIAC is a passive responder.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: '"host"',
        required: true,
        description: 'Bare-minimum host persona; `iot` marks an IoT device.',
        example: 'type: host',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Write a hospital network, which has IoT devices, to a file to edit',
        command: 'niac scenario generate hospital -o hospital.yaml',
      },
      {
        desc: 'Up to 20 endpoints for a scanner test, one question at a time',
        command: 'niac config generate scan-targets.yaml',
      },
    ],
    tips: [
      'Skip SNMP — most IoT devices don’t run it and silence on UDP/161 is more realistic.',
      'If you enable LLDP at all, NIAC advertises the station-only capability for a host.',
    ],
    seeAlso: ['proto-arp', 'proto-icmpv4', 'proto-http'],
  },
  {
    id: 'device-unknown',
    name: 'Unknown',
    standard: 'NIAC device persona',
    category: 'devices',
    summary: 'Catch-all device with no opinionated defaults.',
    techDesc:
      'A device without a `type` gets no type-driven defaults: apart from ARP and ICMP, every protocol must be enabled explicitly. Use it when you want full control or when modeling something that doesn’t fit standard archetypes (e.g. an industrial PLC or a smart TV).',
    laymanDesc:
      'Leave the type out when none of the other types feel right and you want to opt in to each protocol by hand.',
    whenToUse: 'You’re modeling something specialized and want zero implicit behavior.',
    whenNotToUse: 'You want sensible defaults — use a more specific type.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].type',
        type: 'string',
        defaultValue: 'none',
        required: false,
        description:
          'Leave it out for a device without a persona. `unknown` is not a value NIAC accepts.',
        example: '# no type line',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Smart TV',
        command: '# leave type out, and enable mdns and http',
      },
      {
        desc: 'PLC / industrial controller',
        command: '# leave type out, and enable modbus or ethernet_ip',
      },
    ],
    tips: [
      'If you find yourself enabling the same 5 protocols repeatedly for devices without a type, consider proposing a new persona type upstream.',
    ],
    seeAlso: ['device-iot', 'device-server'],
  },
];

// ---------------------------------------------------------------------------
// Protocols
// ---------------------------------------------------------------------------

const protocolItems: HelpItem[] = [
  {
    id: 'proto-arp',
    name: 'ARP',
    standard: 'RFC 826',
    category: 'protocols',
    summary: 'Maps IPv4 addresses to MAC addresses on the local link.',
    techDesc:
      'NIAC answers ARP Requests (opcode 1) for any IPv4 address listed in the device’s `ips` and replies with the device’s `mac`. Both Ethernet II and 802.1Q-tagged ARP are handled when VLANs are configured.',
    laymanDesc:
      'ARP is how computers find each other’s hardware (MAC) addresses on a LAN. NIAC answers ARP "who-has X" questions for every IP you give it, so the rest of the network knows where to send packets.',
    whenToUse: 'Always. Without ARP, no IPv4 traffic reaches the simulated device.',
    whenNotToUse: 'You’re running an IPv6-only device — then ICMPv6 ND replaces ARP.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].ips',
        type: 'string[]',
        defaultValue: '[]',
        required: true,
        description:
          'NIAC answers ARP for every IPv4 address listed here. ARP has no settings of its own.',
        example: 'ips: ["10.0.0.1"]',
      },
    ],
    metrics: [
      {
        name: 'arp_requests_received',
        unit: 'count',
        goodRange: '> 0',
        badMeaning: 'Nobody asked — the device may be unreachable.',
      },
      {
        name: 'arp_replies_sent',
        unit: 'count',
        goodRange: 'matches requests for own IPs',
        badMeaning: 'Mismatch indicates handler bug.',
      },
    ],
    examples: [
      {
        desc: 'Verify ARP works from another host, while NIAC runs router.yaml',
        command: 'arp -n 10.0.0.1',
        output: '10.0.0.1   ether   00:1A:2B:3C:4D:01   C   en0',
      },
    ],
    tips: [
      'If `ping` from a neighbor times out, run `arpscan` to verify NIAC’s reply lands.',
      'On macOS test interfaces, ARP entries time out fast — keep traffic flowing or pin them.',
    ],
    seeAlso: ['proto-icmpv4', 'proto-icmpv6'],
  },
  {
    id: 'proto-icmpv4',
    name: 'ICMPv4',
    standard: 'RFC 792',
    category: 'protocols',
    summary: 'Answers IPv4 ping (Echo Request).',
    techDesc:
      'NIAC handles ICMPv4 Echo Request (type 8) on every configured IPv4 address and emits Echo Reply (type 0) with matching identifier, sequence, and payload. Other ICMP types are dropped silently.',
    laymanDesc:
      'ICMP is how `ping` works — enabling this makes the simulated device answer pings on every IP you gave it.',
    whenToUse: 'Almost always — ping is the universal "is it up?" check.',
    whenNotToUse: 'You want to specifically test how a tool reacts to a non-pingable device.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].icmp.enabled',
        type: 'boolean',
        defaultValue: 'true',
        required: false,
        description: 'Enable ICMPv4 responder.',
        example: 'icmp:\n  enabled: true',
      },
    ],
    metrics: [
      {
        name: 'icmp_echo_requests',
        unit: 'count',
        goodRange: '> 0 if pinged',
        badMeaning: '0 = not being polled or interface down.',
      },
    ],
    examples: [
      {
        desc: 'Ping a NIAC device',
        command: 'ping -c 3 10.0.0.1',
        output: '64 bytes from 10.0.0.1: icmp_seq=1 ttl=64 time=0.3 ms',
      },
    ],
    tips: ['The TTL of the device’s IPv4 packets is 64; set `icmp.ttl` for another value.'],
    seeAlso: ['proto-icmpv6', 'proto-arp'],
  },
  {
    id: 'proto-icmpv6',
    name: 'ICMPv6',
    standard: 'RFC 4443 / RFC 4861',
    category: 'protocols',
    summary: 'IPv6 Echo + Neighbor Discovery (NS/NA).',
    techDesc:
      'Handles ICMPv6 Echo Request (type 128) and the Neighbor Discovery suite: Neighbor Solicitation (135), Neighbor Advertisement (136), and Router Solicitation/Advertisement (133/134) where the device has a `router_advertisement` block. Replies use the correct multicast/unicast addresses and include the right options (target link-layer address).',
    laymanDesc:
      'ICMPv6 is ICMP plus the IPv6 version of ARP, all rolled into one. Enable it for any device with an IPv6 address.',
    whenToUse: 'Any device with an IPv6 address — IPv6 stacks won’t reach the device without it.',
    whenNotToUse: 'Pure IPv4-only deployments.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].icmpv6.enabled',
        type: 'boolean',
        defaultValue: 'auto (on if any IPv6 IP)',
        required: false,
        description: 'Enable ICMPv6 + ND responder.',
        example: 'icmpv6:\n  enabled: true',
      },
      {
        path: 'devices[].icmpv6.router_advertisement',
        type: 'object',
        defaultValue: 'none',
        required: false,
        description:
          'Makes the device send Router Advertisements, at the period in seconds and with the prefixes given.',
        example:
          'icmpv6:\n  enabled: true\n  router_advertisement:\n    period: 60\n    lifetime: 1800\n    prefix_info:\n      - {prefix: "2001:db8:1::", prefix_length: 64, onlink: 1, auto: 1}',
      },
    ],
    metrics: [
      {
        name: 'icmpv6_ns_received',
        unit: 'count',
        goodRange: '> 0 on active link',
        badMeaning: 'Nobody trying to resolve the device.',
      },
    ],
    examples: [
      {
        desc: 'Ping an IPv6 address',
        command: 'ping6 -c 3 fd00::1',
      },
      {
        desc: 'Force NS/NA exchange',
        command: 'ndp -n fd00::1',
      },
    ],
    tips: [
      'IPv6 link-local addresses are auto-derived from the MAC; don’t list them in `ips` explicitly.',
    ],
    seeAlso: ['proto-ipv6', 'proto-arp'],
  },
  {
    id: 'proto-ipv4',
    name: 'IPv4',
    standard: 'RFC 791',
    category: 'protocols',
    summary: 'IPv4 stack underlying ARP/ICMPv4/UDP/TCP.',
    techDesc:
      'IPv4 isn’t a per-device toggle — it’s active for any device with at least one IPv4 IP. NIAC handles fragmentation, checksums, and header validation per RFC 791. Devices ignore traffic addressed to IPs they don’t own (no promiscuous forwarding).',
    laymanDesc:
      'This is the basic plumbing of the internet. NIAC sets it up automatically whenever you give a device an IPv4 address.',
    whenToUse: 'Always for IPv4 devices — implicit.',
    whenNotToUse: 'N/A.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].ips',
        type: 'string[]',
        defaultValue: '[]',
        required: true,
        description: 'IPv4 / IPv6 addresses for this device.',
        example: 'ips: ["10.0.0.1", "fd00::1"]',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Inspect IPv4 traffic with tcpdump',
        command: 'sudo tcpdump -i en0 -nn ip and host 10.0.0.1',
      },
    ],
    tips: ['NIAC drops fragments that overlap or fail validation — fragments aren’t the bug.'],
    seeAlso: ['proto-ipv6', 'proto-arp'],
  },
  {
    id: 'proto-ipv6',
    name: 'IPv6',
    standard: 'RFC 8200',
    category: 'protocols',
    summary: 'IPv6 stack underlying ICMPv6/UDP/TCP.',
    techDesc:
      'Activated automatically for any device with an IPv6 address in `ips`. NIAC handles extension headers, hop limits, and IPv6-specific UDP/TCP checksums. Link-local addresses are auto-derived from the device MAC using EUI-64.',
    laymanDesc:
      'The IPv6 equivalent of the IPv4 stack — turns on automatically when you list an IPv6 address.',
    whenToUse: 'Dual-stack or IPv6-only configs.',
    whenNotToUse: 'IPv4-only.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Dual-stack device',
        command: '# ips: ["192.168.1.10", "2001:db8::10"]',
      },
    ],
    tips: [
      'Global IPv6 addresses listed must be reachable on the host’s interface — NIAC doesn’t do SLAAC by itself.',
    ],
    seeAlso: ['proto-ipv4', 'proto-icmpv6'],
  },
  {
    id: 'proto-dhcpv4',
    name: 'DHCPv4',
    standard: 'RFC 2131',
    category: 'protocols',
    summary: 'DHCPv4 server emulation with pools and options.',
    techDesc:
      'NIAC answers DHCPv4 DISCOVER, REQUEST, INFORM, RELEASE, and DECLINE messages on UDP/67. A device with a `dhcp` block is a server: it leases one pool of its own, more pools (`scopes`) to networks behind a relay, and offers options such as gateway, DNS, NTP, TFTP and boot file. A lease lasts 24 hours. Leases are kept in memory and persist for the daemon’s lifetime.',
    laymanDesc:
      'Makes the simulated device act like a DHCP server: real clients on the wire can ask it for an IP address and it will hand one out.',
    whenToUse:
      'Testing DHCP-snooping switches, DHCP-fingerprinting NACs, or PXE-boot environments.',
    whenNotToUse:
      'You only want a quiet device — a misconfigured DHCP server can break real clients on the same LAN.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].dhcp.pool_start',
        type: 'string (IPv4)',
        defaultValue: 'none',
        required: false,
        description:
          'First address of the pool. The pool must lie inside a network the config declares.',
        example: 'dhcp:\n  pool_start: 192.168.1.100\n  pool_end: 192.168.1.200',
      },
      {
        path: 'devices[].dhcp.pool_end',
        type: 'string (IPv4)',
        defaultValue: 'none',
        required: false,
        description: 'Last address of the pool. Give both ends or neither.',
        example: 'pool_end: 192.168.1.200',
      },
      {
        path: 'devices[].dhcp.subnet_mask',
        type: 'string',
        defaultValue: 'none',
        required: false,
        description: 'Subnet mask offered to clients (option 1).',
        example: 'subnet_mask: 255.255.255.0',
      },
      {
        path: 'devices[].dhcp.router',
        type: 'string (IPv4)',
        defaultValue: 'none',
        required: false,
        description: 'Default gateway offered to clients (option 3).',
        example: 'router: 192.168.1.1',
      },
      {
        path: 'devices[].dhcp.domain_name_servers',
        type: 'string[]',
        defaultValue: '[]',
        required: false,
        description: 'DNS servers offered to clients (option 6), at most eight.',
        example: 'domain_name_servers: [192.168.1.53, 192.168.1.54]',
      },
      {
        path: 'devices[].dhcp.client_leases',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Fixed addresses for clients with a given MAC address.',
        example:
          'client_leases:\n  - {client_ip: 192.168.1.50, mac_addr_value: "00:1A:2B:3C:4D:05"}',
      },
      {
        path: 'devices[].dhcp.scopes',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description:
          'Pools for networks the server has no interface on. Clients reach it through a router port with `dhcp_relay`.',
        example: 'scopes:\n  - {pool_start: 10.20.0.100, pool_end: 10.20.0.200, router: 10.20.0.1}',
      },
    ],
    metrics: [
      {
        name: 'dhcp_discover_received',
        unit: 'count',
        goodRange: '> 0',
        badMeaning: 'No clients are asking — wrong VLAN or broadcast domain.',
      },
      {
        name: 'dhcp_ack_sent',
        unit: 'count',
        goodRange: 'matches REQUEST',
        badMeaning: 'Pool exhaustion.',
      },
    ],
    examples: [
      {
        desc: 'Minimal DHCP server',
        command:
          '# devices[].dhcp: {pool_start: 10.0.0.50, pool_end: 10.0.0.99, subnet_mask: 255.255.255.0, router: 10.0.0.1}',
      },
      {
        desc: 'DHCP with PXE options',
        command:
          '# devices[].dhcp: {pool_start: 10.0.0.50, pool_end: 10.0.0.99, next_server_ip: 10.0.0.250, tftp_server_name: 10.0.0.250, bootfile_name: pxelinux.0}',
      },
    ],
    tips: [
      'On a shared LAN, prefer using `--dry-run` or running on `lo0` to avoid handing leases to coworkers’ laptops.',
      'For clients in another network, set `dhcp_relay` on the router’s interface to an address of this server.',
    ],
    seeAlso: ['proto-dhcpv6', 'proto-dns'],
  },
  {
    id: 'proto-dhcpv6',
    name: 'DHCPv6',
    standard: 'RFC 8415',
    category: 'protocols',
    summary: 'DHCPv6 server: addresses and settings, or settings alone.',
    techDesc:
      'Answers SOLICIT, REQUEST, RENEW, REBIND, CONFIRM, RELEASE, DECLINE and INFORMATION-REQUEST on UDP/547, on the client’s own network only. Gives out addresses (IA_NA) from the pools, and settings alone when there is no pool. Temporary addresses and delegated prefixes (IA_PD) are refused; a DHCPv6 relay is not simulated.',
    laymanDesc: 'The IPv6 version of DHCP. Lets you simulate a DHCPv6 server.',
    whenToUse: 'IPv6 networks whose clients get their address or their settings from a server.',
    whenNotToUse: 'IPv4-only networks, or IPv6 where router advertisements say everything.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].dhcpv6.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Runs the server. Without it the other settings do nothing.',
        example: 'dhcpv6:\n  enabled: true',
      },
      {
        path: 'devices[].dhcpv6.pools',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description:
          'IPv6 address ranges handed out. range_start and range_end are needed and must be on a network the device has an address_v6 in.',
        example:
          'dhcpv6:\n  enabled: true\n  pools:\n    - {network: "2001:db8:1::/64", range_start: "2001:db8:1::100", range_end: "2001:db8:1::1ff"}',
      },
      {
        path: 'devices[].dhcpv6.dns_servers',
        type: 'string[]',
        defaultValue: '[]',
        required: false,
        description: 'DNS servers offered to clients.',
        example: 'dns_servers: ["2001:db8:1::53"]',
      },
      {
        path: 'devices[].dhcpv6.valid_lifetime',
        type: 'integer',
        defaultValue: '2592000',
        required: false,
        description:
          'Seconds a client may use its address. preferred_lifetime (604800) may not be longer; clients renew after half of it.',
        example: 'valid_lifetime: 1209600',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'DHCPv6 server with an address pool',
        command:
          '# devices[].dhcpv6: {enabled: true, pools: [{network: "2001:db8:1::/64", range_start: "2001:db8:1::100", range_end: "2001:db8:1::1ff"}]}',
      },
    ],
    tips: [
      'DHCPv6 listens on UDP/547, not UDP/67 — don’t conflate them.',
      'Most clients ask only when a router advertisement tells them to: set managed (addresses) or other (settings) on the router.',
    ],
    seeAlso: ['proto-dhcpv4', 'proto-icmpv6'],
  },
  {
    id: 'proto-dns',
    name: 'DNS',
    standard: 'RFC 1035',
    category: 'protocols',
    summary: 'DNS server with A, AAAA and PTR records.',
    techDesc:
      'Answers DNS queries on UDP/53 from the records in the device’s `dns` block: A, AAAA and PTR. For a name without a record it asks its `forwarders`, if it has any.',
    laymanDesc:
      'Makes the device act like a small DNS server with whatever hostnames you tell it about.',
    whenToUse: 'Spoofing internal hostnames for tooling tests, or building reverse-PTR setups.',
    whenNotToUse: 'You need a full recursive resolver — NIAC isn’t one.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].dns.forward_records',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description:
          'Names this server answers with an address (A, or AAAA for an IPv6 address). The name `*` answers every other name.',
        example: 'dns:\n  forward_records:\n    - {name: www.example.com, ip: 10.0.0.10}',
      },
      {
        path: 'devices[].dns.reverse_records',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Addresses this server answers with a name (PTR).',
        example: 'reverse_records:\n  - {name: www.example.com, ip: 10.0.0.10}',
      },
      {
        path: 'devices[].dns.forwarders',
        type: 'string[]',
        defaultValue: '[]',
        required: false,
        description: 'Resolvers asked, in order, for a name without a record.',
        example: 'forwarders: [10.0.0.53]',
      },
    ],
    metrics: [
      {
        name: 'dns_queries_received',
        unit: 'count',
        goodRange: '> 0 if used',
        badMeaning: 'No clients querying — wrong server address.',
      },
      {
        name: 'dns_responses_sent',
        unit: 'count',
        goodRange: 'matches queries',
        badMeaning: 'Records missing.',
      },
    ],
    examples: [
      {
        desc: 'Query the simulated DNS',
        command: 'dig @10.0.0.10 www.example.com',
        output: 'www.example.com.  300  IN  A  10.0.0.10',
      },
      {
        desc: 'PTR (reverse) lookup',
        command: 'dig @10.0.0.10 -x 10.0.0.10',
      },
    ],
    tips: [
      'NIAC returns NXDOMAIN for a name without a record — add a record named `*` if you need a catch-all.',
    ],
    seeAlso: ['proto-dhcpv4', 'proto-netbios'],
  },
  {
    id: 'proto-lldp',
    name: 'LLDP',
    standard: 'IEEE 802.1AB',
    category: 'protocols',
    summary: 'Link Layer Discovery Protocol — vendor-neutral L2 discovery.',
    techDesc:
      'Emits LLDPDUs every 15s (configurable) to the LLDP multicast destination (01:80:c2:00:00:0e). Includes the mandatory TLVs (chassis ID, port ID, TTL, end-of-LLDPDU) plus port description, system name, system description, system capabilities and management address. The system name, the capabilities and the addresses come from the device’s `name`, `type` and `ips`.',
    laymanDesc:
      'LLDP is the standard way devices tell each other "hi, I’m Bob and I’m a router." Enable it so discovery tools can see the simulated device.',
    whenToUse:
      'Any time you want the device to appear in a neighbor table on a connected switch or in an NMS discovery sweep.',
    whenNotToUse: 'The downstream tool only understands CDP — use CDP instead (or both).',
    parameters: [],
    configFields: [
      {
        path: 'devices[].lldp.enabled',
        type: 'boolean',
        defaultValue: 'on for routers, switches, access points, firewalls and phones',
        required: false,
        description: 'Enable LLDP transmitter. An `lldp` block without it turns LLDP off.',
        example: 'lldp:\n  enabled: true',
      },
      {
        path: 'devices[].lldp.system_description',
        type: 'string',
        defaultValue: 'names the device type',
        required: false,
        description: 'System description TLV.',
        example: 'system_description: "Cisco IOS XE 17.3"',
      },
      {
        path: 'devices[].lldp.ttl',
        type: 'integer (seconds)',
        defaultValue: '120',
        required: false,
        description: 'Seconds a neighbor keeps the advertisement.',
        example: 'ttl: 120',
      },
      {
        path: 'devices[].lldp.port_description',
        type: 'string',
        defaultValue: 'from the port',
        required: false,
        description: 'Port description TLV.',
        example: 'port_description: "GigabitEthernet0/1"',
      },
      {
        path: 'devices[].lldp.chassis_id_type',
        type: 'string',
        defaultValue: '"mac"',
        required: false,
        description:
          'What the chassis ID TLV holds: mac, local (the device name) or network_address.',
        example: 'chassis_id_type: local',
      },
      {
        path: 'devices[].lldp.advertise_interval',
        type: 'integer (seconds)',
        defaultValue: '15',
        required: false,
        description: 'Seconds between advertisements.',
        example: 'advertise_interval: 30',
      },
    ],
    metrics: [
      {
        name: 'lldp_pdus_sent',
        unit: 'count',
        goodRange: '~120/hour at 30s interval',
        badMeaning: 'Stopped — handler failure.',
      },
      {
        name: 'lldp_pdus_received',
        unit: 'count',
        goodRange: 'depends on neighbors',
        badMeaning: '0 = nothing else on the wire speaks LLDP.',
      },
    ],
    examples: [
      {
        desc: 'View NIAC’s neighbor table',
        command: 'niac neighbors',
        output: '00:11:22:33:44:55  switch-1  GigabitEthernet1/0/1  Bridge  10.0.0.50',
      },
      {
        desc: 'Watch neighbors in real time',
        command: 'niac neighbors watch',
      },
    ],
    tips: [
      'TLV ordering matters for some old vendors — NIAC sticks to the IEEE-recommended order.',
      'Chassis ID is usually the device MAC; matching them keeps tooling happy.',
    ],
    seeAlso: ['proto-cdp', 'proto-edp', 'proto-fdp', 'cmd-neighbors'],
  },
  {
    id: 'proto-cdp',
    name: 'CDP',
    standard: 'Cisco proprietary',
    category: 'protocols',
    summary: 'Cisco Discovery Protocol — Cisco’s LLDP equivalent.',
    techDesc:
      'Emits CDP frames every 15s (configurable) to 01:00:0c:cc:cc:cc with SNAP encapsulation. Includes Device ID, Address, Port ID, Capabilities, Software Version and Platform TLVs. The device ID and the capabilities come from the device’s `name` and `type`.',
    laymanDesc:
      'CDP is what Cisco gear uses to talk to other Cisco gear. Enable it for any device pretending to be Cisco.',
    whenToUse: 'Simulating Cisco devices for a CDP-aware discovery tool.',
    whenNotToUse: 'Non-Cisco shop — LLDP is the better choice.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].cdp.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable CDP transmitter.',
        example: 'cdp:\n  enabled: true',
      },
      {
        path: 'devices[].cdp.platform',
        type: 'string',
        defaultValue: '""',
        required: false,
        description: 'Platform string.',
        example: 'platform: "Cisco ISR4331"',
      },
      {
        path: 'devices[].cdp.software_version',
        type: 'string',
        defaultValue: '""',
        required: false,
        description: 'Software version (IOS-style banner).',
        example: 'software_version: "IOS XE 17.3.5"',
      },
      {
        path: 'devices[].cdp.port_id',
        type: 'string',
        defaultValue: 'from the port',
        required: false,
        description: 'Port ID TLV.',
        example: 'port_id: "GigabitEthernet0/1"',
      },
      {
        path: 'devices[].cdp.advertise_interval',
        type: 'integer (seconds)',
        defaultValue: '15',
        required: false,
        description: 'Seconds between advertisements.',
        example: 'advertise_interval: 60',
      },
      {
        path: 'devices[].cdp.holdtime',
        type: 'integer (seconds)',
        defaultValue: '180',
        required: false,
        description: 'Seconds a neighbor keeps the advertisement.',
        example: 'holdtime: 180',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'On a real Cisco switch nearby',
        command: 'show cdp neighbors detail',
      },
    ],
    tips: ['CDP and LLDP can coexist on the same device — enable both for max compatibility.'],
    seeAlso: ['proto-lldp', 'proto-edp', 'proto-fdp'],
  },
  {
    id: 'proto-edp',
    name: 'EDP',
    standard: 'Extreme Networks proprietary',
    category: 'protocols',
    summary: 'Extreme Discovery Protocol.',
    techDesc:
      'Extreme’s pre-LLDP discovery protocol. Emits at 30s intervals (configurable) with TLVs for VLAN, MAC, slot/port, version.',
    laymanDesc: 'Like CDP, but for Extreme Networks switches.',
    whenToUse: 'Simulating Extreme Networks devices.',
    whenNotToUse: 'Non-Extreme shop.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].edp.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable EDP.',
        example: 'edp:\n  enabled: true',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Extreme-flavored device',
        command: '# devices[].edp: {enabled: true, display_string: "Summit X440"}',
      },
    ],
    tips: ['EDP and LLDP coexist; if simulating modern Extreme gear use both.'],
    seeAlso: ['proto-lldp', 'proto-cdp', 'proto-fdp'],
  },
  {
    id: 'proto-fdp',
    name: 'FDP',
    standard: 'Foundry/Brocade/Ruckus proprietary',
    category: 'protocols',
    summary: 'Foundry Discovery Protocol.',
    techDesc:
      'Foundry’s discovery protocol — wire-similar to CDP but with Foundry-specific OUI and TLV codes. Used by old Brocade ICX and Ruckus switches.',
    laymanDesc: 'Like CDP but for Foundry / Brocade / Ruckus gear.',
    whenToUse: 'Foundry/Brocade/Ruckus simulation.',
    whenNotToUse: 'Other vendors.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].fdp.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable FDP.',
        example: 'fdp:\n  enabled: true',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Brocade ICX-flavored device',
        command: '# devices[].fdp: {enabled: true, platform: "ICX7150-24P"}',
      },
    ],
    tips: ['Modern Ruckus and Brocade gear runs LLDP too; turn that on for max compatibility.'],
    seeAlso: ['proto-lldp', 'proto-cdp', 'proto-edp'],
  },
  {
    id: 'proto-stp',
    name: 'STP',
    standard: 'IEEE 802.1D / 802.1w / 802.1s',
    category: 'protocols',
    summary: 'Spanning Tree Protocol — loop prevention BPDUs.',
    techDesc:
      'Emits BPDUs every hello-time (2s by default) to 01:80:c2:00:00:00. `version` picks the protocol: classic STP (802.1D), RSTP (802.1w) or MSTP (802.1s, one region without further instances). The lowest bridge priority, then the lowest MAC address, wins the root election.',
    laymanDesc:
      'STP is what switches use to keep loops out of the network. NIAC can pretend to participate in STP so an STP-aware monitor sees the simulated switch.',
    whenToUse: 'Simulating switches in an STP-aware lab.',
    whenNotToUse:
      'On endpoints — endpoints don’t speak STP. On a real prod LAN where you don’t want NIAC influencing the topology.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].stp.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable STP.',
        example: 'stp:\n  enabled: true',
      },
      {
        path: 'devices[].stp.bridge_priority',
        type: 'integer',
        defaultValue: '32768',
        required: false,
        description:
          'Bridge priority, a multiple of 4096 from 0 to 61440. The lowest wins the root election.',
        example: 'bridge_priority: 4096',
      },
      {
        path: 'devices[].stp.version',
        type: 'string (stp, rstp or mstp)',
        defaultValue: 'stp',
        required: false,
        description: 'The spanning tree protocol the device runs.',
        example: 'version: rstp',
      },
      {
        path: 'devices[].stp.hello_time',
        type: 'integer (seconds)',
        defaultValue: '2',
        required: false,
        description: 'Seconds between BPDUs.',
        example: 'hello_time: 2',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Make this device root bridge',
        command: '# devices[].stp: {enabled: true, bridge_priority: 0}',
      },
    ],
    tips: [
      'BPDUs use a specific multicast destination — if the upstream switch has BPDU-guard, it will err-disable the port.',
    ],
    seeAlso: ['device-switch'],
  },
  {
    id: 'proto-snmpv1',
    name: 'SNMPv1',
    standard: 'RFC 1157',
    category: 'protocols',
    summary: 'Original SNMP — community-string auth, GET/GETNEXT.',
    techDesc:
      'Answers SNMPv1 requests (GetRequest, GetNextRequest, SetRequest) on UDP/161. v1 uses 32-bit counters and lacks Inform.',
    laymanDesc: 'The oldest version of SNMP. Some legacy gear still uses it.',
    whenToUse: 'Testing old NMS tooling that hard-codes v1.',
    whenNotToUse: 'Modern stacks — prefer v2c or v3.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].snmp_agent.community',
        type: 'string',
        defaultValue: 'none',
        required: true,
        description:
          'Read-only community string. It turns on v1 and v2c together; there is no setting for the version.',
        example: 'snmp_agent:\n  community: public',
      },
    ],
    metrics: [
      {
        name: 'snmp_get_received',
        unit: 'count',
        goodRange: '> 0 if polled',
        badMeaning: 'No one polling.',
      },
    ],
    examples: [
      {
        desc: 'snmpget over v1',
        command: 'snmpget -v 1 -c public 10.0.0.1 1.3.6.1.2.1.1.1.0',
      },
    ],
    tips: ['NIAC sends traps as v2c or v3, never as v1.'],
    seeAlso: ['proto-snmpv2c', 'proto-snmpv3'],
  },
  {
    id: 'proto-snmpv2c',
    name: 'SNMPv2c',
    standard: 'RFC 3416 / 3418',
    category: 'protocols',
    summary: 'Community-string SNMP with GetBulk, Inform, 64-bit counters.',
    techDesc:
      'Handles v2c PDUs (GetRequest, GetNextRequest, GetBulkRequest, GetResponse, SetRequest, Trap, Inform). Walk-file mode: a single text file of `OID = TYPE: VALUE` lines is loaded at startup, and GET/GETNEXT/GETBULK walk it.',
    laymanDesc:
      'The most common SNMP version. Uses a shared community string ("public" is the usual one, and insecure).',
    whenToUse: 'Almost always. Default SNMP version in NIAC.',
    whenNotToUse: 'You need authenticated / encrypted access — use v3.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].snmp_agent.enabled',
        type: 'boolean',
        defaultValue: 'true',
        required: false,
        description: 'Set it to false to keep the block but not answer v1 and v2c.',
        example: 'snmp_agent:\n  enabled: false',
      },
      {
        path: 'devices[].snmp_agent.community',
        type: 'string',
        defaultValue: 'none',
        required: true,
        description:
          'Read-only community string. Without one the device does not answer v1 and v2c.',
        example: 'snmp_agent:\n  community: public',
      },
      {
        path: 'devices[].snmp_agent.walk_file',
        type: 'path',
        defaultValue: 'none',
        required: false,
        description: 'Path to an snmpwalk-format text file driving GET/GETNEXT.',
        example: 'walk_file: "cisco-3850.walk"',
      },
      {
        path: 'devices[].snmp_agent.sysdescr',
        type: 'string',
        defaultValue: 'from the walk file',
        required: false,
        description: 'sysDescr.0 value.',
        example: 'sysdescr: "Cisco IOS XE Software"',
      },
      {
        path: 'devices[].snmp_agent.add_mibs',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Single OIDs set on top of the walk.',
        example: 'add_mibs:\n  - {oid: 1.3.6.1.2.1.1.6.0, type: STRING, value: "Rack 4"}',
      },
      {
        path: 'devices[].snmp_agent.traps.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: false,
        description: 'Emit traps to configured receivers.',
        example: 'traps:\n  enabled: true',
      },
      {
        path: 'devices[].snmp_agent.traps.receivers',
        type: 'string[]',
        defaultValue: '[]',
        required: false,
        description: 'Trap destinations (host:port).',
        example: 'receivers: ["10.0.0.100:162"]',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Walk the device',
        command: 'snmpwalk -v 2c -c public 10.0.0.1',
      },
      {
        desc: 'Polled by a real NMS',
        command: 'snmpget -v 2c -c public 10.0.0.1 sysDescr.0',
        output: 'SNMPv2-MIB::sysDescr.0 = STRING: Cisco IOS XE Software',
      },
    ],
    tips: [
      'Walk files from real devices give the most authentic responses — `niac list walks` shows the ones that come with NIAC.',
      'Use distinct community strings per device when simulating segregated environments.',
    ],
    seeAlso: ['proto-snmpv3', 'analysis-walk', 'cmd-analyze-walk'],
  },
  {
    id: 'proto-snmpv3',
    name: 'SNMPv3',
    standard: 'RFC 3414 / 3826',
    category: 'protocols',
    summary: 'SNMP with authentication and encryption.',
    techDesc:
      'Handles SNMPv3 USM (User-Based Security Model) with MD5/SHA/SHA-256/SHA-512 auth and DES/AES-128/AES-192/AES-256 priv. Configure one or more users with their auth and priv passwords. The engine ID comes from the device’s MAC address unless `engine_id` sets it.',
    laymanDesc: 'The secure version of SNMP — with usernames, passwords, and optional encryption.',
    whenToUse: 'Production-style testing where v2c’s plaintext community is unacceptable.',
    whenNotToUse: 'You just want to scrape a few OIDs quickly — v2c is simpler.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].snmpv3.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable SNMPv3. It is independent of `snmp_agent`, which serves v1 and v2c.',
        example: 'snmpv3:\n  enabled: true',
      },
      {
        path: 'devices[].snmpv3.users',
        type: 'object[]',
        defaultValue: '[]',
        required: true,
        description:
          'The v3 users. Authentication: none, md5, sha, sha256 or sha512. Encryption: none, des, aes, aes192 or aes256.',
        example:
          'snmpv3:\n  enabled: true\n  users:\n    - username: admin\n      auth_protocol: sha\n      auth_password: authpassphrase\n      priv_protocol: aes\n      priv_password: privpassphrase',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'v3 walk with auth+priv',
        command:
          'snmpwalk -v 3 -u admin -a SHA -A authpassphrase -x AES -X privpassphrase -l authPriv 10.0.0.1',
      },
    ],
    tips: [
      'Passphrases must be 8+ chars — v3 spec enforces it.',
      'NIAC accepts authNoPriv too — leave `priv_protocol` out.',
    ],
    seeAlso: ['proto-snmpv2c'],
  },
  {
    id: 'proto-http',
    name: 'HTTP',
    standard: 'RFC 9110',
    category: 'protocols',
    summary: 'Tiny HTTP/1.1 responder with configurable endpoints.',
    techDesc:
      'Listens on TCP/80 when enabled; otherwise the port is closed. Returns canned content per path. Supports a custom Server header, and a status and content type per endpoint. No HTTPS — TLS termination is out of scope.',
    laymanDesc:
      'Makes the device act like a tiny web server. Give it paths and content — anything else returns 404.',
    whenToUse: 'Simulating IoT device UIs, server homepage banners, REST API stubs.',
    whenNotToUse: 'You need real auth, sessions, or HTTPS.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].http.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable HTTP server.',
        example: 'http:\n  enabled: true',
      },
      {
        path: 'devices[].http.server_name',
        type: 'string',
        defaultValue: '"NIAC-Go"',
        required: false,
        description: 'Server: header value.',
        example: 'server_name: "Apache/2.4.41"',
      },
      {
        path: 'devices[].http.endpoints',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Endpoint list: path, method, status_code, content_type and body.',
        example:
          'endpoints:\n  - {path: "/", body: "<h1>Hi</h1>"}\n  - {path: "/api", content_type: application/json, body: \'{"ok":true}\'}',
      },
    ],
    metrics: [
      {
        name: 'http_requests_received',
        unit: 'count',
        goodRange: '> 0 if probed',
        badMeaning: 'Nothing reaching the responder.',
      },
    ],
    examples: [
      {
        desc: 'Curl the device',
        command: 'curl http://10.0.0.10/',
      },
      {
        desc: 'Mimic an nginx server',
        command: '# devices[].http: {enabled: true, server_name: "nginx/1.24.0"}',
      },
    ],
    tips: [
      'NIAC’s HTTP is intentionally minimal — if you need a real server, use nginx and put it behind NIAC’s other handlers.',
    ],
    seeAlso: ['proto-tcp', 'proto-ftp'],
  },
  {
    id: 'proto-tcp',
    name: 'TCP',
    standard: 'RFC 9293',
    category: 'protocols',
    summary: 'TCP stack underlying HTTP/FTP/iperf3/SSH-banner.',
    techDesc:
      'NIAC implements enough TCP (SYN/SYN-ACK/ACK, data, FIN, RST) to host its application-layer responders. It respects the window and the segment size the client asks for; window scaling, SACK and ECN are not used. Multiple simultaneous connections per device are supported.',
    laymanDesc:
      'TCP is the transport under HTTP and friends. It’s on automatically whenever you enable HTTP, FTP, iperf3, etc. Every port a device doesn’t name is closed.',
    whenToUse: 'Implicit for any TCP-based handler.',
    whenNotToUse: 'N/A.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].services',
        type: 'string[]',
        defaultValue: '[]',
        required: false,
        description:
          'Ports that need no settings of their own: https 443 and ipp 631 over IPv4 and IPv6; over IPv4 only, ldap 389, ldaps 636, mssql 1433, mysql 3306, opcua 4840, postgresql 5432, rtsp 554, smb 445.',
        example: 'services: [https, smb]',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'TCP connect test',
        command: 'nc -v 10.0.0.10 80',
      },
    ],
    tips: [
      'If a connection is reset, the device doesn’t name that port. If it times out, suspect ARP, IP or a firewall first.',
    ],
    seeAlso: ['proto-udp', 'proto-http'],
  },
  {
    id: 'proto-udp',
    name: 'UDP',
    standard: 'RFC 768',
    category: 'protocols',
    summary: 'UDP transport for DHCP/DNS/SNMP/NetBIOS.',
    techDesc:
      'Implicit transport for all UDP-based handlers. NIAC validates UDP checksums on receive and computes them on send.',
    laymanDesc: 'Connectionless transport. Implicit for many handlers.',
    whenToUse: 'Implicit.',
    whenNotToUse: 'N/A.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'UDP probe',
        command: 'nc -u -v 10.0.0.10 53',
      },
    ],
    tips: [],
    seeAlso: ['proto-tcp'],
  },
  {
    id: 'proto-iperf3',
    name: 'iperf3',
    standard: 'iperf3 protocol',
    category: 'protocols',
    summary: 'iperf3 server for TCP throughput tests.',
    techDesc:
      'Listens on TCP/5201 or the authored port and speaks the iperf3 control protocol. A forward (upstream) test is received and acknowledged; a reverse (downstream) test is sent, paced at the device’s download rate. UDP and bidirectional tests are refused. Results are what actually crossed the wire.',
    laymanDesc: 'Lets a tester run its iPerf test, up and down, against the device.',
    whenToUse: 'A tester’s iPerf test (Upstream/Downstream, TCP) against a simulated server.',
    whenNotToUse:
      'Measuring the real network’s capacity: the simulator’s own packet handling limits throughput to tens of Mbit/s.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].iperf3.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable iperf3 server.',
        example: 'iperf3:\n  enabled: true',
      },
      {
        path: 'devices[].iperf3.download_mbps',
        type: 'number',
        defaultValue: '100',
        required: false,
        description: 'Rate the device sends a reverse (downstream) test at, in Mbit/s.',
        example: 'iperf3:\n  enabled: true\n  download_mbps: 50',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Run iperf3 client against NIAC',
        command: 'iperf3 -c 10.0.0.10',
      },
    ],
    tips: [
      'download_mbps caps the downstream rate; upstream runs as fast as the simulator receives.',
    ],
    seeAlso: ['proto-tcp'],
  },
  {
    id: 'proto-netbios',
    name: 'NetBIOS',
    standard: 'RFC 1001 / 1002',
    category: 'protocols',
    summary: 'NetBIOS name service + datagram.',
    techDesc:
      'Listens on UDP/137 (NetBIOS Name Service) and UDP/138 (Datagram). Answers NBSTAT queries with configured names and suffixes (00 = workstation, 03 = messenger, 20 = file server). No SMB — that’s out of scope.',
    laymanDesc:
      'Old-school Windows name resolution. Enable it for Windows-flavored hosts you want browsable on the LAN.',
    whenToUse:
      'Simulating Windows endpoints / file servers for inventory tools that still rely on NBSTAT.',
    whenNotToUse: 'Modern AD environments — prefer DNS.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].netbios.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable NetBIOS responder.',
        example: 'netbios:\n  enabled: true',
      },
      {
        path: 'devices[].netbios.name',
        type: 'string',
        defaultValue: '""',
        required: false,
        description: 'Computer name (uppercase, ≤ 15 chars).',
        example: 'name: "WORKSTATION-01"',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Query NetBIOS name',
        command: 'nmblookup -A 10.0.0.50',
      },
    ],
    tips: ['NetBIOS names truncate at 15 chars — keep them short.'],
    seeAlso: ['proto-dns'],
  },
  {
    id: 'proto-ftp',
    name: 'FTP',
    standard: 'RFC 959',
    category: 'protocols',
    summary: 'FTP server with a configurable banner and made-up files.',
    techDesc:
      'Listens on TCP/21. Greets clients with a configurable banner and lets the configured accounts in. Logged-in clients can list a directory, and download and upload files over active or passive data connections. The files are made up and uploads are thrown away.',
    laymanDesc:
      'Makes the device greet anything connecting to TCP/21 with a configurable FTP banner. Useful for tools that fingerprint by banner.',
    whenToUse: 'Banner-grabbing inventory tools, vulnerability scanner test fixtures.',
    whenNotToUse: 'Storing files — NIAC keeps none of them.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].ftp.enabled',
        type: 'boolean',
        defaultValue: 'false',
        required: true,
        description: 'Enable FTP banner responder.',
        example: 'ftp:\n  enabled: true',
      },
      {
        path: 'devices[].ftp.welcome_banner',
        type: 'string',
        defaultValue: 'names the device',
        required: false,
        description: '220-greeting banner.',
        example: 'welcome_banner: "220 (vsFTPd 3.0.3)"',
      },
      {
        path: 'devices[].ftp.allow_anonymous',
        type: 'boolean',
        defaultValue: 'false',
        required: false,
        description: 'Let the accounts anonymous and ftp in with any password.',
        example: 'allow_anonymous: true',
      },
      {
        path: 'devices[].ftp.users',
        type: 'object[]',
        defaultValue: '[]',
        required: false,
        description: 'Accounts the server accepts.',
        example: 'users:\n  - {username: backup, password: example, home_dir: /}',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Grab the banner',
        command: 'nc -v 10.0.0.10 21',
        output: '220 (vsFTPd 3.0.3)',
      },
    ],
    tips: [
      'Match a real banner string (vsftpd, ProFTPD, IIS FTP) to trigger correct fingerprinting.',
    ],
    seeAlso: ['proto-http'],
  },
];

// ---------------------------------------------------------------------------
// Topology
// ---------------------------------------------------------------------------

const topologyItems: HelpItem[] = [
  {
    id: 'topo-vlan',
    name: 'VLAN Tagging',
    standard: 'IEEE 802.1Q',
    category: 'topology',
    summary: 'Per-device 802.1Q VLAN tag.',
    techDesc:
      'Each device may declare a `vlan` field. NIAC adds an 802.1Q tag (TPID 0x8100) to all egress frames and accepts ingress frames carrying that tag. Multiple devices on the same NIAC instance can sit on different VLANs over a trunked host interface.',
    laymanDesc:
      'Lets you put different simulated devices on different VLANs over the same physical port.',
    whenToUse:
      'Simulating a VLAN’d network. The host interface must be configured as a trunk on the upstream switch.',
    whenNotToUse: 'Single flat network — just leave the VLAN field unset.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].vlan',
        type: 'integer (1-4094)',
        defaultValue: 'none',
        required: false,
        description: 'IEEE 802.1Q VLAN tag.',
        example: 'vlan: 100',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'Three devices, three VLANs',
        command: '# devices[].vlan: 10\n# devices[].vlan: 20\n# devices[].vlan: 30',
      },
    ],
    tips: [
      'Upstream port must be a trunk allowing every VLAN you use.',
      'Native VLAN traffic stays untagged — omit the field.',
    ],
    seeAlso: ['topo-trunk', 'device-switch'],
  },
  {
    id: 'topo-trunk',
    name: 'Trunk Ports',
    standard: 'IEEE 802.1Q',
    category: 'topology',
    summary: 'Multiple VLANs over a single host interface.',
    techDesc:
      'NIAC treats the host interface as an 802.1Q trunk implicitly when any device has a `vlan` field. Native VLAN (untagged) and tagged VLANs interleave naturally on the wire.',
    laymanDesc: 'Lets one interface carry many VLANs — exactly like a real switch uplink.',
    whenToUse: 'Multi-VLAN configs.',
    whenNotToUse: 'Single VLAN.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Configure the host port as a trunk',
        command:
          '# On the upstream Cisco switch:\n# switchport mode trunk\n# switchport trunk allowed vlan 10,20,30',
      },
    ],
    tips: [
      'If the upstream port is in access mode, all tagged traffic is dropped — fix the switch config first.',
    ],
    seeAlso: ['topo-vlan'],
  },
  {
    id: 'topo-portchannel',
    name: 'Port-Channel (LAG)',
    standard: 'IEEE 802.3ad / 802.1AX',
    category: 'topology',
    summary: 'Bundles interfaces of a device into one link.',
    techDesc:
      'A `port_channels` entry bundles interfaces of a simulated device. A trunk port that names the bundle, for example `port-channel1`, draws it as one link in the topology view. NIAC sends no LACP frames, so a real switch does not form a bundle with it.',
    laymanDesc: 'Shows several cables between two simulated devices as one link.',
    whenToUse: 'Modeling a network whose switches are joined by a LAG.',
    whenNotToUse: 'Testing LACP negotiation with a real switch.',
    parameters: [],
    configFields: [
      {
        path: 'devices[].port_channels[].id',
        type: 'integer',
        defaultValue: 'none',
        required: true,
        description: 'Number of the bundle. A trunk port names it as `port-channel1`.',
        example: 'port_channels:\n  - id: 1\n    members: [Gi0/1, Gi0/2]\n    mode: active',
      },
      {
        path: 'devices[].port_channels[].members',
        type: 'string[]',
        defaultValue: '[]',
        required: true,
        description: 'Names of the device’s `interfaces` in the bundle.',
        example: 'members: [Gi0/1, Gi0/2]',
      },
      {
        path: 'devices[].port_channels[].mode',
        type: 'string',
        defaultValue: 'none',
        required: false,
        description: 'LACP mode: active, passive or on.',
        example: 'mode: active',
      },
    ],
    metrics: [],
    examples: [
      {
        desc: 'LACP-active device',
        command: '# devices[].port_channels: [{id: 1, members: [Gi0/1, Gi0/2], mode: active}]',
      },
    ],
    tips: ['An interface can belong to one bundle only.'],
    seeAlso: ['topo-trunk'],
  },
  {
    id: 'topo-graph',
    name: 'Topology View',
    standard: 'NIAC web UI',
    category: 'topology',
    summary: 'Draws the devices and the links between them.',
    techDesc:
      'The /topology page in the web UI builds a node-link graph: simulated devices are nodes, and edges are the `trunk_ports` that name a `remote_device`. Its Neighbors view lists what the daemon learned over LLDP, CDP, EDP and FDP.',
    laymanDesc: 'A live network diagram of the simulated topology.',
    whenToUse: 'Visualizing what the simulation looks like to a discovery tool.',
    whenNotToUse: 'You only run a single device with no neighbors.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Open the topology view',
        command: '# open https://localhost:8445/topology in a browser',
      },
    ],
    tips: [
      'Use vendor-distinct OUIs and capability TLVs to make the graph colorful and informative.',
    ],
    seeAlso: ['proto-lldp', 'proto-cdp', 'cmd-neighbors'],
  },
];

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

const commandItems: HelpItem[] = [
  {
    id: 'cmd-daemon',
    name: 'niac daemon',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Run NIAC as a long-lived background process with web UI.',
    techDesc:
      'Starts the simulation runtime and the embedded web UI. The daemon owns the host interface, opens raw sockets, and exposes a REST + SSE API over HTTPS on `--listen`. Configuration is hot-reloadable via the web UI; the daemon itself doesn’t consume a YAML file at startup — it loads them on demand from the API.',
    laymanDesc:
      'The "always on" mode. Start it once, then drive everything (start/stop simulations, edit configs, inject errors) from a browser.',
    whenToUse: 'Lab desktops, persistent test rigs, anything you want to leave running.',
    whenNotToUse: 'One-shot scripted scenarios — use `niac daemon --once`.',
    parameters: [
      {
        name: 'HTTPS listen',
        flag: '--listen',
        type: 'string (host:port)',
        defaultValue: '127.0.0.1:8445',
        required: false,
        techDesc: 'HTTPS address for the REST API and web UI.',
        laymanDesc: 'Where the daemon listens for browser / API connections.',
        example: '--listen 0.0.0.0',
      },
      {
        name: 'API token',
        flag: 'NIAC_API_TOKEN / --api-token',
        type: 'string',
        defaultValue: '',
        required: false,
        techDesc:
          'Bearer token for scripts and automation. The web UI signs in with the administrator account instead. Prefer the environment variable so the token is not exposed in the process list.',
        laymanDesc: 'A shared secret that lets scripts use the API without signing in.',
        example: 'NIAC_API_TOKEN=$(openssl rand -hex 32) niac daemon',
      },
      {
        name: 'Storage path',
        flag: '--storage',
        type: 'path',
        defaultValue: '~/.niac/niac.db',
        required: false,
        techDesc: 'BoltDB file where run history is persisted.',
        laymanDesc: 'Where the daemon stores history between restarts.',
        example: '--storage /var/lib/niac/niac.db',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Local daemon on the default HTTPS listener',
        command: 'niac daemon',
      },
      {
        desc: 'Run as a systemd service',
        command: 'sudo systemctl start niac && journalctl -fu niac',
      },
    ],
    tips: [
      'A new daemon has no password: read the one-time setup code from <data dir>/auth-setup/setup-code on the host, or run `niac setup --generate-password` while it is stopped.',
      'Use `niac dump` to grab a pcap from a running daemon without restarting.',
    ],
    seeAlso: ['cmd-daemon-once', 'cmd-monitor', 'cmd-status'],
  },
  {
    id: 'cmd-daemon-once',
    name: 'niac daemon --once',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Run a single simulation from a YAML config.',
    techDesc:
      'Binds to `<interface>`, loads `<config-file>`, starts one session through the same registry, admission and preflight checks the long-lived daemon uses, and runs for `--duration` or until Ctrl-C. No listener, so no web UI. Exits with a JSON summary on stdout.',
    laymanDesc:
      'One config, one interface, until you stop it or the timer runs out. Like a foreground script.',
    whenToUse: 'CI jobs, quick "does this config even work" checks.',
    whenNotToUse: 'You want the web UI — use `niac daemon`.',
    parameters: [
      {
        name: 'interface',
        flag: '<positional 1, after --once>',
        type: 'string',
        defaultValue: '',
        required: true,
        techDesc: 'Host interface NIAC binds to.',
        laymanDesc: 'The network port the simulation runs on.',
        example: 'en0',
      },
      {
        name: 'config-file',
        flag: '<positional 2, after --once>',
        type: 'path',
        defaultValue: '',
        required: true,
        techDesc: 'Path to a YAML config.',
        laymanDesc: 'The YAML file describing the simulated network.',
        example: 'router.yaml',
      },
      {
        name: 'duration',
        flag: '--duration',
        type: 'duration',
        defaultValue: '0',
        required: false,
        techDesc: 'How long to run before stopping. Zero runs until interrupted.',
        laymanDesc: 'Stop by itself after this long.',
        example: '--duration 60s',
      },
      {
        name: 'debug',
        flag: '--debug, -d',
        type: 'int (0-3)',
        defaultValue: '1',
        required: false,
        techDesc:
          'Log verbosity for the run: 0 quiet, 1 normal, 2 verbose, 3 trace. A run with no listener cannot be changed later through PUT /api/v1/debug/level, so this is its only control.',
        laymanDesc: 'How chatty the run is.',
        example: '-d 3',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Run a router config on en0',
        command: 'sudo niac daemon --once en0 router.yaml --attachment-policy en0=direct',
      },
      {
        desc: 'Validate without binding',
        command: 'niac validate my.yaml',
      },
    ],
    tips: [
      'Use `lo0` (loopback) for any test that doesn’t need to be seen by other machines — no root needed on macOS.',
      'Ctrl-C cleans up sockets and ARP-table entries before exiting.',
    ],
    seeAlso: ['cmd-daemon', 'cmd-monitor', 'cmd-validate'],
  },
  {
    id: 'cmd-init',
    name: 'niac init',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Write a small working config to start from.',
    techDesc:
      'Writes the built-in scenario `basic-network`, one router and one switch, to a file and prints the next steps. Faster than `niac config generate` for "I just need something to run".',
    laymanDesc: 'Gives you a small config file that works, to run or to edit.',
    whenToUse: 'First-time users, quick demos.',
    whenNotToUse: 'You already know exactly what you want — hand-write YAML.',
    parameters: [
      {
        name: 'output-file',
        flag: '<positional>',
        type: 'path',
        defaultValue: 'config.yaml',
        required: false,
        techDesc: 'Where the generated config is written.',
        laymanDesc: 'Output file name.',
        example: 'niac init my-net.yaml',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'First-time setup',
        command: 'niac init',
      },
      {
        desc: 'Init into a named file',
        command: 'niac init lab-network.yaml',
      },
    ],
    tips: ['You can run it again: it asks before it replaces a file.'],
    seeAlso: ['cmd-generate', 'cmd-scenario', 'cmd-validate'],
  },
  {
    id: 'cmd-generate',
    name: 'niac config generate',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'More detailed interactive generator.',
    techDesc:
      'Asks for the network, for 1 to 20 devices with type, name, IP and MAC address, and for the protocols of each one. Writes a complete YAML file.',
    laymanDesc: 'A longer wizard that builds a more complete config.',
    whenToUse: 'You want to choose the devices and their protocols by answering questions.',
    whenNotToUse: 'Quick "give me a router" — use `niac init`.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Detailed wizard',
        command: 'niac config generate detailed.yaml',
      },
    ],
    tips: ['Pipe answers from a file for repeatable generation in CI.'],
    seeAlso: ['cmd-init', 'cmd-scenario'],
  },
  {
    id: 'cmd-validate',
    name: 'niac validate',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Static validation of a YAML config.',
    techDesc:
      'Reads the config as a start does and reports errors and warnings: unknown fields, device names, MAC and IP addresses, DNS records, SNMP traps and protocol settings. Exit code 0 = valid, 1 = errors. Warnings do not change it.',
    laymanDesc: 'Catches typos and missing files before you run the simulation.',
    whenToUse: 'Pre-commit hook, CI pipeline, anywhere you commit YAML.',
    whenNotToUse: 'Never — always validate.',
    parameters: [
      {
        name: 'JSON output',
        flag: '--json',
        type: 'bool',
        defaultValue: 'false',
        required: false,
        techDesc: 'Print the result, with every warning, as JSON.',
        laymanDesc: 'A result that a script can read.',
        example: 'niac validate --json my.yaml',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Basic validation',
        command: 'niac validate router.yaml',
        output: '✓ Configuration is valid: router.yaml',
      },
      {
        desc: 'Result for a script, one config at a time',
        command: 'niac validate router.yaml --json',
      },
    ],
    tips: ['Pair with `niac config diff` to catch regressions when editing a config.'],
    seeAlso: ['cmd-daemon-once', 'cmd-init'],
  },
  {
    id: 'cmd-scenario',
    name: 'niac scenario',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Built-in scenarios and scenario packs.',
    techDesc:
      '`niac scenario list` shows the built-in scenarios and the scenario packs. For a built-in scenario, `niac scenario use <name> <output>` writes it to a file, `niac scenario show <name>` prints it and `niac scenario apply <name>` checks and summarizes it. `niac scenario generate <pack>` prints a pack, a network of about 300 to 550 devices.',
    laymanDesc: 'Browse the ready-made networks and copy one into your project.',
    whenToUse: 'Spinning up a new simulation.',
    whenNotToUse: 'You already have a config.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'List built-in scenarios',
        command: 'niac scenario list',
      },
      {
        desc: 'Write the small router and switch network to a file',
        command: 'niac scenario use basic-network router.yaml',
      },
      {
        desc: 'Write the hospital pack to a file',
        command: 'niac scenario generate hospital -o hospital.yaml',
      },
    ],
    tips: [
      'Built-in scenarios are versioned with the binary — update NIAC, update the starting configs.',
    ],
    seeAlso: ['cmd-init'],
  },
  {
    id: 'cmd-status',
    name: 'niac status',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Show running-daemon state.',
    techDesc:
      'Asks the daemon over its HTTPS API and prints: whether a simulation runs, its interface and config, the device count, uptime, packets received and sent, and the version. Exit code 0 = a simulation is running, 1 = none is, 2 = the daemon could not be asked.',
    laymanDesc: 'Quick "is it running and what’s it doing?" check.',
    whenToUse: 'Sanity-check from a shell script.',
    whenNotToUse: 'You’re already in the web UI.',
    parameters: [
      {
        name: 'JSON output',
        flag: '--json',
        type: 'bool',
        defaultValue: 'false',
        required: false,
        techDesc: 'Emit machine-readable JSON instead of a table.',
        laymanDesc: 'Get JSON instead of a pretty table.',
        example: 'niac status --json | jq .uptime_seconds',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Default status',
        command: 'niac status',
      },
      {
        desc: 'JSON status',
        command: 'niac status --json',
      },
    ],
    tips: ['Pair with `niac monitor` for a live feed.'],
    seeAlso: ['cmd-monitor', 'cmd-daemon'],
  },
  {
    id: 'cmd-monitor',
    name: 'niac monitor',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Stream live counters from a running daemon.',
    techDesc:
      'Asks the daemon over its HTTPS API and prints stats every `--interval` (default 1s) in table / json / csv formats. Like `top` but for the NIAC simulation.',
    laymanDesc: 'Watch the simulation’s packet counters live.',
    whenToUse: 'Tailing a running daemon, scripting metric collection.',
    whenNotToUse: 'You want long-term metrics — scrape `/metrics` from the HTTPS daemon.',
    parameters: [
      {
        name: 'Format',
        flag: '--format',
        type: 'string',
        defaultValue: 'table',
        required: false,
        techDesc: 'table | json | csv.',
        laymanDesc: 'How the data is printed.',
        example: '--format json',
      },
      {
        name: 'Interval',
        flag: '--interval',
        type: 'duration',
        defaultValue: '1s',
        required: false,
        techDesc: 'Refresh interval.',
        laymanDesc: 'How often to print.',
        example: '--interval 5s',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Default monitor',
        command: 'niac monitor',
      },
      {
        desc: 'JSON for jq pipelines',
        command: 'niac monitor --format json | jq -r .packets_rx',
      },
      {
        desc: 'CSV every 5s',
        command: 'niac monitor --format csv --interval 5s > metrics.csv',
      },
    ],
    tips: [
      'CSV output prints a header once, then a row per interval — great for spreadsheets.',
      'Ctrl-C exits cleanly with proper terminal restoration.',
    ],
    seeAlso: ['cmd-status'],
  },
  {
    id: 'cmd-logs',
    name: 'niac logs tail',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Watch the daemon’s log.',
    techDesc:
      '`niac logs tail --follow` shows the daemon’s log lines as they are written. The daemon keeps no earlier ones; without `--follow` the command ends after two seconds. `--level` sets the lowest level shown, and `--filter` shows only the lines with a text.',
    laymanDesc: 'Like `tail -f` for the simulation.',
    whenToUse: 'Debugging a misbehaving handler.',
    whenNotToUse: 'You’re already in the web UI Logs page.',
    parameters: [
      {
        name: 'Lines',
        flag: '-n, --count',
        type: 'integer',
        defaultValue: '100',
        required: false,
        techDesc: 'Without `--follow`, end after this many lines.',
        laymanDesc: 'How many lines to wait for.',
        example: '-n 1000',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'The lines of the next two seconds',
        command: 'niac logs tail',
      },
      {
        desc: 'Watch until you press Ctrl-C',
        command: 'niac logs tail --follow',
      },
    ],
    tips: ['Filter SNMP-only debug noise from the web UI Logs page — it has per-protocol toggles.'],
    seeAlso: ['cmd-daemon', 'cmd-monitor'],
  },
  {
    id: 'cmd-dump',
    name: 'niac dump',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Dump captured packets from a running daemon.',
    techDesc:
      'Prints the packets of a running simulation as a hex dump. With `--pcap` it saves the frames that the daemon kept to a pcapng file instead, so you need no tcpdump started beforehand.',
    laymanDesc: 'Look at recent packets, or save them to a file you can open in Wireshark.',
    whenToUse: 'You see something weird in the logs and want a packet capture, after the fact.',
    whenNotToUse: 'You knew you’d want a capture before starting — run tcpdump in parallel.',
    parameters: [
      {
        name: 'File',
        flag: '--pcap',
        type: 'path',
        defaultValue: '',
        required: false,
        techDesc: 'Save the kept frames to this pcapng file instead of printing packets.',
        laymanDesc: 'Where to write the capture.',
        example: '--pcap recent.pcapng',
      },
      {
        name: 'Session',
        flag: '--session',
        type: 'string',
        defaultValue: 'the only one running',
        required: false,
        techDesc: 'The simulation to save with `--pcap`, if more than one runs.',
        laymanDesc: 'Which simulation to save.',
        example: '--session hospital',
      },
      {
        name: 'BPF filter',
        flag: '--filter',
        type: 'string',
        defaultValue: '',
        required: false,
        techDesc: 'BPF expression for the frames that `--pcap` saves.',
        laymanDesc: 'Only save matching packets.',
        example: '--filter "arp or icmp"',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Save the kept frames for Wireshark',
        command: 'niac dump --pcap recent.pcapng',
      },
      {
        desc: 'Only the SNMP frames',
        command: 'niac dump --pcap snmp.pcapng --filter "udp and port 161"',
      },
    ],
    tips: ['The daemon keeps a limited number of frames, so save them soon.'],
    seeAlso: ['cmd-analyze-pcap'],
  },
  {
    id: 'cmd-neighbors',
    name: 'niac neighbors',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Show LLDP/CDP neighbor table.',
    techDesc:
      'Prints the daemon’s discovered-neighbor table (devices NIAC has heard from on the wire). `watch` subcommand re-prints every second.',
    laymanDesc: 'Show every other device on the wire that NIAC has learned about via LLDP or CDP.',
    whenToUse: 'Verifying NIAC sees the upstream switch correctly.',
    whenNotToUse: 'You only care about NIAC’s outgoing advertisements.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Current neighbors',
        command: 'niac neighbors',
      },
      {
        desc: 'Watch mode',
        command: 'niac neighbors watch',
      },
    ],
    tips: ['Empty table on a known-good link usually means LLDP is disabled upstream.'],
    seeAlso: ['proto-lldp', 'proto-cdp', 'topo-graph'],
  },
  {
    id: 'cmd-analyze-pcap',
    name: 'niac analyze-pcap',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Summarize a pcap by protocol.',
    techDesc:
      'Reads a capture file and counts its packets by protocol: ARP, LLDP, CDP, STP, IPv4, IPv6, TCP, UDP and applications. `--packets` lists every packet, and `--output` prints JSON or YAML.',
    laymanDesc:
      'Open a pcap and get a quick "what’s in here?" summary without firing up Wireshark.',
    whenToUse: 'First look at a capture.',
    whenNotToUse: 'Deep packet-level debugging — use Wireshark.',
    parameters: [
      {
        name: 'pcap-file',
        flag: '<positional>',
        type: 'path',
        defaultValue: '',
        required: true,
        techDesc: 'pcap file to analyze.',
        laymanDesc: 'The capture file.',
        example: 'capture.pcap',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Summarize a capture',
        command: 'niac analyze-pcap office.pcap',
      },
    ],
    tips: [
      'Filter with tcpdump first if the file is huge — NIAC reads the whole thing into memory.',
    ],
    seeAlso: ['cmd-dump', 'analysis-pcap'],
  },
  {
    id: 'cmd-analyze-walk',
    name: 'niac analyze-walk',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Show what device an SNMP walk comes from.',
    techDesc:
      'Reads an snmpwalk output file (OID = TYPE: VALUE lines) and prints the device’s identity, its interfaces and its LLDP and CDP neighbors as YAML, JSON or text. The output is a report, not a NIAC config.',
    laymanDesc: 'See which device a walk comes from and what is connected to it.',
    whenToUse: 'Before you use a walk in a config.',
    whenNotToUse:
      'To simulate the device: name the walk in `devices[].snmp_agent.walk_file` instead.',
    parameters: [
      {
        name: 'walk-file',
        flag: '<positional>',
        type: 'path',
        defaultValue: '',
        required: true,
        techDesc: 'Path to snmpwalk-format text file.',
        laymanDesc: 'The walk file.',
        example: 'cisco-3850.walk',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Write the report to a file',
        command: 'niac analyze-walk cisco-3850.walk > report.yaml',
      },
    ],
    tips: [
      'Walks should be in `OID = TYPE: VALUE` format (default Net-SNMP output).',
      'Combine with `niac sanitize` to scrub identifying info before sharing.',
    ],
    seeAlso: ['analysis-walk', 'cmd-sanitize'],
  },
  {
    id: 'cmd-sanitize',
    name: 'niac sanitize',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Scrub identifying info from SNMP walks.',
    techDesc:
      'Reads a walk file and writes a copy with other IP addresses, host names, domains, serial numbers, contacts, locations and community strings. The same address always gets the same replacement. MAC addresses, models and VLAN IDs stay. `--batch` does a whole folder, and `--check` only reports.',
    laymanDesc:
      'Remove identifying info (real IPs, host names, serial numbers) before you share a walk.',
    whenToUse: 'Before posting a walk to a bug tracker or public repo.',
    whenNotToUse: 'You’re sharing inside a trusted team and want the originals.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Sanitize a walk file',
        command: 'niac sanitize cisco-3850.walk cisco-3850-sanitized.walk',
      },
    ],
    tips: ['Eyeball the output before sharing — sanitizers can miss vendor-specific identifiers.'],
    seeAlso: ['cmd-analyze-walk', 'analysis-sanitize'],
  },
  {
    id: 'cmd-topology',
    name: 'niac topology export',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Export the topology graph of the running simulation.',
    techDesc:
      'Writes the running daemon’s topology as Graphviz DOT, JSON or YAML, to the terminal or with `--output` to a file.',
    laymanDesc: 'Like the web UI topology view, but in your terminal.',
    whenToUse: 'Headless reports, snapshots into documentation.',
    whenNotToUse: 'You’re already in the browser — use the web UI page.',
    parameters: [
      {
        name: 'Format',
        flag: '--format',
        type: 'string',
        defaultValue: 'dot',
        required: false,
        techDesc: 'dot | json | yaml.',
        laymanDesc: 'Output format.',
        example: '--format dot',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'JSON for a script',
        command: 'niac topology export --format json',
      },
      {
        desc: 'Picture, drawn by Graphviz',
        command: 'niac topology export --format dot | dot -Tpng -o topo.png',
      },
    ],
    tips: ['`dot` in the picture example is a program of Graphviz, which you install yourself.'],
    seeAlso: ['topo-graph'],
  },
  {
    id: 'cmd-service',
    name: 'niac service',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Windows-service lifecycle commands.',
    techDesc:
      'Subcommands `install | uninstall | start | stop | status` for managing NIAC as a Windows service. On Linux/macOS, prefer the systemd / launchd units shipped in `deploy/`.',
    laymanDesc: 'Install NIAC as a Windows background service.',
    whenToUse: 'Windows hosts you want running NIAC at boot.',
    whenNotToUse: 'Linux — use systemd.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Install as service',
        command: 'niac service install',
      },
      {
        desc: 'Check status',
        command: 'niac service status',
      },
    ],
    tips: ['Service runs as LocalSystem by default — it has rights to open raw sockets.'],
    seeAlso: ['cmd-daemon'],
  },
  {
    id: 'cmd-man',
    name: 'niac man',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Generate man pages.',
    techDesc: 'Writes Unix man pages for every subcommand into a target directory.',
    laymanDesc: 'Produce the manual pages of NIAC.',
    whenToUse: 'Packaging NIAC into a .deb / .rpm / Homebrew formula.',
    whenNotToUse: 'Day-to-day use — the binary self-documents via `--help`.',
    parameters: [
      {
        name: 'Output dir',
        flag: '--output',
        type: 'path',
        defaultValue: 'docs/man',
        required: false,
        techDesc: 'Directory to write man pages into.',
        laymanDesc: 'Where the manpages go.',
        example: '--output /usr/local/share/man/man1',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Generate locally',
        command: 'niac man --output ./man',
      },
    ],
    tips: ['Section 1 (user commands) is used; configure your packager to install to section 1.'],
    seeAlso: ['cmd-completion'],
  },
  {
    id: 'cmd-completion',
    name: 'niac completion',
    standard: 'niac CLI',
    category: 'commands',
    summary: 'Generate shell-completion scripts.',
    techDesc: 'Emits completion for bash, zsh, fish, or powershell. Writes to stdout.',
    laymanDesc: 'Get tab-completion for NIAC in your shell.',
    whenToUse: 'Once, when setting up a dev shell.',
    whenNotToUse: 'In CI.',
    parameters: [
      {
        name: 'shell',
        flag: '<positional>',
        type: 'string',
        defaultValue: '',
        required: true,
        techDesc: 'bash | zsh | fish | powershell.',
        laymanDesc: 'Which shell.',
        example: 'zsh',
      },
    ],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Bash completion',
        command: 'niac completion bash | sudo tee /etc/bash_completion.d/niac',
      },
      {
        desc: 'Zsh completion',
        command: 'niac completion zsh > ~/.zsh/completions/_niac',
      },
    ],
    tips: [
      'Source the file from your .bashrc / .zshrc once; afterward, tab-completion just works.',
    ],
    seeAlso: ['cmd-man'],
  },
];

// ---------------------------------------------------------------------------
// Analysis
// ---------------------------------------------------------------------------

const analysisItems: HelpItem[] = [
  {
    id: 'analysis-pcap',
    name: 'PCAP Analysis',
    standard: 'niac analyze-pcap',
    category: 'analysis',
    summary: 'Counts and per-host summaries from a capture file.',
    techDesc:
      'Reads capture files, decodes Ethernet/802.1Q/IPv4/IPv6/TCP/UDP and the application protocols NIAC understands, and counts the packets of each.',
    laymanDesc: 'Open a pcap and see what protocols and devices are in it.',
    whenToUse: 'You have a capture from a real network and want to know what’s on it.',
    whenNotToUse: 'You want full packet decoding — use Wireshark.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'CLI analysis',
        command: 'niac analyze-pcap office.pcap',
      },
      {
        desc: 'Web UI: Packets page → Analyze tab',
        command: '# open https://localhost:8445/packets',
      },
    ],
    tips: ['The web UI Packets page can analyze recordings stored in the daemon’s capture buffer.'],
    seeAlso: ['cmd-analyze-pcap', 'cmd-dump'],
  },
  {
    id: 'analysis-walk',
    name: 'Walk Analysis',
    standard: 'niac analyze-walk',
    category: 'analysis',
    summary: 'Show what device an SNMP walk comes from.',
    techDesc:
      'Reads the system, interface and neighbor tables of a walk and shows the device’s identity, its interfaces and its LLDP and CDP neighbors.',
    laymanDesc: 'See which device a walk comes from and what is connected to it.',
    whenToUse: 'Before you use a walk in a config.',
    whenNotToUse:
      'To simulate the device: name the walk in `devices[].snmp_agent.walk_file` instead.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Write the report to a file',
        command: 'niac analyze-walk cisco-3850.walk > report.yaml',
      },
      {
        desc: 'Web UI → SNMP Walks',
        command: '# open https://localhost:8445/walk-validator',
      },
    ],
    tips: ['Web UI version also validates and auto-fixes malformed walk files.'],
    seeAlso: ['cmd-analyze-walk', 'proto-snmpv2c'],
  },
  {
    id: 'analysis-sanitize',
    name: 'Sanitize',
    standard: 'niac sanitize',
    category: 'analysis',
    summary: 'Strip identifying data from SNMP walks.',
    techDesc:
      'Replaces IP addresses, host names, domains, serial numbers, contacts, locations and community strings in a walk. MAC addresses, models and VLAN IDs stay.',
    laymanDesc: 'Scrub a file so you can share it publicly.',
    whenToUse: 'Posting reproducer files to bug trackers, public repos, or external vendors.',
    whenNotToUse: 'Keep originals when working internally.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Sanitize a walk',
        command: 'niac sanitize router.walk router-sanitized.walk',
      },
    ],
    tips: [
      'Eye-check the output — the sanitizer is conservative and may miss vendor-specific identifiers.',
    ],
    seeAlso: ['cmd-sanitize', 'analysis-walk'],
  },
];

// ---------------------------------------------------------------------------
// Errors (injection details)
// ---------------------------------------------------------------------------

const errorItems: HelpItem[] = [
  {
    id: 'err-fcs',
    name: 'FCS Errors',
    standard: 'Web FCS error injection',
    category: 'errors',
    summary: 'Frame Check Sequence (CRC) error counter.',
    techDesc:
      'Injection increments the device’s simulated ifInErrors and dot3StatsFCSErrors counters at the injected rate. Polling SNMP-derived dashboards see the counter climb.',
    laymanDesc:
      'Tells the simulated device to report broken Ethernet frames — the most common "bad cable" indicator.',
    whenToUse: 'Validating that a monitoring system actually catches Layer-2 link errors.',
    whenNotToUse: 'You want a one-shot spike — inject the value, wait, then inject 0.',
    parameters: [],
    configFields: [],
    metrics: [
      {
        name: 'ifInErrors',
        unit: 'count',
        goodRange: '0',
        badMeaning: 'CRC mismatches — typically bad cable or transceiver.',
      },
    ],
    examples: [
      {
        desc: 'Inject 50% FCS errors',
        command: 'Fault Injection > Error Injection > router-1 > FCS errors > 50',
      },
      {
        desc: 'Clear',
        command: 'Fault Injection > Error Injection > router-1 > FCS errors > Clear',
      },
    ],
    tips: ['Pair with `high_utilization` to mimic a saturating link that’s also breaking.'],
    seeAlso: ['err-discards'],
  },
  {
    id: 'err-discards',
    name: 'Packet Discards',
    standard: 'Web packet-discard injection',
    category: 'errors',
    summary: 'Input/output packet discard counter.',
    techDesc:
      'Increments ifInDiscards and ifOutDiscards at the injected rate. Indicates the device is dropping frames — typically queue overflow.',
    laymanDesc: 'Simulates dropped packets due to congestion or buffer overflow.',
    whenToUse: 'Testing alerting on packet-loss thresholds.',
    whenNotToUse:
      'You’re trying to model actual congestion behavior — NIAC just counters, it doesn’t actually drop.',
    parameters: [],
    configFields: [],
    metrics: [
      {
        name: 'ifInDiscards',
        unit: 'count',
        goodRange: '0',
        badMeaning: 'Frames dropped at ingress — buffer pressure.',
      },
      {
        name: 'ifOutDiscards',
        unit: 'count',
        goodRange: '0',
        badMeaning: 'Frames dropped at egress — queue overflow.',
      },
    ],
    examples: [
      {
        desc: 'Inject discards',
        command: 'Fault Injection > Error Injection > switch-2 > Packet discards > 25',
      },
    ],
    tips: ['Pair with an iperf3 test to watch the interface counters move under load.'],
    seeAlso: ['err-fcs'],
  },
  {
    id: 'err-iferrors',
    name: 'Interface Errors',
    standard: 'Web interface-error injection',
    category: 'errors',
    summary: 'Generic interface-error counter.',
    techDesc:
      'Increments ifInErrors / ifOutErrors without specifying a particular cause. Useful when the NMS only checks the top-level counter.',
    laymanDesc: 'Generic "interface is having problems" counter.',
    whenToUse: 'Testing detection of any-error conditions.',
    whenNotToUse: 'You need a specific error type — use fcs_errors or packet_discards instead.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: 'Inject',
        command: 'Fault Injection > Error Injection > router-1 > Interface errors > 15',
      },
    ],
    tips: [],
    seeAlso: ['err-fcs', 'err-discards'],
  },
  {
    id: 'err-util',
    name: 'High Utilization',
    standard: 'Web utilization injection',
    category: 'errors',
    summary: 'Interface-bandwidth-utilization gauge.',
    techDesc:
      'Drives ifHCInOctets / ifHCOutOctets velocity to a level consistent with the injected percentage of the interface’s speed (ifSpeed). Polling an NMS over time will show the link saturating.',
    laymanDesc: 'Tells the device to pretend its uplink is busy.',
    whenToUse: 'Bandwidth-threshold alerting tests.',
    whenNotToUse: 'You need actual saturation — use iperf3 client traffic instead.',
    parameters: [],
    configFields: [],
    metrics: [],
    examples: [
      {
        desc: '90% link utilization',
        command: 'Fault Injection > Error Injection > switch-2 > Utilization > 90',
      },
    ],
    tips: ['Combine with `packet_discards` to mimic a saturating-link congestion scenario.'],
    seeAlso: ['err-discards', 'proto-snmpv2c'],
  },
];

// ---------------------------------------------------------------------------
// All items, indexed
// ---------------------------------------------------------------------------

export const items: HelpItem[] = [
  ...deviceItems,
  ...protocolItems,
  ...topologyItems,
  ...commandItems,
  ...analysisItems,
  ...errorItems,
];

export const itemsById: Record<string, HelpItem> = Object.fromEntries(
  items.map((it) => [it.id, it]),
);

// ---------------------------------------------------------------------------
// Features (top-level UI navigation)
// ---------------------------------------------------------------------------

export const features: Feature[] = [
  {
    title: 'Dashboard',
    description: 'Live counters, run snapshots, and alert state for the active NIAC stack.',
    path: '/',
  },
  {
    title: 'Simulation',
    description: 'Pick a network, choose an interface, start or stop the daemon.',
    path: '/runtime',
  },
  {
    title: 'Running Devices',
    description: 'Read-only view of the devices the daemon is currently simulating.',
    path: '/devices',
  },
  {
    title: 'Device Library',
    description: 'Reusable device definitions. Edit, clone, delete the library on disk.',
    path: '/device-config',
  },
  {
    title: 'Topology',
    description: 'Visual graph of the configured network plus the live neighbor table.',
    path: '/topology',
  },
  {
    title: 'Fault Injection',
    description: 'Inject controlled errors into the simulation and replay captured PCAPs.',
    path: '/traffic',
  },
  {
    title: 'Logs',
    description: 'Live log stream from the daemon, with debug-level controls.',
    path: '/debug',
  },
  {
    title: 'Packets',
    description: 'Live packets crossing the simulation — hex view, BPF filter, save to PCAP.',
    path: '/packets',
  },
  {
    title: 'SNMP Walks',
    description: 'Validate and auto-fix SNMP walk files used by the simulated SNMP agents.',
    path: '/walk-validator',
  },
  {
    title: 'Compare & Merge',
    description: 'Compare two YAML network configs side-by-side and merge changes between them.',
    path: '/config-diff',
  },
];

// ---------------------------------------------------------------------------
// Keyboard shortcuts
// ---------------------------------------------------------------------------

export const shortcuts: Shortcut[] = [
  // General (web UI)
  { keys: ['Esc'], description: 'Close drawer or modal', category: 'general' },
  { keys: ['?'], description: 'Open help', category: 'general' },
  { keys: ['/', ','], description: 'Open settings', category: 'general' },
  { keys: ['Shift', '?'], description: 'Keyboard cheat sheet', category: 'general' },

  // Navigation
  { keys: ['g', 'h'], description: 'Go to Command Center (Dashboard)', category: 'navigation' },
  { keys: ['g', 'r'], description: 'Go to Runtime Control', category: 'navigation' },
  { keys: ['g', 'd'], description: 'Go to Running Devices', category: 'navigation' },
  { keys: ['g', 'e'], description: 'Go to Device Editor', category: 'navigation' },
  { keys: ['g', 't'], description: 'Go to Topology', category: 'navigation' },
  { keys: ['g', 'l'], description: 'Go to Logs', category: 'navigation' },
  { keys: ['g', 'p'], description: 'Go to Packets', category: 'navigation' },
  { keys: ['g', 'w'], description: 'Go to SNMP Walks', category: 'navigation' },
  { keys: ['g', 'i'], description: 'Go to Fault Injection', category: 'navigation' },
  { keys: ['g', 'c'], description: 'Go to Compare & Merge', category: 'navigation' },

  // Actions
  { keys: ['Ctrl', 'k'], description: 'Quick search / command palette', category: 'actions' },
  { keys: ['Ctrl', 's'], description: 'Save current configuration', category: 'actions' },
  { keys: ['Ctrl', 'Enter'], description: 'Run / execute action', category: 'actions' },
  { keys: ['Ctrl', 'r'], description: 'Reload from disk', category: 'actions' },
  { keys: ['Ctrl', '.'], description: 'Toggle dark / light theme', category: 'actions' },
  { keys: ['Ctrl', 'b'], description: 'Toggle sidebar', category: 'actions' },
];

// ---------------------------------------------------------------------------
// FAQ
// ---------------------------------------------------------------------------

export const faq: FAQEntry[] = [
  {
    id: 'faq-switch-4-ports',
    question: 'How do I simulate a switch with 4 ports?',
    answer:
      'NIAC simulates devices at the IP / MAC level, not per physical port. To model a 4-port switch with downstream hosts, define one device of `type: switch` plus four host devices (`type: workstation` or `type: host`) all sharing the same host interface. Use VLANs (`devices[].vlan`) to put each on its own broadcast domain if you need port isolation.',
    tags: ['switch', 'topology', 'vlan'],
  },
  {
    id: 'faq-without-root',
    question: 'Can I run NIAC without root?',
    answer:
      'Not really. NIAC needs raw sockets to read Ethernet / IP frames directly. On Linux you can grant CAP_NET_RAW with `sudo setcap cap_net_raw+ep ./niac` so it runs as a normal user. On macOS run it as root (no capabilities system). On loopback (`lo0`) some tests work without privileges, but you’ll be limited to ICMP and certain UDP probes.',
    tags: ['security', 'permissions', 'linux', 'macos'],
  },
  {
    id: 'faq-daemon-vs-run',
    question: 'What’s the difference between daemon and single-shot mode?',
    answer:
      '`niac daemon --once <iface> <config>` is a one-shot foreground process: it starts the simulation, runs for `--duration` or until Ctrl-C, then exits with a JSON summary. No web UI. Good for CI. `niac daemon` is a long-lived background process with the embedded web UI. Configs are loaded / unloaded via the REST API or web UI; the daemon outlives any single simulation. Good for lab desktops or persistent test rigs.',
    tags: ['daemon', 'run', 'modes', 'webui'],
  },
  {
    id: 'faq-inject-packet-loss',
    question: 'How do I inject packet loss?',
    answer:
      'Open the Error Injection panel on the Web UI Fault Injection page, choose the device, and set Packet Discards from 0 to 100. The simulated device’s ifInDiscards / ifOutDiscards counters increment at that rate so monitoring tooling sees realistic packet drops. Use the same panel’s clear action to stop it.',
    tags: ['inject', 'loss', 'errors'],
  },
  {
    id: 'faq-capture-pcap',
    question: 'How do I capture and analyze a pcap?',
    answer:
      'Three options. (1) Run tcpdump on the host interface in parallel: `sudo tcpdump -i en0 -w out.pcap`. (2) Save the frames the daemon kept of a running simulation: `niac dump --session <session> --pcap out.pcapng`. (3) In the web UI, open /packets and click "Save .pcapng". Once you have the file, run `niac analyze-pcap <file>` for a protocol summary.',
    tags: ['pcap', 'capture', 'analyze'],
  },
  {
    id: 'faq-yaml-schema',
    question: 'How do I use the YAML schema?',
    answer:
      'NIAC publishes its config schema at `/api/v1/config/schema` from a running daemon, and the source ships at `docs/schemas/niac.schema.json`. Point VS Code / IntelliJ / yaml-language-server at that file and you’ll get autocomplete + validation as you type. The schema is regenerated by `make schema` and is enforced in CI.',
    tags: ['yaml', 'schema', 'editor'],
  },
  {
    id: 'faq-raw-sockets',
    question: 'Why do I need raw sockets?',
    answer:
      'NIAC operates below the OS’s normal IP stack — it reads and writes raw Ethernet frames so it can answer ARP, run STP, emit LLDP, etc. Normal sockets (TCP/UDP) only let you talk above L4. Raw-socket access is privileged on every modern OS; that’s why NIAC needs root or CAP_NET_RAW.',
    tags: ['security', 'sockets', 'permissions'],
  },
  {
    id: 'faq-loopback',
    question: 'Can I test NIAC on loopback?',
    answer:
      'Yes, run with `lo0` (macOS / BSD) or `lo` (Linux). The simulation runs end-to-end on the same host — useful for unit tests and demos. Most protocols work; some link-layer features (STP) make less sense because loopback isn’t a real bridge. `niac validate my.yaml` checks a config without starting it.',
    tags: ['loopback', 'testing'],
  },
  {
    id: 'faq-validate',
    question: 'How do I validate my YAML before running?',
    answer:
      'Run `niac validate path/to/config.yaml`. It reads the file as a start does and reports errors and warnings. It exits with 1 when there are errors, so a script can stop there.',
    tags: ['validate', 'yaml', 'ci'],
  },
  {
    id: 'faq-snmp-walk',
    question: 'How do I make NIAC respond like a specific vendor’s device?',
    answer:
      'Run `snmpwalk -v 2c -c public REAL.DEVICE.IP` against the real device to produce a walk file, then set `devices[].snmp_agent.walk_file: path/to/walk` in your YAML. NIAC will serve every OID the walk contains. Use `niac sanitize` first if you plan to share the walk publicly.',
    tags: ['snmp', 'walk', 'vendor'],
  },
  {
    id: 'faq-trap-receivers',
    question: 'Can NIAC send SNMP traps?',
    answer:
      'Yes. Configure `devices[].snmp_agent.traps.enabled: true` and list receivers. A cold-start notification requires `cold_start.enabled` and `cold_start.on_startup`; link notifications require `link_state.enabled`, the matching `link_up` or `link_down` flag, and an operational-state transition.',
    tags: ['snmp', 'traps'],
  },
  {
    id: 'faq-multi-device',
    question: 'How many devices can one NIAC instance simulate?',
    answer:
      'Practically, dozens to a few hundred. Each device adds protocol handlers and timers, plus an entry in the daemon’s neighbor table. The bottleneck is usually the host CPU when SNMP polling is heavy or LLDP frequencies are short. For thousands of endpoints, split across multiple NIAC processes on different interfaces.',
    tags: ['scale', 'performance'],
  },
  {
    id: 'faq-deploy-prod',
    question: 'Should I run NIAC in production?',
    answer:
      'NIAC is a test tool, not production infrastructure. It’s safe to run on lab networks, dev VMs, and isolated subnets. Do NOT plug a NIAC instance into a live production LAN — STP participation, DHCP server emulation, and ARP advertisements can cause real outages. If you need production-style isolation, use a separate VLAN or air-gapped lab.',
    tags: ['production', 'safety'],
  },
  {
    id: 'faq-config-diff',
    question: 'How do I compare two configs?',
    answer:
      'In the web UI, open Compare & Merge (/config-diff), drop two YAML files into the panes, and see a side-by-side diff. On the CLI, run `niac config diff a.yaml b.yaml`. Both surface the same logical view: identical / added / removed / modified per device and per protocol block.',
    tags: ['diff', 'config'],
  },
  {
    id: 'faq-merge-configs',
    question: 'Can I merge two configs?',
    answer:
      'Yes — `niac config merge <base> <overlay> <output>` (CLI) or use the merge action in the web UI Compare & Merge page. Every section of both files is kept, and an overlay entry replaces the base entry with the same name. Useful for layering environment-specific tweaks on top of a shared baseline.',
    tags: ['merge', 'config'],
  },
  {
    id: 'faq-systemd',
    question: 'Is there a systemd service file?',
    answer:
      'Yes. The .deb and .rpm packages install `/etc/systemd/system/niac.service`. Enable with `sudo systemctl enable --now niac`. The service runs `niac daemon` as the `niac` user; the first sign-in asks for the setup code in `/var/lib/niac/.niac/auth-setup/setup-code`, and the setup page names the file.',
    tags: ['systemd', 'packaging'],
  },
  {
    id: 'faq-prometheus',
    question: 'How do I scrape NIAC metrics with Prometheus?',
    answer:
      'NIAC exposes Prometheus-format metrics at `/metrics` on the daemon’s HTTPS listener, including per-protocol counters, per-device gauges, and runtime stats. Configure Prometheus for the daemon certificate and bearer token when authentication is enabled.',
    tags: ['prometheus', 'metrics', 'observability'],
  },
  {
    id: 'faq-update',
    question: 'How do I update NIAC?',
    answer:
      'Linux: `sudo apt install niac` or `sudo dnf upgrade niac` against the project’s package repo. macOS: `brew upgrade niac` if installed via the Homebrew tap, else download a .pkg from GitHub releases. Always re-run `niac validate` against your configs after an update — schema can evolve between minor versions.',
    tags: ['install', 'upgrade'],
  },
  {
    id: 'faq-walk-files',
    question: 'Where do I get realistic SNMP walk files?',
    answer:
      'Three sources. (1) Walk a real device you own with `snmpwalk -v 2c -c public DEVICE > device.walk`. (2) Use the walks that come with NIAC (`niac list walks`). (3) Install a content bundle: `niac content install --bundle <file>`. On Linux, the niac-content package of a NIAC release installs one.',
    tags: ['snmp', 'walk', 'examples'],
  },
  {
    id: 'faq-ports',
    question: 'What ports does NIAC use?',
    answer:
      'On the wire, whichever simulated protocols are enabled (UDP/53 DNS, UDP/67-68 DHCP, UDP/137-138 NetBIOS, UDP/161-162 SNMP, TCP/21 FTP, TCP/80 HTTP, TCP/5201 iperf3, multicast for LLDP/CDP/STP). The host HTTPS service uses 8445 by default for the web UI, REST API, SSE, and Prometheus metrics.',
    tags: ['ports', 'network'],
  },
  {
    id: 'faq-multi-ip',
    question: 'Can one device have multiple IPs?',
    answer:
      'Yes. `devices[].ips` is a list — add as many IPv4 and IPv6 addresses as you want. NIAC will ARP / ND for all of them and answer ICMP on each. Useful for modeling secondary subnets, loopback IPs, and dual-stack.',
    tags: ['ip', 'multi-ip', 'ipv6'],
  },
];

// ---------------------------------------------------------------------------
// Convenience re-exports for the existing HelpDrawer code path
// ---------------------------------------------------------------------------

/** Existing FEATURES export name preserved. */
export const FEATURES = features;
/** Existing SHORTCUTS export name preserved. */
export const SHORTCUTS = shortcuts;
