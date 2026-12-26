package config

import (
	"errors"
	"net"
	"path/filepath"
	"slices"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// MarshalConfigYAML serializes the complete runtime configuration through the
// canonical YAML DTO used by the loader.
func MarshalConfigYAML(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	out := configToYAML(cfg)
	if cfg.IncludePath != "" && !filepath.IsAbs(cfg.IncludePath) {
		walksRelativeTo(cfg.IncludePath, &out)
	}

	return yaml.Marshal(out)
}

// MarshalConfigYAMLIn serializes a configuration that was loaded by absolute
// path for a file in dir. The loader resolves relative paths against the
// document's own directory, so each one is written relative to dir when it
// lies below it, and absolute otherwise. The include path may also lie beside it.
func MarshalConfigYAMLIn(cfg *Config, dir string) ([]byte, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	out := configToYAML(cfg)
	if cfg.IncludePath != "" {
		walksRelativeTo(cfg.IncludePath, &out)
	}
	out.IncludePath = includeRelativeTo(dir, out.IncludePath)
	if out.IncludePath == "." {
		out.IncludePath = ""
	}
	for i := range out.CapturePlaybacks {
		out.CapturePlaybacks[i].FileName = below(dir, out.CapturePlaybacks[i].FileName)
	}

	return yaml.Marshal(out)
}

// MarshalDeviceYAML serializes a single device through the same canonical DTO
// as MarshalConfigYAML, producing a bare device document the loader accepts.
// The device editor's `rawYaml` field is read with this and posted back to the
// parser, so anything this drops is authoring the editor silently discards.
func MarshalDeviceYAML(device *Device) ([]byte, error) {
	if device == nil {
		return nil, errors.New("device is nil")
	}

	return yaml.Marshal(deviceToYAML(device))
}

// configToYAML writes every path with forward slashes, which each system reads, so a file
// that was saved on Windows opens on Linux and macOS too.
func configToYAML(cfg *Config) converter.Config {
	out := converter.Config{
		IncludePath:       filepath.ToSlash(cfg.IncludePath),
		Devices:           devicesToYAML(cfg.Devices),
		Networks:          networksToYAML(cfg.Networks),
		Attachments:       attachmentsToYAML(cfg.Attachments),
		Segments:          segmentsToYAML(cfg.Segments),
		BehaviorTimelines: behaviorTimelinesToYAML(cfg.BehaviorTimelines),
	}
	if cfg.CapturePlayback != nil {
		out.CapturePlaybacks = []converter.CapturePlayback{{
			FileName:  filepath.ToSlash(cfg.CapturePlayback.FileName),
			LoopTime:  cfg.CapturePlayback.LoopTime,
			ScaleTime: cfg.CapturePlayback.ScaleTime,
		}}
	}
	if cfg.DiscoveryProtocols != nil {
		out.DiscoveryProtocols = discoveryProtocolsToYAML(cfg.DiscoveryProtocols)
	}
	return out
}

// walksRelativeTo strips the include path back off the walk files the loader
// joined it to. Written with it, a relative one would be joined twice by the
// next load, which would look for walks/walks/router.walk.
func walksRelativeTo(includePath string, cfg *converter.Config) {
	walksInDevicesRelativeTo(includePath, cfg.Devices)
	for i := range cfg.Segments {
		walksInDevicesRelativeTo(includePath, cfg.Segments[i].Devices)
	}
}

func walksInDevicesRelativeTo(includePath string, devices []converter.Device) {
	for i := range devices {
		agent := devices[i].SnmpAgent
		if agent == nil {
			continue
		}
		agent.WalkFile = below(includePath, agent.WalkFile)
		for j := range agent.WalkFiles {
			agent.WalkFiles[j] = below(includePath, agent.WalkFiles[j])
		}
		for j := range agent.CommunityIncludes {
			agent.CommunityIncludes[j].WalkFile = below(includePath, agent.CommunityIncludes[j].WalkFile)
		}
	}
}

// below is path relative to dir when it lies under dir, and path itself when
// it does not.
func below(dir, path string) string {
	if path == "" {
		return ""
	}
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return filepath.ToSlash(rel)
	}

	return path
}

// includeRelativeTo is an include path relative to dir when it lies under dir
// or beside it, as the library's walks folder lies beside its networks folder.
func includeRelativeTo(dir, path string) string {
	if beside, err := filepath.Rel(filepath.Dir(dir), path); err == nil && filepath.IsLocal(beside) && beside != "." {
		if under := below(dir, path); under != path {
			return under
		}
		return "../" + filepath.ToSlash(beside)
	}

	return below(dir, path)
}

func networksToYAML(networks []Network) []converter.Network {
	out := make([]converter.Network, len(networks))
	for i, network := range networks {
		out[i] = converter.Network{
			Name: network.Name, Subnet: network.Subnet, SubnetV6: network.SubnetV6,
			VirtualVLAN: network.VirtualVLAN,
		}
	}
	return out
}

func attachmentsToYAML(attachments []LogicalAttachment) []converter.LogicalAttachment {
	out := make([]converter.LogicalAttachment, len(attachments))
	for i, attachment := range attachments {
		out[i] = converter.LogicalAttachment{
			Name:    attachment.Name,
			Connect: attachment.Network,
			At:      attachmentPoolToYAML(attachment.At),
			Pins:    attachmentPinsToYAML(attachment.Pins),
		}
	}
	return out
}

func attachmentPoolToYAML(at []AttachmentPort) []converter.AttachmentPort {
	if len(at) == 0 {
		return nil
	}
	out := make([]converter.AttachmentPort, len(at))
	for i, group := range at {
		out[i] = converter.AttachmentPort{Device: group.Device, Ports: slices.Clone(group.Ports)}
	}
	return out
}

func attachmentPinsToYAML(pins []AttachmentPin) []converter.AttachmentPin {
	if len(pins) == 0 {
		return nil
	}
	out := make([]converter.AttachmentPin, len(pins))
	for i, pin := range pins {
		out[i] = converter.AttachmentPin{
			MAC: pin.MAC, Device: pin.Device, Interface: pin.Interface,
		}
	}
	return out
}

func segmentsToYAML(segments []Segment) []converter.Segment {
	out := make([]converter.Segment, len(segments))
	for i, segment := range segments {
		tag := strconv.Itoa(segment.Tag)
		if segment.Tag == UntaggedTag {
			tag = "untagged"
		}
		out[i] = converter.Segment{
			Tag: converter.VLANTag(tag), Devices: devicesToYAML(segment.Devices),
		}
	}
	return out
}

func devicesToYAML(devices []Device) []converter.Device {
	out := make([]converter.Device, len(devices))
	for i := range devices {
		out[i] = deviceToYAML(&devices[i])
	}
	return out
}

func deviceToYAML(device *Device) converter.Device {
	out := converter.Device{
		Name:          device.Name,
		Type:          device.Type,
		MAC:           hardwareAddrString(device.MACAddress),
		Vendor:        device.MACVendor,
		MACSuffix:     device.MACSuffix,
		IPs:           ipStrings(device.IPAddresses),
		VLAN:          device.VLAN,
		MapToIP:       ipString(device.MapToIP),
		Babble:        device.Babble,
		TTL:           ttlToYAML(device.TTLConfig),
		SnmpAgent:     snmpToYAML(&device.SNMPConfig),
		Dhcp:          dhcpToYAML(device.DHCPConfig),
		DNS:           dnsToYAML(device.DNSConfig),
		Lldp:          lldpToYAML(device.LLDPConfig),
		Cdp:           cdpToYAML(device.CDPConfig),
		Edp:           edpToYAML(device.EDPConfig),
		Fdp:           fdpToYAML(device.FDPConfig),
		Stp:           stpToYAML(device.STPConfig),
		Poe:           poeToYAML(device.PoEConfig),
		Wifi:          wifiToYAML(device.WiFiConfig),
		HTTP:          httpToYAML(device.HTTPConfig),
		Ftp:           ftpToYAML(device.FTPConfig),
		Netbios:       netbiosToYAML(device.NetBIOSConfig),
		Mdns:          mdnsToYAML(device.MDNSConfig),
		Snmpv3:        snmpv3ToYAML(device.SNMPv3Config),
		Icmp:          icmpToYAML(device.ICMPConfig),
		Icmpv6:        icmpv6ToYAML(device.ICMPv6Config),
		Dhcpv6:        dhcpv6ToYAML(device.DHCPv6Config),
		OSFingerprint: osFingerprintToYAML(device.OSFingerprintConfig),
		SSH:           sshToYAML(device.SSHConfig),
		SIP:           sipToYAML(device.SIPConfig),
		ONVIF:         onvifToYAML(device.ONVIFConfig),
		Services:      slices.Clone(device.Services),
		JetDirect:     jetDirectToYAML(device.JetDirectConfig),
		DICOM:         dicomToYAML(device.DICOMConfig),
		HL7:           hl7ToYAML(device.HL7Config),
		Modbus:        modbusToYAML(device.ModbusConfig),
		EtherNetIP:    etherNetIPToYAML(device.EtherNetIPConfig),
		Syslog:        syslogToYAML(device.SyslogConfig),
		FlowExport:    flowExportToYAML(device.FlowExportConfig),
		Dot1X:         dot1XToYAML(device.Dot1XConfig),
		RADIUS:        radiusToYAML(device.RADIUSConfig),
		IPerf3:        iperf3ToYAML(device.IPerf3),
		Reflector:     reflectorToYAML(device.ReflectorConfig),
		Interfaces:    interfacesToYAML(device.Interfaces),
		Faults:        deviceFaultsToYAML(device.Faults),
		Routes:        routesToYAML(device.Routes),
		TrunkPorts:    trunkPortsToYAML(device.TrunkPorts),
		PortChannels:  portChannelsToYAML(device.PortChannels),
		Properties:    authoredProperties(device.Properties),
	}
	if device.MACVendor != "" {
		out.MAC = ""
	}
	return out
}

// derivedProperties are written into Device.Properties by the loader from
// other authored fields (`vlan`, `len(add_mibs)`), not by an author. Emitting
// them back would promote derived state to authored state: the device editor
// reads this document, shows every property in its free-form map, and saves
// what it was shown.
var derivedProperties = []string{"vlan", "custom_mibs_count"} //nolint:gochecknoglobals // static lookup table

func authoredProperties(properties map[string]string) map[string]string {
	out := make(map[string]string, len(properties))
	for key, value := range properties {
		if !slices.Contains(derivedProperties, key) {
			out[key] = value
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func interfacesToYAML(interfaces []Interface) []converter.Interface {
	out := make([]converter.Interface, len(interfaces))
	for i, iface := range interfaces {
		out[i] = converter.Interface{
			Name: iface.Name, Type: iface.Type, Network: iface.Network, Address: iface.Address,
			AddressV6: iface.AddressV6, DHCPRelay: iface.DHCPRelay, MTU: iface.MTU,
			Speed: iface.Speed, Duplex: iface.Duplex, AdminStatus: iface.AdminStatus,
			OperStatus: iface.OperStatus, Description: iface.Description,
			InUtilization: iface.InUtilization, OutUtilization: iface.OutUtilization, VLANs: iface.VLANs,
			Faults: interfaceFaultsToYAML(iface.Faults),
		}
	}
	return out
}

func interfaceFaultsToYAML(faults []InterfaceFault) []converter.InterfaceFault {
	out := make([]converter.InterfaceFault, len(faults))
	for i, fault := range faults {
		out[i] = converter.InterfaceFault{Type: fault.Type, Value: new(fault.Value)}
	}
	return out
}

func deviceFaultsToYAML(faults []DeviceFault) []converter.DeviceFault {
	out := make([]converter.DeviceFault, len(faults))
	for i, fault := range faults {
		out[i] = converter.DeviceFault{Type: fault.Type, Value: new(fault.Value)}
	}
	return out
}

func routesToYAML(routes []Route) []converter.Route {
	out := make([]converter.Route, len(routes))
	for i, route := range routes {
		out[i] = converter.Route{
			Destination: route.Destination, Via: route.Via, NextHop: route.NextHop,
		}
	}
	return out
}

func trunkPortsToYAML(ports []TrunkPort) []converter.TrunkPort {
	out := make([]converter.TrunkPort, len(ports))
	for i, port := range ports {
		out[i] = converter.TrunkPort{
			Interface: port.Interface, VLANs: port.VLANs, NativeVLAN: port.NativeVLAN,
			RemoteDevice: port.RemoteDevice, RemoteInterface: port.RemoteInterface, FDBOnly: port.FDBOnly,
		}
	}
	return out
}

func portChannelsToYAML(channels []PortChannel) []converter.PortChannel {
	out := make([]converter.PortChannel, len(channels))
	for i, channel := range channels {
		out[i] = converter.PortChannel{ID: channel.ID, Members: channel.Members, Mode: channel.Mode}
	}
	return out
}

func discoveryProtocolsToYAML(protocols *DiscoveryProtocols) *converter.DiscoveryProtocols {
	return &converter.DiscoveryProtocols{
		LLDP: protocolToYAML(protocols.LLDP), CDP: protocolToYAML(protocols.CDP),
		EDP: protocolToYAML(protocols.EDP), FDP: protocolToYAML(protocols.FDP),
	}
}

func protocolToYAML(protocol *ProtocolConfig) *converter.ProtocolConfig {
	if protocol == nil {
		return nil
	}
	return &converter.ProtocolConfig{Enabled: protocol.Enabled, Interval: protocol.Interval}
}

func ipString(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}

func ipStrings(ips []net.IP) []string {
	out := make([]string, len(ips))
	for i, ip := range ips {
		out[i] = ipString(ip)
	}
	return out
}

func hardwareAddrString(address net.HardwareAddr) string {
	if address == nil {
		return ""
	}
	return address.String()
}
