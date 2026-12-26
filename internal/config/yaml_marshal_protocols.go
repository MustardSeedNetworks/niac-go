package config

import (
	"net"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

func ttlToYAML(cfg *TTLConfig) *converter.TTLConfig {
	if cfg == nil {
		return nil
	}
	return &converter.TTLConfig{
		TTL:  cfg.TTL,
		IP:   ipString(cfg.IP),
		Mask: ipString(net.IP(cfg.Mask)),
	}
}

func snmpToYAML(cfg *SNMPConfig) *converter.SnmpAgent {
	// Device.SNMPConfig is a value field, so callers hand this a pointer that is
	// never nil — unlike every sibling protocol config, which is a pointer and
	// can simply be absent (#1462). Treat the entirely-unset struct as absent
	// here, or every saved device grows an `snmp_agent: {}` block that the
	// loader then reads back as "SNMP configured" and the validator rejects for
	// having no community (#1460).
	if cfg == nil || cfg.unset() {
		return nil
	}
	out := &converter.SnmpAgent{
		Enabled: cfg.Enabled, Community: cfg.Community, SysName: cfg.SysName,
		SysDescr: cfg.SysDescr, SysContact: cfg.SysContact, SysLocation: cfg.SysLocation,
		WalkFile: filepath.ToSlash(cfg.WalkFile), WalkFiles: additionalWalkFiles(cfg),
		AccessList: ipStrings(cfg.AccessList),
		SnmpAddr:   ipString(cfg.SnmpAddr), Dot1DFdbTable: fdbToYAML(cfg.Dot1DFdbTable),
		Dot1QFdbTable: fdbToYAML(cfg.Dot1QFdbTable), Traps: trapsToYAML(cfg.Traps),
	}
	for _, mib := range cfg.AddMibs {
		out.AddMibs = append(
			out.AddMibs,
			converter.AddMib{OID: mib.OID, Type: mib.Type, Value: mib.Value},
		)
	}
	for _, include := range cfg.CommunityIncludes {
		out.CommunityIncludes = append(out.CommunityIncludes, converter.CommunityInclude{
			Community: include.Community, WalkFile: filepath.ToSlash(include.WalkFile),
		})
	}
	return out
}

// additionalWalkFiles is the authored walk_files list. The loader puts
// walk_file at its head, so writing that entry back would add one copy of it
// on every save.
func additionalWalkFiles(cfg *SNMPConfig) []string {
	files := slices.Clone(cfg.WalkFiles)
	if cfg.WalkFile != "" && len(files) > 0 && files[0] == cfg.WalkFile {
		files = files[1:]
	}
	for i := range files {
		files[i] = filepath.ToSlash(files[i])
	}
	return files
}

func fdbToYAML(cfg *FdbTableConfig) *converter.FdbTableConfig {
	if cfg == nil {
		return nil
	}
	return &converter.FdbTableConfig{Port: cfg.Port, VLAN: cfg.VLAN}
}

func trapsToYAML(cfg *TrapConfig) *converter.TrapsConfig {
	if cfg == nil {
		return nil
	}
	return &converter.TrapsConfig{
		Enabled: cfg.Enabled, Receivers: cfg.Receivers, Community: cfg.Community,
		Version: cfg.Version, SecurityUser: cfg.SecurityUser,
		Inform: cfg.Inform, InformRetries: cfg.InformRetries,
		InformTimeoutSeconds: cfg.InformTimeoutSeconds,
		ColdStart:            triggerToYAML(cfg.ColdStart), LinkState: linkStateToYAML(cfg.LinkState),
	}
}

func triggerToYAML(cfg *TrapTriggerConfig) *converter.TrapTriggerConfig {
	if cfg == nil {
		return nil
	}
	return &converter.TrapTriggerConfig{Enabled: cfg.Enabled, OnStartup: cfg.OnStartup}
}

func linkStateToYAML(cfg *LinkStateTrapConfig) *converter.LinkStateTrapConfig {
	if cfg == nil {
		return nil
	}
	return &converter.LinkStateTrapConfig{
		Enabled:  cfg.Enabled,
		LinkDown: cfg.LinkDown,
		LinkUp:   cfg.LinkUp,
	}
}

func dhcpToYAML(cfg *DHCPConfig) *converter.DhcpServer {
	if cfg == nil {
		return nil
	}
	out := &converter.DhcpServer{
		SubnetMask: ipString(net.IP(cfg.SubnetMask)), Router: ipString(cfg.Router),
		DomainNameServers: ipStrings(cfg.DomainNameServers), NextServerIP: ipString(cfg.NextServerIP),
		ServerIdentifier: ipString(cfg.ServerIdentifier), PoolStart: ipString(cfg.PoolStart),
		PoolEnd: ipString(cfg.PoolEnd), NTPServers: ipStrings(cfg.NTPServers),
		DomainSearch: cfg.DomainSearch, TFTPServerName: cfg.TFTPServerName,
		BootfileName: cfg.BootfileName, VendorSpecific: string(cfg.VendorSpecific),
		SNTPServersV6: ipStrings(cfg.SNTPServersV6), NTPServersV6: ipStrings(cfg.NTPServersV6),
		SIPServersV6: ipStrings(cfg.SIPServersV6), SIPDomainsV6: cfg.SIPDomainsV6,
	}
	for _, lease := range cfg.ClientLeases {
		out.ClientLeases = append(out.ClientLeases, converter.DhcpLease{
			ClientIP: ipString(lease.ClientIP), MacAddrValue: hardwareAddrString(lease.MACAddress),
			MacAddrMask: hardwareAddrString(lease.MACMask),
		})
	}
	for _, scope := range cfg.Scopes {
		out.Scopes = append(out.Scopes, converter.DhcpScope{
			PoolStart: ipString(scope.PoolStart), PoolEnd: ipString(scope.PoolEnd),
			Router: ipString(scope.Router),
		})
	}
	return out
}

func dnsToYAML(cfg *DNSConfig) *converter.DNSServer {
	if cfg == nil {
		return nil
	}
	return &converter.DNSServer{
		ForwardRecords: dnsRecordsToYAML(cfg.ForwardRecords),
		ReverseRecords: dnsRecordsToYAML(cfg.ReverseRecords),
		Forwarders:     ipStrings(cfg.Forwarders),
	}
}

func dnsRecordsToYAML(records []DNSRecord) []converter.DNSRecord {
	out := make([]converter.DNSRecord, len(records))
	for i, record := range records {
		out[i] = converter.DNSRecord{
			Name: record.Name, IP: ipString(record.IP), TTL: int(record.TTL), RCode: record.RCode,
		}
	}
	return out
}

func lldpToYAML(cfg *LLDPConfig) *converter.LldpConfig {
	if cfg == nil || cfg.Inherited {
		return nil
	}

	return &converter.LldpConfig{
		Enabled:           cfg.Enabled,
		AdvertiseInterval: cfg.AdvertiseInterval,
		TTL:               cfg.TTL,
		SystemDescription: cfg.SystemDescription,
		PortDescription:   cfg.PortDescription,
		ChassisIDType:     cfg.ChassisIDType,
		MED:               lldpMEDToYAML(cfg.MED),
	}
}

// lldpMEDToYAML is the save-side counterpart of parseLLDPMEDConfig. The two
// halves are written out field by field rather than converted with a struct
// cast: the cast silently dropped whatever the two types did not share, which
// is exactly how an authored field reaches the daemon and never comes back.
func lldpMEDToYAML(cfg *LLDPMEDConfig) *converter.LldpMedConfig {
	if cfg == nil {
		return nil
	}

	out := &converter.LldpMedConfig{DeviceType: cfg.DeviceType}
	for _, policy := range cfg.NetworkPolicies {
		out.NetworkPolicies = append(out.NetworkPolicies, converter.LldpMedNetworkPolicy{
			Application: policy.Application,
			Unknown:     policy.Unknown,
			Tagged:      policy.Tagged,
			VLANID:      policy.VLANID,
			Priority:    policy.Priority,
			DSCP:        policy.DSCP,
		})
	}
	if cfg.Power != nil {
		out.Power = &converter.LldpMedPower{
			DeviceType:      cfg.Power.DeviceType,
			Source:          cfg.Power.Source,
			Priority:        cfg.Power.Priority,
			ValueTenthWatts: cfg.Power.ValueTenthWatts,
		}
	}
	if cfg.Inventory != nil {
		out.Inventory = &converter.LldpMedInventory{
			HardwareRevision: cfg.Inventory.HardwareRevision,
			FirmwareRevision: cfg.Inventory.FirmwareRevision,
			SoftwareRevision: cfg.Inventory.SoftwareRevision,
			SerialNumber:     cfg.Inventory.SerialNumber,
			Manufacturer:     cfg.Inventory.Manufacturer,
			ModelName:        cfg.Inventory.ModelName,
			AssetID:          cfg.Inventory.AssetID,
		}
	}

	return out
}

func cdpToYAML(cfg *CDPConfig) *converter.CdpConfig {
	if cfg == nil || cfg.Inherited {
		return nil
	}

	return &converter.CdpConfig{
		Enabled:           cfg.Enabled,
		AdvertiseInterval: cfg.AdvertiseInterval,
		Holdtime:          cfg.Holdtime,
		Version:           cfg.Version,
		SoftwareVersion:   cfg.SoftwareVersion,
		Platform:          cfg.Platform,
		PortID:            cfg.PortID,
	}
}

func edpToYAML(cfg *EDPConfig) *converter.EdpConfig {
	if cfg == nil || cfg.Inherited {
		return nil
	}

	return &converter.EdpConfig{
		Enabled:           cfg.Enabled,
		AdvertiseInterval: cfg.AdvertiseInterval,
		VersionString:     cfg.VersionString,
		DisplayString:     cfg.DisplayString,
	}
}

func fdpToYAML(cfg *FDPConfig) *converter.FdpConfig {
	if cfg == nil || cfg.Inherited {
		return nil
	}

	return &converter.FdpConfig{
		Enabled:           cfg.Enabled,
		AdvertiseInterval: cfg.AdvertiseInterval,
		Holdtime:          cfg.Holdtime,
		SoftwareVersion:   cfg.SoftwareVersion,
		Platform:          cfg.Platform,
		PortID:            cfg.PortID,
	}
}

func stpToYAML(cfg *STPConfig) *converter.StpConfig {
	if cfg == nil {
		return nil
	}
	out := converter.StpConfig(*cfg)
	return &out
}

func poeToYAML(cfg *PoEConfig) *converter.PoeConfig {
	if cfg == nil {
		return nil
	}
	out := converter.PoeConfig(*cfg)
	return &out
}

func wifiToYAML(cfg *WiFiConfig) *converter.WifiConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.WifiConfig{
		Radios:     make([]converter.WifiRadio, 0, len(cfg.Radios)),
		Controller: cfg.Controller,
	}
	for _, radio := range cfg.Radios {
		out.Radios = append(out.Radios, converter.WifiRadio{
			Interface:  radio.Interface,
			SSID:       radio.SSID,
			BSSID:      radio.BSSID,
			Band:       radio.Band,
			Channel:    radio.Channel,
			TxPowerDBM: radio.TxPowerDBM,
			Clients:    wifiClientsToYAML(radio.Clients),
		})
	}

	return out
}

func wifiClientsToYAML(clients []WiFiClient) []converter.WifiClient {
	if len(clients) == 0 {
		return nil
	}

	out := make([]converter.WifiClient, 0, len(clients))
	for _, client := range clients {
		out = append(out, converter.WifiClient(client))
	}

	return out
}

func httpToYAML(cfg *HTTPConfig) *converter.HTTPConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.HTTPConfig{Enabled: cfg.Enabled, ServerName: cfg.ServerName}
	for _, endpoint := range cfg.Endpoints {
		out.Endpoints = append(out.Endpoints, converter.HTTPEndpoint(endpoint))
	}
	return out
}

func ftpToYAML(cfg *FTPConfig) *converter.FtpConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.FtpConfig{
		Enabled: cfg.Enabled, WelcomeBanner: cfg.WelcomeBanner,
		SystemType: cfg.SystemType, AllowAnonymous: cfg.AllowAnonymous,
	}
	for _, user := range cfg.Users {
		out.Users = append(out.Users, converter.FtpUser(user))
	}
	return out
}

func netbiosToYAML(cfg *NetBIOSConfig) *converter.NetbiosConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.NetbiosConfig{
		Enabled: cfg.Enabled, Name: cfg.Name, Workgroup: cfg.Workgroup,
		NodeType: cfg.NodeType, Services: cfg.Services, TTL: cfg.TTL, MsBrowse: cfg.MsBrowse,
	}
	for _, name := range cfg.Names {
		out.Names = append(out.Names, converter.NetbiosName{
			Name: name.Name, Suffix: strconv.Itoa(int(name.Suffix)), Group: name.Group,
		})
	}
	return out
}

func mdnsToYAML(cfg *MDNSConfig) *converter.MdnsConfig {
	if cfg == nil {
		return nil
	}
	out := &converter.MdnsConfig{Enabled: cfg.Enabled, Hostname: cfg.Hostname, TTL: cfg.TTL}
	for _, service := range cfg.Services {
		out.Services = append(out.Services, converter.MdnsService{
			Type: service.Type, Port: service.Port, TXT: service.TXT,
		})
	}
	return out
}

func snmpv3ToYAML(cfg *SNMPv3Config) *converter.Snmpv3Config {
	if cfg == nil {
		return nil
	}
	out := &converter.Snmpv3Config{Enabled: cfg.Enabled, EngineID: cfg.EngineID}
	for _, user := range cfg.Users {
		out.Users = append(out.Users, converter.Snmpv3User(user))
	}
	return out
}

func osFingerprintToYAML(cfg *OSFingerprintConfig) *converter.OSFingerprintConfig {
	if cfg == nil {
		return nil
	}
	out := converter.OSFingerprintConfig(*cfg)
	return &out
}

func sshToYAML(cfg *SSHConfig) *converter.SSHConfig {
	if cfg == nil {
		return nil
	}
	return &converter.SSHConfig{Enabled: cfg.Enabled, Username: cfg.Username, PasswordEnv: cfg.PasswordEnv}
}

func sipToYAML(cfg *SIPConfig) *converter.SIPConfig {
	if cfg == nil {
		return nil
	}
	return &converter.SIPConfig{Enabled: cfg.Enabled, UserAgent: cfg.UserAgent}
}

func onvifToYAML(cfg *ONVIFConfig) *converter.ONVIFConfig {
	if cfg == nil {
		return nil
	}
	return &converter.ONVIFConfig{Enabled: cfg.Enabled, Name: cfg.Name, Hardware: cfg.Hardware}
}

func jetDirectToYAML(cfg *JetDirectConfig) *converter.JetDirectConfig {
	if cfg == nil {
		return nil
	}
	return &converter.JetDirectConfig{Enabled: cfg.Enabled, PJLID: cfg.PJLID}
}

func dicomToYAML(cfg *DICOMConfig) *converter.DICOMConfig {
	if cfg == nil {
		return nil
	}
	return &converter.DICOMConfig{Enabled: cfg.Enabled}
}

func hl7ToYAML(cfg *HL7Config) *converter.HL7Config {
	if cfg == nil {
		return nil
	}
	return &converter.HL7Config{Enabled: cfg.Enabled}
}

func modbusToYAML(cfg *ModbusConfig) *converter.ModbusConfig {
	if cfg == nil {
		return nil
	}
	return &converter.ModbusConfig{
		Enabled: cfg.Enabled, HoldingRegisters: cfg.HoldingRegisters, InputRegisters: cfg.InputRegisters,
	}
}

func etherNetIPToYAML(cfg *EtherNetIPConfig) *converter.EtherNetIPConfig {
	if cfg == nil {
		return nil
	}
	yamlConfig := converter.EtherNetIPConfig(*cfg)
	return &yamlConfig
}

func syslogToYAML(cfg *SyslogConfig) *converter.SyslogConfig {
	if cfg == nil {
		return nil
	}
	return &converter.SyslogConfig{Enabled: cfg.Enabled, Receivers: append([]string(nil), cfg.Receivers...)}
}

func iperf3ToYAML(cfg *IPerf3Config) *converter.IPerf3Config {
	if cfg == nil {
		return nil
	}
	out := converter.IPerf3Config(*cfg)
	return &out
}

func reflectorToYAML(cfg *ReflectorConfig) *converter.ReflectorConfig {
	if cfg == nil {
		return nil
	}
	out := converter.ReflectorConfig(*cfg)
	return &out
}

// unset reports whether the config carries no SNMP settings at all, so
// marshalling can omit the block entirely and keep the round trip faithful.
func (c *SNMPConfig) unset() bool {
	return c.Enabled == nil && c.Community == "" && c.SysName == "" && c.SysDescr == "" &&
		c.SysContact == "" && c.SysLocation == "" && c.WalkFile == "" &&
		len(c.WalkFiles) == 0 && len(c.AddMibs) == 0 && len(c.CommunityIncludes) == 0 &&
		len(c.AccessList) == 0 && c.SnmpAddr == nil &&
		c.Dot1DFdbTable == nil && c.Dot1QFdbTable == nil && c.Traps == nil
}
