package api

import (
	"net"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func collectDeviceProtocols(dev *config.Device) []string {
	return appendEnabledProtocols(dev, appendConfiguredProtocols(dev, make([]string, 0, deviceProtocolCapacity)))
}

// appendConfiguredProtocols adds the services a device runs by having a
// config block at all.
func appendConfiguredProtocols(dev *config.Device, protocols []string) []string {
	if dev.SNMPConfig.Community != "" || dev.SNMPConfig.WalkFile != "" {
		protocols = append(protocols, "SNMP")
	}

	if dev.DHCPConfig != nil {
		protocols = append(protocols, "DHCP")
	}

	if dev.DNSConfig != nil {
		protocols = append(protocols, "DNS")
	}

	if dev.HTTPConfig != nil {
		protocols = append(protocols, "HTTP")
	}

	if dev.FTPConfig != nil {
		protocols = append(protocols, "FTP")
	}

	return protocols
}

// appendEnabledProtocols adds the services whose block carries an enable flag.
func appendEnabledProtocols(dev *config.Device, protocols []string) []string {
	if dev.LLDPConfig != nil && dev.LLDPConfig.Enabled {
		protocols = append(protocols, "LLDP")
	}

	if dev.CDPConfig != nil && dev.CDPConfig.Enabled {
		protocols = append(protocols, "CDP")
	}

	if dev.DHCPv6Config != nil && dev.DHCPv6Config.Enabled {
		protocols = append(protocols, "DHCPv6")
	}

	if dev.NetBIOSConfig != nil && dev.NetBIOSConfig.Enabled {
		protocols = append(protocols, "NetBIOS")
	}

	if dev.STPConfig != nil && dev.STPConfig.Enabled {
		protocols = append(protocols, "STP")
	}

	if dev.SSHConfig != nil && dev.SSHConfig.Enabled {
		protocols = append(protocols, "SSH")
	}

	protocols = appendIdentityServices(dev, protocols)

	if dev.SyslogConfig != nil && dev.SyslogConfig.Enabled {
		protocols = append(protocols, "SYSLOG")
	}

	return protocols
}

// appendIdentityServices names the services a device answers so a scanner
// or management system can classify it.
func appendIdentityServices(dev *config.Device, protocols []string) []string {
	if dev.SIPConfig != nil && dev.SIPConfig.Enabled {
		protocols = append(protocols, "SIP")
	}

	if dev.ONVIFConfig != nil && dev.ONVIFConfig.Enabled {
		protocols = append(protocols, "ONVIF")
	}

	if dev.JetDirectConfig != nil && dev.JetDirectConfig.Enabled {
		protocols = append(protocols, "JETDIRECT")
	}

	if dev.DICOMConfig != nil && dev.DICOMConfig.Enabled {
		protocols = append(protocols, "DICOM")
	}

	if dev.HL7Config != nil && dev.HL7Config.Enabled {
		protocols = append(protocols, "HL7")
	}

	if dev.ModbusConfig != nil && dev.ModbusConfig.Enabled {
		protocols = append(protocols, "Modbus")
	}

	if dev.EtherNetIPConfig != nil && dev.EtherNetIPConfig.Enabled {
		protocols = append(protocols, "EtherNet/IP")
	}

	for _, service := range dev.Services {
		protocols = append(protocols, config.ServiceLabel(service))
	}

	return protocols
}

// buildSNMPAgentResponse creates an SNMPAgentResponse from device config.
func buildSNMPAgentResponse(dev *config.Device) *SNMPAgentResponse {
	if dev.SNMPConfig.Community == "" && dev.SNMPConfig.WalkFile == "" {
		return nil
	}

	resp := &SNMPAgentResponse{
		Enabled:     true,
		Community:   dev.SNMPConfig.Community,
		SysName:     dev.SNMPConfig.SysName,
		SysLocation: dev.SNMPConfig.SysLocation,
		SysDescr:    dev.SNMPConfig.SysDescr,
		SysContact:  dev.SNMPConfig.SysContact,
		WalkFile:    dev.SNMPConfig.WalkFile,
		WalkFiles:   append([]string(nil), dev.SNMPConfig.WalkFiles...),
	}

	if len(dev.SNMPConfig.AddMibs) > 0 {
		resp.AddMibs = make([]AddMibResponse, 0, len(dev.SNMPConfig.AddMibs))
		for _, mib := range dev.SNMPConfig.AddMibs {
			resp.AddMibs = append(resp.AddMibs, AddMibResponse{
				OID:   mib.OID,
				Type:  mib.Type,
				Value: mib.Value,
			})
		}
	}

	return resp
}

// buildDHCPResponse creates a DHCPResponse from device config.
func buildDHCPResponse(dev *config.Device) *DHCPResponse {
	if dev.DHCPConfig == nil {
		return nil
	}

	resp := &DHCPResponse{Enabled: true}

	if dev.DHCPConfig.PoolStart != nil {
		resp.PoolStart = dev.DHCPConfig.PoolStart.String()
	}

	if dev.DHCPConfig.PoolEnd != nil {
		resp.PoolEnd = dev.DHCPConfig.PoolEnd.String()
	}

	if dev.DHCPConfig.SubnetMask != nil {
		resp.SubnetMask = net.IP(dev.DHCPConfig.SubnetMask).String()
	}

	if dev.DHCPConfig.Router != nil {
		resp.Router = dev.DHCPConfig.Router.String()
	}

	resp.DomainNameServers = ipAddressesToStrings(dev.DHCPConfig.DomainNameServers)

	return resp
}

func buildDHCPv6Response(dev *config.Device) *DHCPv6Response {
	cfg := dev.DHCPv6Config
	if cfg == nil {
		return nil
	}
	pools := make([]DHCPv6PoolResponse, 0, len(cfg.Pools))
	for _, pool := range cfg.Pools {
		pools = append(pools, DHCPv6PoolResponse{
			Network: pool.Network, RangeStart: pool.RangeStart, RangeEnd: pool.RangeEnd,
		})
	}
	return &DHCPv6Response{
		Enabled: cfg.Enabled, Pools: pools,
		PreferredLifetime: cfg.PreferredLifetime, ValidLifetime: cfg.ValidLifetime, Preference: cfg.Preference,
		DNSServers: ipAddressesToStrings(cfg.DNSServers), DomainList: cfg.DomainList,
		SNTPServers: ipAddressesToStrings(cfg.SNTPServers), NTPServers: ipAddressesToStrings(cfg.NTPServers),
		SIPServers: ipAddressesToStrings(cfg.SIPServers), SIPDomains: cfg.SIPDomains,
	}
}

// populateProtocolDetails fills in protocol detail fields on DeviceResponse.
func populateProtocolDetails(resp *DeviceResponse, dev *config.Device) {
	resp.SNMPAgent = buildSNMPAgentResponse(dev)
	resp.CDP = buildCDPResponse(dev)
	resp.LLDP = buildLLDPResponse(dev)
	resp.DHCP = buildDHCPResponse(dev)
	resp.DHCPv6 = buildDHCPv6Response(dev)
	resp.DNS = buildDNSResponse(dev)
	resp.HTTP = buildHTTPResponse(dev)
	resp.FTP = buildFTPResponse(dev)
	resp.NetBIOS = buildNetBIOSResponse(dev)
	resp.STP = buildSTPResponse(dev)
	resp.SSH = buildSSHConfigResponse(dev)
	resp.Syslog = buildSyslogConfigResponse(dev)
}

func buildSSHConfigResponse(dev *config.Device) *SSHResponse {
	if dev.SSHConfig == nil {
		return nil
	}
	return &SSHResponse{
		Enabled: dev.SSHConfig.Enabled, Username: dev.SSHConfig.Username,
		PasswordEnv: dev.SSHConfig.PasswordEnv,
	}
}

func buildSyslogConfigResponse(dev *config.Device) *SyslogResponse {
	if dev.SyslogConfig == nil {
		return nil
	}
	return &SyslogResponse{
		Enabled:   dev.SyslogConfig.Enabled,
		Receivers: append([]string(nil), dev.SyslogConfig.Receivers...),
	}
}

func buildCDPResponse(dev *config.Device) *CDPResponse {
	if dev.CDPConfig == nil || !dev.CDPConfig.Enabled {
		return nil
	}
	return &CDPResponse{
		Enabled:         true,
		Platform:        dev.CDPConfig.Platform,
		SoftwareVersion: dev.CDPConfig.SoftwareVersion,
		PortID:          dev.CDPConfig.PortID,
		Version:         dev.CDPConfig.Version,
		Holdtime:        dev.CDPConfig.Holdtime,
	}
}

func buildLLDPResponse(dev *config.Device) *LLDPResponse {
	if dev.LLDPConfig == nil || !dev.LLDPConfig.Enabled {
		return nil
	}
	return &LLDPResponse{
		Enabled:           true,
		ChassisIDType:     dev.LLDPConfig.ChassisIDType,
		PortDescription:   dev.LLDPConfig.PortDescription,
		SystemDescription: dev.LLDPConfig.SystemDescription,
		TTL:               dev.LLDPConfig.TTL,
	}
}

func buildDNSResponse(dev *config.Device) *DNSResponse {
	if dev.DNSConfig == nil {
		return nil
	}
	return &DNSResponse{
		Enabled: true,
		Records: len(dev.DNSConfig.ForwardRecords) + len(dev.DNSConfig.ReverseRecords),
	}
}

func buildHTTPResponse(dev *config.Device) *HTTPResponse {
	if dev.HTTPConfig == nil || !dev.HTTPConfig.Enabled {
		return nil
	}
	return &HTTPResponse{
		Enabled:       true,
		ServerName:    dev.HTTPConfig.ServerName,
		EndpointCount: len(dev.HTTPConfig.Endpoints),
	}
}

func buildFTPResponse(dev *config.Device) *FTPResponse {
	if dev.FTPConfig == nil || !dev.FTPConfig.Enabled {
		return nil
	}
	return &FTPResponse{
		Enabled:        true,
		WelcomeBanner:  dev.FTPConfig.WelcomeBanner,
		AllowAnonymous: dev.FTPConfig.AllowAnonymous,
	}
}

func buildNetBIOSResponse(dev *config.Device) *NetBIOSResponse {
	if dev.NetBIOSConfig == nil || !dev.NetBIOSConfig.Enabled {
		return nil
	}
	return &NetBIOSResponse{
		Enabled:   true,
		Name:      dev.NetBIOSConfig.Name,
		Workgroup: dev.NetBIOSConfig.Workgroup,
	}
}

func buildSTPResponse(dev *config.Device) *STPResponse {
	if dev.STPConfig == nil || !dev.STPConfig.Enabled {
		return nil
	}
	return &STPResponse{
		Enabled:  true,
		Priority: dev.STPConfig.Priority(),
	}
}

// deviceToResponse converts a Device to DeviceResponse.
func deviceToResponse(dev *config.Device, includeDetails, includeYAML bool) DeviceResponse {
	resp := DeviceResponse{
		Hostname:  dev.Name,
		Type:      dev.Type,
		VLAN:      dev.VLAN,
		Protocols: collectDeviceProtocols(dev),
	}

	if dev.MACAddress != nil {
		resp.MAC = dev.MACAddress.String()
	}

	resp.IPs = make([]string, 0, len(dev.IPAddresses))
	for _, ip := range dev.IPAddresses {
		resp.IPs = append(resp.IPs, ip.String())
	}

	// Interfaces are detail: the list shows none of them, and on a 543-device
	// pack they were four fifths of its 500 KB body.
	if includeDetails {
		populateInterfaces(&resp, dev)
		populateProtocolDetails(&resp, dev)
	}

	if includeYAML {
		yamlBytes, err := serializeDeviceToYAML(dev)
		if err == nil {
			resp.RawYAML = string(yamlBytes)
		}
	}

	return resp
}

func populateInterfaces(resp *DeviceResponse, dev *config.Device) {
	resp.Interfaces = make([]string, 0, len(dev.Interfaces))
	resp.InterfaceDetails = make([]DeviceInterfaceResponse, 0, len(dev.Interfaces))
	for _, iface := range dev.Interfaces {
		resp.Interfaces = append(resp.Interfaces, iface.Name)
		resp.InterfaceDetails = append(resp.InterfaceDetails, DeviceInterfaceResponse{
			Name:        iface.Name,
			Speed:       iface.Speed,
			Duplex:      iface.Duplex,
			AdminStatus: iface.AdminStatus,
			OperStatus:  iface.OperStatus,
			Description: iface.Description,
			VLANs:       iface.VLANs,
		})
	}
}

// Helper functions.
