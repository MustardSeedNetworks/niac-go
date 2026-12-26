package converter

import (
	"errors"

	"gopkg.in/yaml.v3"
)

// VLANTag is a segment VLAN tag. It accepts both YAML strings ("untagged",
// "200") and bare integers (200), so a config author can write `tag: 200`
// unquoted or `tag: untagged`. The raw scalar text is preserved for the loader
// to interpret.
type VLANTag string

// UnmarshalYAML reads the raw scalar so an int or a string tag both work.
func (t *VLANTag) UnmarshalYAML(node *yaml.Node) error {
	*t = VLANTag(node.Value)

	return nil
}

// Sentinel errors for converter.
var (
	ErrInvalidLoopTimeFormat   = errors.New("invalid LoopTime format")
	ErrInvalidScaleTimeFormat  = errors.New("invalid ScaleTime format")
	ErrInvalidVlanFormat       = errors.New("invalid Vlan format")
	ErrDeviceMissingMAC        = errors.New("device missing MAC address")
	ErrDeviceMACSourceConflict = errors.New(
		"device must use either mac or vendor identity, not both",
	)
	ErrAddMibMissingOID           = errors.New("AddMib missing OID")
	ErrAddMibMissingType          = errors.New("AddMib missing type")
	ErrCapturePlaybackMissingFile = errors.New("CapturePlayback missing file name")
)

// Parser constants for field counts and lengths.
const (
	addMibQuotedArgs       = 3  // number of quoted args in AddMib directive
	minRegexMatchParts     = 2  // minimum parts from regex match
	ttlFieldCount          = 3  // TTL has ttl, ip, mask
	routerFieldCount       = 2  // Router has address, preference
	addMibFieldCount       = 3  // AddMib has OID, type, value
	communityIncludeFields = 2  // CommunityInclude has community, walkfile
	dnsPartsWithTTL        = 3  // DNS record with TTL
	dnsPartsWithRCode      = 4  // DNS record with RCode
	macAddressRawLen       = 12 // MAC address hex chars (XXXXXXXXXXXX)
)

// Config represents the YAML configuration structure.
type Config struct {
	// IncludePath is a directory the loader searches for files referenced by
	// relative path elsewhere in this config (walk files, capture files).
	// Relative to the config file's own directory when itself relative.
	IncludePath string `yaml:"include_path,omitempty"`

	// CapturePlaybacks replays a recorded PCAP alongside the simulated
	// devices. At most one entry: the runtime plays exactly one capture
	// (config.Config.CapturePlayback, one engine in the replay controller).
	// The schema kept the shape of a list, so extra entries were dropped on
	// load and deleted from disk on the next save. Refuse them instead.
	CapturePlaybacks []CapturePlayback `yaml:"capture_playbacks,omitempty" validate:"omitempty,max=1,dive"`

	// BehaviorTimelines are saved, repeatable sequences of runtime phases
	// that drive traffic and faults on a schedule after the session starts.
	// Up to 64 timelines; they run concurrently.
	BehaviorTimelines []BehaviorTimeline `yaml:"behavior_timelines,omitempty" validate:"omitempty,max=64,dive"`

	// DiscoveryProtocols sets the fleet-wide default for LLDP, CDP, EDP and
	// FDP advertisement. A device's own lldp/cdp/edp/fdp block overrides it.
	DiscoveryProtocols *DiscoveryProtocols `yaml:"discovery_protocols,omitempty"`

	// Devices is the simulated device set served as a single untagged
	// segment. Mutually exclusive with `segments`: when segments is present,
	// this must be empty.
	Devices []Device `yaml:"devices" validate:"omitempty,dive"`

	// Segments binds independent device sets to VLAN tags for multi-VLAN
	// playback (ADR 0008). When present, each segment is served as its own
	// isolated network (own IP space) on its tag, and top-level `devices` must
	// be empty. When absent, `devices` is served as a single untagged segment —
	// today's flat behavior.
	Segments []Segment `yaml:"segments,omitempty" validate:"omitempty,dive"`

	// Networks declares the routed IPv4 networks devices attach to. An
	// interface naming one in its `network` field must carry an `address`
	// written as a prefix (10.10.0.5/24), not a bare address.
	Networks []Network `yaml:"networks,omitempty" validate:"omitempty,dive"`

	// Attachments bind this config's virtual networks to the deployment's
	// host-side interfaces. Preflight rejects an attachment naming a network
	// this config does not declare, or a host interface the daemon's
	// attachment policy does not permit.
	Attachments []LogicalAttachment `yaml:"attachments,omitempty" validate:"omitempty,dive"`
}

// Network declares one internal routed IPv4 network.
type Network struct {
	// Name is how interfaces and attachments refer to this network. Unique
	// within the config.
	Name string `yaml:"name" validate:"required"`

	// Subnet is the network in CIDR form, for example 10.10.0.0/24. Every
	// interface address on this network must fall inside it, and a DHCP pool
	// served onto it must sit within the same subnet.
	Subnet string `yaml:"subnet" validate:"required,cidr"`

	// SubnetV6 is the network's optional IPv6 prefix, for example
	// 2001:db8:10::/64, beside its IPv4 subnet. Interfaces on this network
	// may then carry an `address_v6` inside it.
	SubnetV6 string `yaml:"subnet_v6,omitempty" validate:"omitempty,cidrv6"`

	// VirtualVLAN tags this network's frames with a VLAN id, 1..4094, when
	// the network is served on a trunk. Omit for untagged.
	VirtualVLAN int `yaml:"virtual_vlan,omitempty" validate:"omitempty,gte=1,lte=4094"`
}

// LogicalAttachment says where a session's binding lands inside the scenario:
// on a whole network (`connect`) or on a pool of free ports (`at`).
type LogicalAttachment struct {
	// Name labels this attachment. It is what a session's binding selects the
	// attachment by at start time, not a network name — a binding naming an
	// attachment this config does not declare is reported as
	// `unknown_attachment`.
	Name string `yaml:"name" validate:"required"`

	// Connect is the `networks[].name` this attachment exposes to the host.
	// Whether the host interface may actually carry it is decided at start
	// against the daemon's attachment policy, which reports
	// `attachment_policy_denied` or `host_interface_unavailable`;
	// `niac validate` has no host binding and cannot check those.
	//
	// Exactly one of `connect` and `at` is set. A network-scoped attachment
	// cannot say where on that network the tester appears, which is what `at`
	// exists for.
	Connect string `yaml:"connect,omitempty"`

	// At places the attachment on a pool of free switch ports instead of on a
	// network. LLDP is link-local, so the neighbour a tester reports is the
	// device at the other end of its cable -- a network-scoped attachment gets
	// that adjacency wrong by construction.
	//
	// Each entry is one switch and its spare ports. A pool may span several
	// switches, so a pin can move a tester from one access switch to another
	// on the running session.
	At []AttachmentPort `yaml:"at,omitempty" validate:"omitempty,max=64,dive"`

	// Pins fix one client MAC to one port in the pool. Without a pin a client
	// takes whichever free port the runtime assigns it.
	Pins []AttachmentPin `yaml:"pins,omitempty" validate:"omitempty,max=64,dive"`
}

// AttachmentPort is the part of an attachment's pool that one device carries.
type AttachmentPort struct {
	// Device is the `devices[].name` carrying the pool.
	Device string `yaml:"device" validate:"required"`

	// Ports are `interfaces[].name` values on that device. Each must be free:
	// a port already named by a `trunk_ports` entry is carrying a link, not
	// waiting for a tester.
	Ports []string `yaml:"ports" validate:"required,max=64"`
}

// AttachmentPin fixes one client to one port -- "this CyberScope is always
// sw2 Gi1/0/1".
type AttachmentPin struct {
	// MAC is the client's hardware address.
	MAC string `yaml:"mac" validate:"required,mac"`

	// Device is the `devices[].name` carrying the pinned port. It must be one
	// of the pool's devices.
	Device string `yaml:"device" validate:"required"`

	// Interface is the `interfaces[].name` this client always appears on. It
	// must be one of the pool's ports.
	Interface string `yaml:"interface" validate:"required"`
}

// Segment binds a device set to a VLAN tag for multi-VLAN playback. Exactly one
// of Devices (inline) or Config (a path to a config file) is set.
type Segment struct {
	// Tag is "untagged" (the native VLAN) or a VLAN id in 1..4094.
	Tag VLANTag `yaml:"tag" validate:"required"`

	// Devices is an inline device set for this segment.
	Devices []Device `yaml:"devices,omitempty" validate:"omitempty,dive"`
	// Config is a path to a config file whose devices form this segment,
	// relative to this file. Its behavior timelines, discovery defaults and
	// capture join this scenario's own. A file that declares networks,
	// attachments or segments is refused. Mutually exclusive with Devices.
	Config string `yaml:"config,omitempty"`
}

// DiscoveryProtocols configures discovery protocol behavior.
type DiscoveryProtocols struct {
	// LLDP sets the fleet-wide default for IEEE 802.1AB advertisement.
	LLDP *ProtocolConfig `yaml:"lldp,omitempty"`

	// CDP sets the fleet-wide default for Cisco Discovery Protocol.
	CDP *ProtocolConfig `yaml:"cdp,omitempty"`

	// EDP sets the fleet-wide default for Extreme Discovery Protocol.
	EDP *ProtocolConfig `yaml:"edp,omitempty"`

	// FDP sets the fleet-wide default for Foundry Discovery Protocol.
	FDP *ProtocolConfig `yaml:"fdp,omitempty"`
}

// ProtocolConfig configures a discovery protocol.
type ProtocolConfig struct {
	// Enabled turns the protocol on, or off, for every device that does not
	// override it with its own block.
	Enabled bool `yaml:"enabled"`

	// Interval is the advertisement interval in seconds. Omit for the
	// protocol's own default: 15 for LLDP and CDP, 30 for EDP, 60 for FDP.
	Interval int `yaml:"interval,omitempty" validate:"omitempty,gte=1,lte=3600"`
}

// CapturePlayback represents PCAP playback configuration.
type CapturePlayback struct {
	// FileName is the pcap or pcapng file to replay. A relative path is
	// relative to this config file, not to `include_path`.
	FileName string `yaml:"file_name" validate:"required"`

	// LoopTime is the milliseconds from the start of one replay to the start
	// of the next. 0 replays the file once.
	LoopTime int `yaml:"loop_time,omitempty" validate:"omitempty,gte=0"`

	// ScaleTime multiplies the capture's inter-packet gaps: 2.0 replays at
	// half speed, 0.5 at double. Omit or 0 replays at the recorded rate.
	ScaleTime float64 `yaml:"scale_time,omitempty" validate:"omitempty,gte=0"`
}

// Device represents a network device.
type Device struct {
	// Name is the device's identity across the config: behaviour phases,
	// trunk_ports.remote_device and the topology graph all refer to it.
	// Unique within the config, and read-only once the device exists — the
	// daemon takes a device's name from the URL, so renaming through the
	// editor is not supported.
	Name string `yaml:"name,omitempty"`

	// Type selects the device persona: which MIBs it serves, which icon the
	// topology draws and how a scanner classifies it. Note the authored
	// spelling: the vocabulary hyphenates, so `voip-phone` and
	// `layer3-switch` are accepted and their underscored forms are not. An
	// access point is `ap` or `access-point`, never `access_point`.
	Type string `yaml:"type,omitempty" validate:"omitempty,oneof=router switch layer3-switch ap access-point firewall server host workstation iot printer voip-phone"`

	// MAC is the device's explicit base MAC address (aa:bb:cc:dd:ee:ff).
	// Mutually exclusive with `vendor`: set one or the other, never both.
	MAC string `yaml:"mac,omitempty" validate:"omitempty,mac"`

	// Vendor derives the MAC from a vendor OUI instead of stating one.
	// Mutually exclusive with `mac`. Set `mac_suffix` alongside it: without a
	// suffix every device of the same vendor collides on the same address,
	// ending :00:00:00.
	Vendor string `yaml:"vendor,omitempty"`

	// MACSuffix is the per-device low 24 bits appended to the vendor OUI,
	// 0..16777215. Required in practice whenever `vendor` is used more than
	// once.
	MACSuffix uint32 `yaml:"mac_suffix,omitempty" validate:"lte=16777215"`

	// IPs are the device's addresses as bare IPs (10.10.0.5), used when the
	// device is not modelled through `interfaces` and `networks`. Interface
	// addresses use a prefix instead.
	IPs []string `yaml:"ips,omitempty" validate:"omitempty,dive,ip"`

	// VLAN is the access VLAN, 1..4094, for a device served on a trunk
	// without its own interface list.
	VLAN int `yaml:"vlan,omitempty" validate:"omitempty,gte=1,lte=4094"`

	// MapToIP answers for this additional address as well, so one simulated
	// device can respond on a second IP.
	MapToIP string `yaml:"map_to_ip,omitempty" validate:"omitempty,ip"`

	// Babble makes the device emit unsolicited background chatter, so a
	// passive scanner sees it without probing.
	Babble bool `yaml:"babble,omitempty"`

	// TTL configures ICMP TTL expiry so the device appears as a traceroute
	// hop. It is an object (ttl / ip / mask), not a bare integer — a plain
	// `ttl: 64` is rejected. The per-packet IP TTL lives in
	// `os_fingerprint.ttl`.
	TTL *TTLConfig `yaml:"ttl,omitempty"`

	// SnmpAgent serves SNMP for this device, from a walk file and/or
	// individual OID overrides.
	SnmpAgent *SnmpAgent `yaml:"snmp_agent,omitempty"`

	// Dhcp makes the device a DHCP server. Its pool must sit inside a routed
	// network this config declares, or preflight rejects the config.
	Dhcp *DhcpServer `yaml:"dhcp,omitempty"`

	// DNS makes the device a DNS server. Its records key the address as `ip`,
	// not `address`.
	DNS *DNSServer `yaml:"dns,omitempty"`

	// Lldp overrides the fleet-wide `discovery_protocols.lldp` for this
	// device and carries its advertised strings.
	Lldp *LldpConfig `yaml:"lldp,omitempty"`

	// Cdp overrides the fleet-wide `discovery_protocols.cdp` for this device.
	Cdp *CdpConfig `yaml:"cdp,omitempty"`

	// Edp overrides the fleet-wide `discovery_protocols.edp` for this device.
	Edp *EdpConfig `yaml:"edp,omitempty"`

	// Fdp overrides the fleet-wide `discovery_protocols.fdp` for this device.
	Fdp *FdpConfig `yaml:"fdp,omitempty"`

	// Stp makes the device participate in spanning tree, so a scanner sees
	// bridge priorities and a root election.
	Stp *StpConfig `yaml:"stp,omitempty"`

	// Poe supplies PoE to the devices behind this one's ports, which a tester
	// reads as POWER-ETHERNET-MIB.
	Poe *PoeConfig `yaml:"poe,omitempty"`

	// Wifi gives the device's radios the SSID, BSSID, band, channel and
	// transmit power an NMS reads as IEEE802dot11-MIB.
	Wifi *WifiConfig `yaml:"wifi,omitempty"`

	// HTTP serves a web listener with author-defined endpoints, which is what
	// makes a device identifiable as a server or an appliance.
	HTTP *HTTPConfig `yaml:"http,omitempty"`

	// Ftp serves an FTP listener with a banner and optional accounts.
	Ftp *FtpConfig `yaml:"ftp,omitempty"`

	// Netbios answers NetBIOS name queries, which is how Windows-facing
	// scanners name a host. Names are capped at 15 characters.
	Netbios *NetbiosConfig `yaml:"netbios,omitempty"`

	// Mdns publishes the device and its services over multicast DNS, the way
	// Bonjour and Avahi announce a printer or a camera.
	Mdns *MdnsConfig `yaml:"mdns,omitempty"`

	// Snmpv3 adds USM users for authenticated, optionally encrypted SNMP.
	// Independent of `snmp_agent`, which serves v1/v2c.
	Snmpv3 *Snmpv3Config `yaml:"snmpv3,omitempty"`

	// Icmp configures ping and IPv4 router advertisement behaviour.
	Icmp *IcmpConfig `yaml:"icmp,omitempty"`

	// Icmpv6 configures IPv6 ping, neighbour discovery and router
	// advertisement behaviour.
	Icmpv6 *Icmpv6Config `yaml:"icmpv6,omitempty"`

	// Dhcpv6 makes the device a DHCPv6 server for clients on its networks.
	Dhcpv6 *Dhcpv6Config `yaml:"dhcpv6,omitempty"`

	// OSFingerprint shapes the device's TCP/IP stack and service banners so a
	// fingerprinting scanner identifies the intended operating system.
	OSFingerprint *OSFingerprintConfig `yaml:"os_fingerprint,omitempty"`

	// SSH serves an authenticated vendor-like CLI. With no account it still
	// answers key exchange and refuses every login. The password is never
	// written in the config: `password_env` names an environment variable
	// that must be set in the daemon's environment, or the device cannot
	// start.
	SSH *SSHConfig `yaml:"ssh,omitempty"`

	// SIP answers SIP OPTIONS with the authored User-Agent, so a scanner
	// identifies a phone as a phone.
	SIP *SIPConfig `yaml:"sip,omitempty"`

	// ONVIF answers a WS-Discovery Probe with a ProbeMatch naming the
	// camera, so a video management system or scanner finds it as one.
	ONVIF *ONVIFConfig `yaml:"onvif,omitempty"`

	// Services opens TCP ports over IPv4 that need no settings of their own: https 443,
	// ldap 389, ldaps 636, mssql 1433, mysql 3306, opcua 4840, postgresql
	// 5432, rtsp 554 and smb 445. A port that is not listed is closed, like
	// that of any other service the device does not have. Port 80 follows the
	// `http` block.
	Services []string `yaml:"services,omitempty"`

	// JetDirect accepts raw print jobs on TCP 9100 and, with a PJL ID,
	// answers the PJL status queries a scanner identifies a printer by.
	JetDirect *JetDirectConfig `yaml:"jetdirect,omitempty"`

	// DICOM answers association and C-ECHO on TCP 104 and 11112, the check
	// a PACS and the imaging modalities sending to it run against each other.
	DICOM *DICOMConfig `yaml:"dicom,omitempty"`

	// HL7 acknowledges messages framed in MLLP on TCP 2575, the check an
	// interface engine runs against the clinical systems it feeds.
	HL7 *HL7Config `yaml:"hl7,omitempty"`

	// Modbus answers register reads on TCP 502, the polling a SCADA master,
	// historian or HMI runs against a controller on the plant floor.
	Modbus *ModbusConfig `yaml:"modbus,omitempty"`

	// EtherNetIP answers List Identity on TCP and UDP 44818, the query a
	// commissioning tool or an asset inventory names a controller by.
	EtherNetIP *EtherNetIPConfig `yaml:"ethernet_ip,omitempty"`

	// Syslog sends this device's link and fault events to RFC 5424
	// collectors.
	Syslog *SyslogConfig `yaml:"syslog,omitempty"`

	// FlowExport sends this device's interface traffic as NetFlow v9 or IPFIX
	// flows to collectors.
	FlowExport *FlowExportConfig `yaml:"flow_export,omitempty"`

	// Dot1X makes this switch ask for an 802.1X sign-in on the ports it names.
	Dot1X *Dot1XConfig `yaml:"dot1x,omitempty"`

	// RADIUS makes this device the server that decides 802.1X sign-ins.
	RADIUS *RADIUSConfig `yaml:"radius,omitempty"`

	// IPerf3 serves iperf3 TCP throughput tests: forward, and reverse paced
	// at the authored download rate.
	IPerf3 *IPerf3Config `yaml:"iperf3,omitempty"`

	// Reflector makes the device a NetAlly-style UDP reflector endpoint for
	// TrueSpeed and performance tests. Presence enables it; there is no
	// separate enable flag.
	Reflector *ReflectorConfig `yaml:"reflector,omitempty"`

	// Interfaces declares the device's ports: addresses, speeds, status and
	// the network each one attaches to. This is what IF-MIB reports and what
	// behaviour phases target by name.
	Interfaces []Interface `yaml:"interfaces,omitempty" validate:"omitempty,dive"`

	// Faults are the device-service conditions this device starts in.
	Faults []DeviceFault `yaml:"faults,omitempty" validate:"omitempty,max=16,dive"`

	// Routes are static IPv4 routes this device advertises and forwards on.
	Routes []Route `yaml:"routes,omitempty" validate:"omitempty,dive"`

	// TrunkPorts declare the VLAN-tagged links to neighbouring devices. This
	// is how topology edges are authored — there is no separate `links`
	// section; an edge exists because a trunk port names a `remote_device`.
	TrunkPorts []TrunkPort `yaml:"trunk_ports,omitempty"`

	// PortChannels bundle member interfaces into a LAG. They draw no edge on
	// their own: a trunk_port whose `interface` is "port-channel<id>" is what
	// surfaces the link.
	PortChannels []PortChannel `yaml:"port_channels,omitempty"`

	// Properties is a free-form vendor-metadata block used by the
	// vendor template pack (cmd/niac/templates/vendor-templates) to
	// carry vendor / model / OS / port-config strings into the
	// device list. Keys are author-defined; consumers treat unknown
	// keys as informational. The loader's own derived keys (vlan,
	// custom_mibs_count) are not authored here.
	Properties map[string]string `yaml:"properties,omitempty"`
}

// Interface represents configured metadata for a device interface.
type Interface struct {
	// Name is the port name, for example GigabitEthernet0/1 or eth0.
	// Behaviour phases and trunk ports target the interface by this name.
	Name string `yaml:"name"`

	// Type is the IF-MIB interface type reported for this port.
	Type string `yaml:"type,omitempty" validate:"omitempty,oneof=ethernet ieee80211 l2vlan l3ipvlan loopback tunnel other"`

	// Network is the `networks[].name` this port attaches to. When set, the
	// port's `address` must be written as a prefix and must fall inside that
	// network's subnet.
	Network string `yaml:"network,omitempty"`

	// Address is the port's IPv4 address, written as a prefix
	// (10.10.0.5/24) — a bare address is rejected. When `network` is set the
	// address must fall inside that network's subnet and carry the same
	// prefix length; a /32 host address on a /24 network is refused.
	Address string `yaml:"address,omitempty" validate:"omitempty,cidr"`

	// AddressV6 is the port's optional IPv6 address, written as a prefix
	// (2001:db8:10::5/64), beside its IPv4 `address`. It needs a `network`
	// with a `subnet_v6`, must fall inside it and carry the same prefix
	// length.
	AddressV6 string `yaml:"address_v6,omitempty" validate:"omitempty,cidrv6"`

	// DHCPRelay is the DHCP server this routed port relays its network's
	// client broadcasts to (`ip helper-address`). The server must hold a
	// `dhcp.scopes` pool inside this port's network.
	DHCPRelay string `yaml:"dhcp_relay,omitempty" validate:"omitempty,ipv4" jsonschema:"format=ipv4"`

	// MTU is the port's MTU in bytes, 576..1000000.
	MTU int `yaml:"mtu,omitempty" validate:"omitempty,gte=576,lte=1000000"`

	// Speed is the port's nominal speed in Mbps, reported through IF-MIB.
	Speed int `yaml:"speed,omitempty"`

	// Duplex is the port's duplex mode.
	Duplex string `yaml:"duplex,omitempty" validate:"omitempty,oneof=full half"`

	// AdminStatus is the configured state of the port (ifAdminStatus).
	AdminStatus string `yaml:"admin_status,omitempty" validate:"omitempty,oneof=up down testing"`

	// OperStatus is the observed state of the port (ifOperStatus). A link
	// fault drives this down at runtime.
	OperStatus string `yaml:"oper_status,omitempty" validate:"omitempty,oneof=up down testing"`

	// Description is the port's ifAlias text, as a switch's port description.
	Description string `yaml:"description,omitempty"`

	// InUtilization is the steady-state inbound utilization percentage,
	// 0..100, before any behaviour phase changes it.
	InUtilization float64 `yaml:"in_utilization,omitempty" validate:"omitempty,gte=0,lte=100"`

	// OutUtilization is the steady-state outbound utilization percentage,
	// 0..100, before any behaviour phase changes it.
	OutUtilization float64 `yaml:"out_utilization,omitempty" validate:"omitempty,gte=0,lte=100"`

	// VLANs are the VLAN ids carried on this port when it is a switch port.
	VLANs []int `yaml:"vlans,omitempty"`

	// Faults are the conditions this interface starts in. They are armed before
	// the simulation serves anything, so a scenario can describe a network that
	// is already broken rather than one that breaks on a schedule.
	Faults []InterfaceFault `yaml:"faults,omitempty" validate:"omitempty,max=16,dive"`
}

// InterfaceFault is one authored interface condition. Scope is structural: a
// fault listed under an interface is interface-scoped, so nothing has to name
// the interface again and a device-service outcome cannot be written here.
type InterfaceFault struct {
	// Type is the interface fault to arm.
	Type string `yaml:"type" validate:"required,oneof=fcs_errors packet_discards interface_errors high_utilization link_down poe_loss"`

	// Value is the rate, 1..100. Omit it for link_down and poe_loss: a dead
	// link has no magnitude, and a number there would imply one.
	Value *int `yaml:"value,omitempty" validate:"omitempty,gte=1,lte=100"`
}

// DeviceFault is one authored device-service condition. A service outage has no
// interface to be keyed by, which is why it is listed on the device.
type DeviceFault struct {
	// Type is the device fault to arm.
	Type string `yaml:"type" validate:"required,oneof=dhcp_no_offer dns_nxdomain dns_timeout latency cpu_percent memory_percent disk_percent captive_portal"`

	// Value is the rate, or for latency the delay in milliseconds. The ceiling
	// is the fault's own: 100 for a rate, 60000 for latency.
	Value *int `yaml:"value,omitempty" validate:"omitempty,gte=1,lte=60000"`
}

// Route declares a static route through a named device interface.
type Route struct {
	// Destination is the target network in CIDR form, for example
	// 10.20.0.0/24 or 2001:db8:30::/48. Use 0.0.0.0/0 or ::/0 for a default
	// route.
	Destination string `yaml:"destination" validate:"required,cidr"`

	// Via is the `name` of the local interface the route leaves by.
	Via string `yaml:"via" validate:"required"`

	// NextHop is the gateway's bare address, of the destination's family — an
	// address, not a prefix. An IPv6 next hop is a peer's address_v6.
	NextHop string `yaml:"next_hop" validate:"required,ip_addr"`
}

// TrunkPort declares a VLAN-tagged trunk link to a neighbouring device.
// The remote_device field is what BuildTopology uses to draw an edge
// between two devices on the topology graph.
type TrunkPort struct {
	// Interface is the local port carrying the trunk, matching an
	// `interfaces[].name`, or "port-channel<id>" for a LAG.
	Interface string `yaml:"interface"`

	// VLANs are the tagged VLAN ids the trunk carries. A port with no VLANs
	// and no native VLAN is an access port, not a trunk.
	VLANs []int `yaml:"vlans,omitempty"`

	// NativeVLAN is the untagged VLAN on this trunk.
	NativeVLAN int `yaml:"native_vlan,omitempty"`

	// RemoteDevice is the `name` of the device at the far end. This is what
	// draws the topology edge; without it the port is a stub.
	RemoteDevice string `yaml:"remote_device,omitempty"`

	// RemoteInterface is the far-end port name, used to label the edge.
	RemoteInterface string `yaml:"remote_interface,omitempty"`

	// FDBOnly records the neighbour in the forwarding database without
	// drawing a topology edge, for a device seen but not linked.
	FDBOnly bool `yaml:"fdb_only,omitempty"`
}

// PortChannel declares a Link Aggregation (LACP) bundle. Doesn't
// produce topology edges on its own — trunk_ports referencing
// "port-channel<id>" as their interface are what surface edges.
type PortChannel struct {
	// ID is the channel number; a trunk port refers to the bundle as
	// "port-channel<id>".
	ID int `yaml:"id"`

	// Members are the `interfaces[].name` values bundled into the channel.
	Members []string `yaml:"members,omitempty"`

	// Mode is the LACP mode, for example active, passive or on.
	Mode string `yaml:"mode,omitempty"`
}

// Parser handles parsing Java DSL format.
type Parser struct {
	lines   []string
	pos     int
	verbose bool
}

// maxInputFileSize is the maximum allowed input file size (10 MB).
const maxInputFileSize = 10 * 1024 * 1024
