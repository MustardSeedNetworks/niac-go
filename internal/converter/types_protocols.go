package converter

// TTLConfig configures ICMP TTL timeout behavior (traceroute simulation).
// It is an object, not a bare integer: `ttl: 64` on a device is rejected.
type TTLConfig struct {
	// TTL is the hop count at which this device answers with ICMP time
	// exceeded, placing it at that position in a traceroute.
	TTL int `yaml:"ttl,omitempty"`

	// IP is the source address the time-exceeded message comes from.
	IP string `yaml:"ip,omitempty"`

	// Mask is the netmask paired with IP when the hop answers for a range.
	Mask string `yaml:"mask,omitempty"`
}

// DhcpServer represents DHCP server configuration.
type DhcpServer struct {
	// ClientLeases are fixed reservations handed to matching clients.
	ClientLeases []DhcpLease `yaml:"client_leases,omitempty" validate:"omitempty,dive"`

	// SubnetMask is option 1, a contiguous IPv4 mask offered to clients.
	SubnetMask string `yaml:"subnet_mask,omitempty" validate:"omitempty,ipv4" jsonschema:"format=ipv4"`

	// Router is option 3, the default gateway offered to clients.
	Router string `yaml:"router,omitempty" validate:"omitempty,ipv4" jsonschema:"format=ipv4"`

	// DomainNameServers is option 6, the DNS servers offered to clients in
	// the order a client tries them: the primary first, then the secondary.
	// At most eight, each listed once.
	DomainNameServers []string `yaml:"domain_name_servers,omitempty" validate:"omitempty,max=8,unique,dive,ipv4"`

	// NextServerIP is the siaddr field, the TFTP server a booting client
	// should fetch its image from.
	NextServerIP string `yaml:"next_server_ip,omitempty" validate:"omitempty,ipv4" jsonschema:"format=ipv4"`

	// ServerIdentifier is option 54, this server's own address.
	ServerIdentifier string `yaml:"server_identifier,omitempty" validate:"omitempty,ipv4" jsonschema:"format=ipv4"`

	// PoolStart is the first address of the dynamic pool. The pool must sit
	// inside a routed network this config declares, or preflight rejects it.
	// Supply both IPv4 endpoints, with PoolStart no greater than PoolEnd.
	PoolStart string `yaml:"pool_start,omitempty" validate:"required_with=PoolEnd,omitempty,ipv4" jsonschema:"format=ipv4"`

	// PoolEnd is the last address of the dynamic pool.
	PoolEnd string `yaml:"pool_end,omitempty" validate:"required_with=PoolStart,omitempty,ipv4" jsonschema:"format=ipv4"`

	// NTPServers is option 42, the NTP servers offered to clients.
	NTPServers []string `yaml:"ntp_servers,omitempty" validate:"omitempty,dive,ipv4"`

	// DomainSearch is option 119, the domain search list.
	DomainSearch []string `yaml:"domain_search,omitempty"`

	// TFTPServerName is option 66, the boot server name.
	TFTPServerName string `yaml:"tftp_server_name,omitempty"`

	// BootfileName is option 67, the boot file a client should request.
	BootfileName string `yaml:"bootfile_name,omitempty"`

	// VendorSpecific is option 43, vendor-specific information as a hex
	// string.
	VendorSpecific string `yaml:"vendor_specific,omitempty"`

	// SNTPServersV6 is DHCPv6 option 31, the SNTP servers offered.
	SNTPServersV6 []string `yaml:"sntp_servers_v6,omitempty"`

	// NTPServersV6 is DHCPv6 option 56, the NTP servers offered.
	NTPServersV6 []string `yaml:"ntp_servers_v6,omitempty"`

	// SIPServersV6 is DHCPv6 option 22, the SIP servers offered.
	SIPServersV6 []string `yaml:"sip_servers_v6,omitempty"`

	// SIPDomainsV6 is DHCPv6 option 21, the SIP domain list offered.
	SIPDomainsV6 []string `yaml:"sip_domains_v6,omitempty"`

	// Scopes are the pools this server leases to networks it has no
	// interface on. A client there reaches the server only through a router
	// interface whose `dhcp_relay` names one of this server's addresses, and
	// the subnet mask offered is that network's own.
	Scopes []DhcpScope `yaml:"scopes,omitempty" validate:"omitempty,max=64,dive"`
}

// DhcpScope is one relayed pool of a DHCP server.
type DhcpScope struct {
	// PoolStart is the first address of the pool. The pool must sit inside one
	// routed network.
	PoolStart string `yaml:"pool_start" validate:"required,ipv4" jsonschema:"format=ipv4"`

	// PoolEnd is the last address of the pool, no lower than PoolStart.
	PoolEnd string `yaml:"pool_end" validate:"required,ipv4" jsonschema:"format=ipv4"`

	// Router is option 3 for this pool, the default gateway on its network.
	Router string `yaml:"router" validate:"required,ipv4" jsonschema:"format=ipv4"`
}

// DhcpLease represents a DHCP client lease.
type DhcpLease struct {
	// ClientIP is the address reserved for the matching client.
	ClientIP string `yaml:"client_ip" validate:"required,ipv4" jsonschema:"format=ipv4"`

	// MacAddrValue is the client MAC the reservation matches.
	MacAddrValue string `yaml:"mac_addr_value,omitempty"`

	// MacAddrMask masks MacAddrValue so a reservation can match a range of
	// MACs, such as a whole vendor OUI.
	MacAddrMask string `yaml:"mac_addr_mask,omitempty"`
}

// DNSServer represents DNS server configuration.
type DNSServer struct {
	// ForwardRecords are name-to-address (A) records this server answers.
	ForwardRecords []DNSRecord `yaml:"forward_records,omitempty" validate:"omitempty,dive"`

	// ReverseRecords are address-to-name (PTR) records this server answers.
	ReverseRecords []DNSRecord `yaml:"reverse_records,omitempty" validate:"omitempty,dive"`

	// Forwarders are the resolvers this server asks, in order, for a name it
	// holds no record for. A forwarder that is a simulated DNS server answers
	// from its own records inside the simulation; any other address is a real
	// upstream resolver, queried over the host's network.
	Forwarders []string `yaml:"forwarders,omitempty" validate:"omitempty,dive,ip"`
}

// DNSRecord represents a DNS A or PTR record.
type DNSRecord struct {
	// Name is the hostname, for example clinic-rtr-01.clinic.local.
	Name string `yaml:"name" validate:"required"`

	// IP is the record's address. The key is `ip`, not `address` — an
	// `address` key is rejected by the strict loader.
	IP string `yaml:"ip" validate:"required,ip"`

	// TTL is the record's time to live in seconds.
	TTL int `yaml:"ttl,omitempty" validate:"omitempty,gte=0"`

	// RCode answers this record with a DNS response code instead of the
	// address, 0..15 — 3 is NXDOMAIN, which is how a lookup failure is
	// authored.
	RCode int `yaml:"rcode,omitempty" validate:"omitempty,gte=0,lte=15"`
}

// LldpConfig represents LLDP discovery protocol configuration.
type LldpConfig struct {
	// Enabled advertises LLDP from this device, overriding the fleet-wide
	// `discovery_protocols.lldp`.
	Enabled bool `yaml:"enabled,omitempty"`

	// AdvertiseInterval is the seconds between advertisements. Omit for 15.
	AdvertiseInterval int `yaml:"advertise_interval,omitempty" validate:"omitempty,gte=1,lte=3600"`

	// TTL is the seconds a neighbour should hold this advertisement.
	TTL int `yaml:"ttl,omitempty"`

	// SystemDescription is the advertised system description TLV.
	SystemDescription string `yaml:"system_description,omitempty"`

	// PortDescription is the advertised port description TLV.
	PortDescription string `yaml:"port_description,omitempty"`

	// ChassisIDType selects which chassis ID subtype is advertised, for
	// example mac or local.
	ChassisIDType string `yaml:"chassis_id_type,omitempty"`

	// MED carries the TIA-1057 extensions a phone, camera or access point
	// advertises. Omit it and the device sends plain 802.1AB, which is what a
	// switch or router does.
	MED *LldpMedConfig `yaml:"med,omitempty"`
}

// LldpMedConfig represents the LLDP-MED (TIA-1057) extensions.
//
// A discovery tool reads these to tell a phone from a printer and to learn the
// voice VLAN an endpoint should use. Without them an IP phone is an anonymous
// endpoint, so a pack meant to look like a hospital shows a rack of unidentified
// MAC addresses instead.
type LldpMedConfig struct {
	// DeviceType is the MED device class: endpoint_class1 (generic),
	// endpoint_class2 (media), endpoint_class3 (communication device, such as a
	// phone), or network_connectivity for the switch side.
	DeviceType string `yaml:"device_type,omitempty" validate:"omitempty,oneof=endpoint_class1 endpoint_class2 endpoint_class3 network_connectivity"`

	// NetworkPolicies are the per-application VLAN, priority and DSCP
	// assignments the device advertises.
	NetworkPolicies []LldpMedNetworkPolicy `yaml:"network_policies,omitempty" validate:"omitempty,dive"`

	// Power is the extended power-via-MDI advertisement.
	Power *LldpMedPower `yaml:"power,omitempty"`

	// Inventory is the hardware inventory set.
	Inventory *LldpMedInventory `yaml:"inventory,omitempty"`
}

// LldpMedNetworkPolicy is one TIA-1057 Network Policy TLV.
type LldpMedNetworkPolicy struct {
	// Application is the traffic class the policy describes.
	Application string `yaml:"application" validate:"required,oneof=voice voice_signaling guest_voice guest_voice_signaling softphone_voice video_conferencing streaming_video video_signaling"`

	// Unknown marks the policy as not yet known to the endpoint, which is how a
	// phone asks the switch which VLAN to use.
	Unknown bool `yaml:"unknown,omitempty"`

	// Tagged reports whether the application's frames carry an 802.1Q tag.
	Tagged bool `yaml:"tagged,omitempty"`

	// VLANID is the VLAN the application uses. Zero with tagged false means the
	// port's untagged VLAN.
	VLANID int `yaml:"vlan_id,omitempty" validate:"omitempty,gte=0,lte=4094"`

	// Priority is the 802.1p user priority.
	Priority int `yaml:"priority,omitempty" validate:"omitempty,gte=0,lte=7"`

	// DSCP is the DiffServ code point.
	DSCP int `yaml:"dscp,omitempty" validate:"omitempty,gte=0,lte=63"`
}

// LldpMedPower is the TIA-1057 Extended Power-via-MDI TLV.
type LldpMedPower struct {
	// DeviceType is pse for the switch supplying power, pd for the powered
	// device drawing it.
	DeviceType string `yaml:"device_type,omitempty" validate:"omitempty,oneof=pse pd"`

	// Source is where the power comes from.
	Source string `yaml:"source,omitempty" validate:"omitempty,oneof=unknown primary backup pse local pse_local"`

	// Priority is how important this device's power is.
	Priority string `yaml:"priority,omitempty" validate:"omitempty,oneof=unknown critical high low"`

	// ValueTenthWatts is the power value in tenths of a watt, the TLV's own
	// unit, so a config value and a captured frame read the same.
	ValueTenthWatts int `yaml:"value_tenth_watts,omitempty" validate:"omitempty,gte=0,lte=1023"`
}

// LldpMedInventory is the TIA-1057 inventory set. An empty field is omitted
// from the advertisement rather than sent blank.
type LldpMedInventory struct {
	// HardwareRevision is the board or chassis revision the device reports.
	HardwareRevision string `yaml:"hardware_revision,omitempty"`

	// FirmwareRevision is the boot firmware version.
	FirmwareRevision string `yaml:"firmware_revision,omitempty"`

	// SoftwareRevision is the running software version.
	SoftwareRevision string `yaml:"software_revision,omitempty"`

	// SerialNumber is the unit serial number a discovery tool displays.
	SerialNumber string `yaml:"serial_number,omitempty"`

	// Manufacturer is the vendor name, for example "Cisco Systems".
	Manufacturer string `yaml:"manufacturer,omitempty"`

	// ModelName is the product model, for example "CP-8841".
	ModelName string `yaml:"model_name,omitempty"`

	// AssetID is the operator's own asset tag.
	AssetID string `yaml:"asset_id,omitempty"`
}

// CdpConfig represents CDP discovery protocol configuration.
type CdpConfig struct {
	// Enabled advertises CDP from this device, overriding the fleet-wide
	// `discovery_protocols.cdp`.
	Enabled bool `yaml:"enabled,omitempty"`

	// AdvertiseInterval is the seconds between advertisements. Omit for 15.
	AdvertiseInterval int `yaml:"advertise_interval,omitempty" validate:"omitempty,gte=1,lte=3600"`

	// Holdtime is the seconds a neighbour should hold this advertisement.
	Holdtime int `yaml:"holdtime,omitempty"`

	// Version is the CDP protocol version advertised, 1 or 2.
	Version int `yaml:"version,omitempty"`

	// SoftwareVersion is the advertised software version string.
	SoftwareVersion string `yaml:"software_version,omitempty"`

	// Platform is the advertised platform string, for example
	// "cisco WS-C3750X-48P".
	Platform string `yaml:"platform,omitempty"`

	// PortID is the advertised port identifier.
	PortID string `yaml:"port_id,omitempty"`
}

// EdpConfig represents EDP discovery protocol configuration.
type EdpConfig struct {
	// Enabled advertises EDP (Extreme) from this device.
	Enabled bool `yaml:"enabled,omitempty"`

	// AdvertiseInterval is the seconds between advertisements. Omit for 30.
	AdvertiseInterval int `yaml:"advertise_interval,omitempty" validate:"omitempty,gte=1,lte=3600"`

	// VersionString is the advertised software version, such as
	// "ExtremeXOS 30.7.1.4". EDP carries its number alone, in up to four
	// parts of 0 to 255.
	VersionString string `yaml:"version_string,omitempty"`

	// DisplayString is the advertised system display name.
	DisplayString string `yaml:"display_string,omitempty"`
}

// FdpConfig represents FDP discovery protocol configuration.
type FdpConfig struct {
	// Enabled advertises FDP (Foundry) from this device.
	Enabled bool `yaml:"enabled,omitempty"`

	// AdvertiseInterval is the seconds between advertisements. Omit for 60.
	AdvertiseInterval int `yaml:"advertise_interval,omitempty" validate:"omitempty,gte=1,lte=3600"`

	// Holdtime is the seconds a neighbour should hold this advertisement.
	Holdtime int `yaml:"holdtime,omitempty"`

	// SoftwareVersion is the advertised software version string.
	SoftwareVersion string `yaml:"software_version,omitempty"`

	// Platform is the advertised platform string.
	Platform string `yaml:"platform,omitempty"`

	// PortID is the advertised port identifier.
	PortID string `yaml:"port_id,omitempty"`
}

// StpConfig represents STP/RSTP/MSTP configuration.
type StpConfig struct {
	// Enabled makes the device participate in spanning tree.
	Enabled bool `yaml:"enabled,omitempty"`

	// BridgePriority is the bridge priority; the lowest value in the segment
	// wins the root election, and 0 is the lowest. Omit for 32768.
	BridgePriority *uint16 `yaml:"bridge_priority,omitempty" validate:"omitempty,oneof=0 4096 8192 12288 16384 20480 24576 28672 32768 36864 40960 45056 49152 53248 57344 61440"`

	// HelloTime is the seconds between BPDUs. Like the other two times it
	// applies to the whole tree when this device is the root; the other
	// bridges use the root's. Omit for 2.
	HelloTime uint16 `yaml:"hello_time,omitempty" validate:"omitempty,gte=1,lte=10" jsonschema:"minimum=1,maximum=10"`

	// MaxAge is the seconds a BPDU stays valid. Omit for 20.
	MaxAge uint16 `yaml:"max_age,omitempty" validate:"omitempty,gte=6,lte=40" jsonschema:"minimum=6,maximum=40"`

	// ForwardDelay is the seconds a port spends in listening and learning.
	// Omit for 15.
	ForwardDelay uint16 `yaml:"forward_delay,omitempty" validate:"omitempty,gte=4,lte=30" jsonschema:"minimum=4,maximum=30"`

	// Version is the protocol the device runs: stp (802.1D), rstp (802.1w) or
	// mstp (802.1s), whose connected bridges form one region without further
	// instances. Omit for stp.
	Version string `yaml:"version,omitempty" validate:"omitempty,oneof=stp rstp mstp"`
}

// PoeConfig models the device as a power-sourcing switch, which is what a
// tester reads out of POWER-ETHERNET-MIB when it asks how much of the budget a
// closet is using.
//
// Per-port draw is deliberately absent: it comes from the attached device's own
// LLDP-MED `pd` power advertisement, so a phone's consumption is authored once
// and both the frame a discovery tool decodes and the PSE table it walks agree.
type PoeConfig struct {
	// BudgetWatts is the power the PSE can supply across all its ports
	// (pethMainPsePower). Required when the block is present.
	BudgetWatts int `yaml:"budget_watts,omitempty"`

	// UsageThresholdPercent is the percentage of the budget at which the PSE
	// raises its usage alarm (pethMainPseUsageThreshold). Defaults to 80.
	UsageThresholdPercent int `yaml:"usage_threshold_percent,omitempty"`
}

// IcmpConfig represents ICMP/ICMPv4 configuration.
type IcmpConfig struct {
	// Enabled answers ICMP echo requests, which is what makes the device
	// pingable.
	Enabled bool `yaml:"enabled,omitempty"`

	// TTL is the IP TTL of every IPv4 packet the device sends when
	// `os_fingerprint.ttl` is unset.
	TTL uint8 `yaml:"ttl,omitempty"`

	// RateLimit caps replies per second; further requests are dropped.
	RateLimit int `yaml:"rate_limit,omitempty"`

	// AddressMaskReply is the mask answered to an ICMP address mask request.
	AddressMaskReply string `yaml:"address_mask_reply,omitempty"`

	// RouterAdvertisement makes the device announce itself as an IPv4 router.
	RouterAdvertisement *IcmpRouterAdvertisement `yaml:"router_advertisement,omitempty"`
}

// IcmpRouterAdvertisement configures IPv4 router advertisements.
type IcmpRouterAdvertisement struct {
	// Period is the seconds between advertisements.
	Period int `yaml:"period,omitempty"`

	// Lifetime is the seconds a client should consider the router valid.
	Lifetime int `yaml:"lifetime,omitempty"`

	// Routers are the advertised router entries.
	Routers []IcmpRouter `yaml:"routers,omitempty"`
}

// IcmpRouter represents an advertised router entry.
type IcmpRouter struct {
	// Address is the advertised router's IPv4 address.
	Address string `yaml:"address,omitempty"`

	// Preference is the advertised preference level; higher wins.
	Preference int `yaml:"preference,omitempty"`
}

// Icmpv6Config represents ICMPv6 configuration.
type Icmpv6Config struct {
	// Enabled answers ICMPv6 echo and neighbour solicitation.
	Enabled bool `yaml:"enabled,omitempty"`

	// HopLimit is the hop limit stamped on ICMPv6 replies.
	HopLimit uint8 `yaml:"hop_limit,omitempty"`

	// RateLimit caps replies per second.
	RateLimit int `yaml:"rate_limit,omitempty"`

	// RouterAdvertisement makes the device announce itself as an IPv6 router.
	RouterAdvertisement *Icmpv6RouterAdvertisement `yaml:"router_advertisement,omitempty"`
}

// Icmpv6RouterAdvertisement configures IPv6 router advertisements.
type Icmpv6RouterAdvertisement struct {
	// Period is the seconds between unsolicited advertisements to all-nodes;
	// 0 is RFC 4861's default of 600.
	Period int `yaml:"period,omitempty"`

	// CurHopLimit is the hop limit clients should adopt.
	CurHopLimit int `yaml:"cur_hop_limit,omitempty"`

	// Managed sets the M flag: clients should use DHCPv6 for addresses.
	Managed int `yaml:"managed,omitempty"`

	// Other sets the O flag: clients should use DHCPv6 for other
	// configuration only.
	Other int `yaml:"other,omitempty"`

	// Lifetime is the seconds this router stays a valid default.
	Lifetime int `yaml:"lifetime,omitempty"`

	// ReachableTime is the milliseconds a neighbour is assumed reachable.
	ReachableTime int `yaml:"reachable_time,omitempty"`

	// RetransTimer is the milliseconds between neighbour solicitations.
	RetransTimer int `yaml:"retrans_timer,omitempty"`

	// MTU is the link MTU advertised to clients.
	MTU int `yaml:"mtu,omitempty"`

	// PrefixInfo are the advertised prefixes clients autoconfigure from.
	PrefixInfo []Icmpv6PrefixInfo `yaml:"prefix_info,omitempty"`
}

// Icmpv6PrefixInfo represents IPv6 prefix info options.
type Icmpv6PrefixInfo struct {
	// PrefixLength is the advertised prefix length, typically 64.
	PrefixLength int `yaml:"prefix_length,omitempty"`

	// Onlink sets the L flag: the prefix is on-link.
	Onlink int `yaml:"onlink,omitempty"`

	// Auto sets the A flag: clients may autoconfigure from this prefix.
	Auto int `yaml:"auto,omitempty"`

	// ValidLifetime is the seconds the prefix stays valid.
	ValidLifetime int `yaml:"valid_lifetime,omitempty"`

	// PreferredLifetime is the seconds the prefix stays preferred.
	PreferredLifetime int `yaml:"preferred_lifetime,omitempty"`

	// Prefix is the advertised IPv6 prefix, for example 2001:db8:1::.
	Prefix string `yaml:"prefix,omitempty"`
}

// Dhcpv6Config represents DHCPv6 server configuration.
//
// Omit the block entirely when the device should not serve DHCPv6. An empty
// `dhcpv6: {}` is a configured server: it picks up the default lifetimes on
// the next load and the device acquires a DHCPv6 service it never authored.
type Dhcpv6Config struct {
	// Enabled serves DHCPv6.
	Enabled bool `yaml:"enabled,omitempty"`

	// Pools are the IPv6 address ranges handed out.
	Pools []Dhcpv6Pool `yaml:"pools,omitempty"`

	// PreferredLifetime is the seconds a lease stays preferred.
	PreferredLifetime uint32 `yaml:"preferred_lifetime,omitempty"`

	// ValidLifetime is the seconds a lease stays valid.
	ValidLifetime uint32 `yaml:"valid_lifetime,omitempty"`

	// Preference is the server preference, 0..255; a client prefers the
	// highest.
	Preference uint8 `yaml:"preference,omitempty"`

	// DNSServers are the DNS servers offered to clients.
	DNSServers []string `yaml:"dns_servers,omitempty"`

	// DomainList is the domain search list offered to clients.
	DomainList []string `yaml:"domain_list,omitempty"`

	// SNTPServers are the SNTP servers offered to clients.
	SNTPServers []string `yaml:"sntp_servers,omitempty"`

	// NTPServers are the NTP servers offered to clients.
	NTPServers []string `yaml:"ntp_servers,omitempty"`

	// SIPServers are the SIP servers offered to clients.
	SIPServers []string `yaml:"sip_servers,omitempty"`

	// SIPDomains is the SIP domain list offered to clients.
	SIPDomains []string `yaml:"sip_domains,omitempty"`
}

// Dhcpv6Pool represents an IPv6 address pool.
type Dhcpv6Pool struct {
	// Network is the pool's prefix, for example 2001:db8:1::/64.
	Network string `yaml:"network,omitempty"`

	// RangeStart is the first address handed out.
	RangeStart string `yaml:"range_start,omitempty"`

	// RangeEnd is the last address handed out.
	RangeEnd string `yaml:"range_end,omitempty"`
}

// WifiConfig models the radios of an access point as an NMS reads them:
// IEEE802dot11-MIB, indexed by the ifIndex of the radio interface. Every field
// is authored truth; nothing here is inferred from the device type.
//
// One SSID per radio, because that is what the standard MIB can say: it carries
// a single dot11DesiredSSID per interface and has no BSS table. The associated
// clients of a radio are here too, but they are reported from a vendor family
// (CISCO-DOT11-ASSOCIATION-MIB) for the same reason: the standard MIB has no
// client table. Multi-BSS and roams are the later W1 slices.
type WifiConfig struct {
	// Radios is one entry per radio interface. A device with the block and no
	// radio is an authoring mistake rather than an AP with nothing to say.
	Radios []WifiRadio `yaml:"radios,omitempty" validate:"required,dive"`

	// Controller names the wireless controller this AP has joined. The
	// controller then reports the AP and its clients in AIRESPACE-WIRELESS-MIB,
	// the way an NMS finds a lightweight AP's stations. Omit it for an
	// autonomous AP.
	Controller string `yaml:"controller,omitempty"`
}

// WifiRadio is one radio of an access point.
type WifiRadio struct {
	// Interface names the radio this describes. It must be an interface of the
	// same device, of type ieee80211: the dot11 tables are indexed by its
	// ifIndex, so a radio with no interface has nowhere to be reported.
	Interface string `yaml:"interface" validate:"required"`

	// SSID is the network the radio serves (dot11DesiredSSID), 1 to 32 octets.
	SSID string `yaml:"ssid" validate:"required,max=32"`

	// BSSID is the radio's own MAC (dot11MACAddress, dot11StationID, and the
	// ifPhysAddress of its interface -- one address, reported once).
	BSSID string `yaml:"bssid" validate:"required,mac"`

	// Band is 2.4GHz, 5GHz or 6GHz. It selects both the PHY type the radio
	// reports and which table carries its channel.
	Band string `yaml:"band" validate:"required,oneof=2.4GHz 5GHz 6GHz"`

	// Channel is the operating channel number, in the band's own numbering.
	Channel int `yaml:"channel" validate:"required,gte=1"`

	// TxPowerDBM is the radio's transmit power in dBm, reported as the
	// milliwatts IEEE802dot11-MIB asks for.
	TxPowerDBM int `yaml:"tx_power_dbm" validate:"required,gte=1,lte=30"`

	// Clients are the stations associated to this radio. A radio with none is
	// a radio nobody is on, which is a thing an AP says all the time.
	Clients []WifiClient `yaml:"clients,omitempty" validate:"omitempty,dive"`
}

// WifiClient is one station associated to a radio, as an NMS reads it:
// CISCO-DOT11-ASSOCIATION-MIB, indexed by the radio's ifIndex, the SSID it
// associated on and its own MAC. The standard IEEE802dot11-MIB carries no
// client table, so this is the one MIB family that can report a station.
//
// Signal quality rather than SNR: the MIB has cDot11ClientSigQuality, a
// percentage, and no signal-to-noise object, so SNR is not something this
// surface can say. Roams, association state and the cipher columns are the
// later W1 slices.
type WifiClient struct {
	// MAC is the station's own address. It is part of the row index, so two
	// clients of one radio cannot share it.
	MAC string `yaml:"mac" validate:"required,mac"`

	// IPAddress is the station's IPv4 address (cDot11ClientIpAddress).
	IPAddress string `yaml:"ip_address" validate:"required,ipv4"`

	// AssociatedSeconds is how long the station has been associated
	// (cDot11ClientUpTime), in seconds.
	AssociatedSeconds int `yaml:"associated_seconds" validate:"required,gte=1"`

	// SignalDBM is the strength of the last frame heard from the station
	// (cDot11ClientSignalStrength), in dBm. It is negative.
	SignalDBM int `yaml:"signal_dbm" validate:"required,gte=-100,lte=-20"`

	// SignalQualityPct is that frame's quality (cDot11ClientSigQuality), as
	// the percentage the MIB defines it in.
	SignalQualityPct int `yaml:"signal_quality_pct" validate:"required,gte=1,lte=100"`
}
