package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// Sentinel errors for validation.
var (
	ErrInvalidIPAddressVal  = errors.New("invalid IP address")
	ErrInvalidMACAddressVal = errors.New("invalid MAC address")
	ErrInvalidPort          = errors.New("invalid port (must be 1-65535)")
)

// Validation constants.
const (
	maxDomainNameLen = 253  // RFC 1035 max domain name length
	minVLANID        = 1    // Minimum valid VLAN ID
	maxVLANID        = 4094 // Maximum valid VLAN ID (IEEE 802.1Q)
)

// Validator validates configuration files.
type Validator struct {
	errors *ListError
	file   string
}

// NewValidator creates a new configuration validator.
func NewValidator(file string) *Validator {
	return &Validator{
		errors: &ListError{File: file, Valid: true},
		file:   file,
	}
}

// Validate validates a complete configuration.
func (v *Validator) Validate(cfg *Config) *ListError {
	if cfg == nil {
		v.addProblem("", errors.New("configuration is nil"))

		return v.errors
	}

	if len(cfg.Networks) == 0 && len(cfg.Attachments) == 0 {
		v.validateDHCPRelayNeedsNetworks(cfg)
	}

	// Validate devices (counting devices inside segments)
	if cfg.DeviceCount() == 0 {
		v.addWarning("devices", "no devices defined in configuration")
	}

	deviceNames := make(map[string]bool)
	knownDeviceNames := make(map[string]bool)
	deviceMACs := make(map[string]string)

	if len(cfg.Segments) == 0 {
		deviceIPs := make(map[string]string)
		for i := range cfg.Devices {
			knownDeviceNames[cfg.Devices[i].Name] = true
		}
		for i := range cfg.Devices {
			v.validateDevice(
				&cfg.Devices[i],
				fmt.Sprintf("devices[%d]", i),
				deviceNames,
				knownDeviceNames,
				deviceIPs,
				deviceMACs,
			)
		}
		v.validatePoEBudgets(cfg)
		v.validateWiFiBSSIDs(cfg)
		v.validateWiFiStations(cfg)

		return v.errors
	}

	v.validateSegmentTags(cfg.Segments)
	for i := range cfg.Segments {
		for j := range cfg.Segments[i].Devices {
			knownDeviceNames[cfg.Segments[i].Devices[j].Name] = true
		}
	}
	for i := range cfg.Segments {
		// Addresses are unique per segment, not per config: a segment is a
		// separate broadcast domain, so a gateway at 10.0.0.1 in each VLAN is
		// correct networking rather than a collision. Names and MACs stay
		// config-wide -- a name identifies a device across the whole
		// simulation, and every segment shares one physical interface.
		segmentIPs := make(map[string]string)
		for j := range cfg.Segments[i].Devices {
			v.validateDevice(
				&cfg.Segments[i].Devices[j],
				fmt.Sprintf("segments[%d].devices[%d]", i, j),
				deviceNames,
				knownDeviceNames,
				segmentIPs,
				deviceMACs,
			)
		}
	}
	v.validatePoEBudgets(cfg)
	v.validateWiFiBSSIDs(cfg)
	v.validateWiFiStations(cfg)

	return v.errors
}

func (v *Validator) validateSegmentTags(segments []Segment) {
	conflicts := DuplicateSegmentTags(segments)
	reported := make(map[int]struct{}, len(conflicts))
	for _, segment := range segments {
		indices, duplicate := conflicts[segment.Tag]
		if !duplicate {
			continue
		}
		if _, done := reported[segment.Tag]; done {
			continue
		}
		reported[segment.Tag] = struct{}{}
		fields := make([]string, len(indices))
		for index, location := range indices {
			fields[index] = fmt.Sprintf("segments[%d].tag", location)
		}
		for index, field := range fields {
			others := append([]string(nil), fields[:index]...)
			others = append(others, fields[index+1:]...)
			v.addError(field, i18n.FoundSegmentTagTwice,
				apierr.Values{"tag": segment.Tag, "others": strings.Join(others, ", ")})
		}
	}
}

// validateDevice validates a single device configuration.
func (v *Validator) validateDevice(
	device *Device,
	prefix string,
	names map[string]bool,
	knownNames map[string]bool,
	ips map[string]string,
	macs map[string]string,
) {
	v.validateDeviceIdentity(device, prefix, names)
	v.validateDeviceMAC(device, prefix, macs)
	v.validateDeviceIPs(device, prefix, ips)

	if device.VLAN != 0 && !isValidVLANID(device.VLAN) {
		v.addError(prefix+".vlan", i18n.FoundVLANOutOfRange,
			apierr.Values{"vlan": device.VLAN, "min": minVLANID, "max": maxVLANID})
	}

	v.validateSNMPCommunity(device, prefix)
	v.validateSSH(device, prefix)
	v.validateSIP(device, prefix)
	v.validateONVIF(device, prefix)
	v.validateJetDirect(device, prefix)
	v.validateModbus(device, prefix)
	v.validateEtherNetIP(device, prefix)
	v.validateSyslog(device, prefix)
	v.validateFlowExport(device, prefix)
	v.validateDot1X(device, prefix)
	v.validateRADIUS(device, prefix)
	v.validateSNMPTraps(device, prefix)
	v.validateDNSRecords(device, prefix)
	v.validateDHCPv4(device.DHCPConfig, prefix+".dhcp")
	v.validateDHCPv6(device, prefix)
	v.validateTTLConfig(device, prefix)
	v.validateSNMPAccessList(device, prefix)
	v.validateNetBIOSNames(device, prefix)
	v.validatePortChannels(device, prefix)
	v.validateTrunkPorts(device, prefix, knownNames)
	v.validatePoE(device, prefix)
	v.validateWiFi(device, prefix, knownNames)
}

func (v *Validator) validateSSH(device *Device, prefix string) {
	if device.OSFingerprintConfig != nil && device.OSFingerprintConfig.SSHBanner != "" &&
		!validSSHVersion(device.OSFingerprintConfig.SSHBanner) {
		v.addError(prefix+".os_fingerprint.ssh_banner", i18n.FoundSSHBannerInvalid, nil)
	}
	ssh := device.SSHConfig
	if ssh != nil && ssh.PasswordEnv != "" {
		if err := converter.CheckSSHEnv(ssh.PasswordEnv); err != nil {
			v.addProblem(prefix+".ssh.password_env", err)
			return
		}
	}
	if ssh == nil || !ssh.Enabled || (ssh.Username == "" && ssh.PasswordEnv == "") {
		return
	}
	if strings.TrimSpace(ssh.Username) == "" {
		v.addError(prefix+".ssh.username", i18n.FoundSSHUsernameMissing, nil)
	}
	if ssh.PasswordEnv == "" {
		v.addProblem(prefix+".ssh.password_env", converter.CheckSSHEnv(""))
	}
}

// maxSSHVersionLength is RFC 4253 section 4.2's 255 bytes less the CR LF.
const maxSSHVersionLength = 253

// validSSHVersion accepts "SSH-2.0-softwareversion [comments]" in printable
// US-ASCII within RFC 4253's length. The RFC also bars "-" in the software
// version, but real servers send one ("SSH-2.0-Cisco-1.25") and clients accept
// it, so that rule is not enforced.
func validSSHVersion(version string) bool {
	software, found := strings.CutPrefix(version, "SSH-2.0-")
	if !found || len(version) > maxSSHVersionLength {
		return false
	}
	for index := range len(version) {
		if version[index] < ' ' || version[index] > '~' {
			return false
		}
	}
	software, _, _ = strings.Cut(software, " ")
	return software != ""
}

func (v *Validator) validateSyslog(device *Device, prefix string) {
	if device.SyslogConfig == nil || !device.SyslogConfig.Enabled {
		return
	}
	if len(device.SyslogConfig.Receivers) == 0 {
		v.addError(prefix+".syslog.receivers", i18n.FoundSyslogReceiversMissing, nil)
		return
	}
	for index, receiver := range device.SyslogConfig.Receivers {
		path := fmt.Sprintf("%s.syslog.receivers[%d]", prefix, index)
		switch fault, port := checkUDPReceiver(receiver); fault {
		case receiverUsable:
		case receiverEmpty:
			v.addError(path, i18n.FoundSyslogReceiverEmpty, nil)
		case receiverNoAddress:
			v.addError(path, i18n.FoundSyslogReceiverInvalid, apierr.Values{"receiver": receiver})
		case receiverBadPort:
			v.addError(path, i18n.FoundSyslogReceiverPort, apierr.Values{"port": port})
		}
	}
}

type udpReceiverFault int

const (
	receiverUsable udpReceiverFault = iota
	receiverEmpty
	receiverNoAddress
	receiverBadPort
)

// checkUDPReceiver looks at an "address:port" with an IPv4 address, and also returns
// its port.
func checkUDPReceiver(receiver string) (udpReceiverFault, string) {
	if receiver == "" {
		return receiverEmpty, ""
	}
	host, port, err := net.SplitHostPort(receiver)
	address, addressErr := netip.ParseAddr(host)
	if err != nil || addressErr != nil || !address.Is4() {
		return receiverNoAddress, port
	}
	value, err := strconv.ParseUint(port, 10, 16)
	if !validPortSyntax(port) || err != nil || value == 0 {
		return receiverBadPort, port
	}
	return receiverUsable, port
}

func validPortSyntax(port string) bool {
	if len(port) == 0 || len(port) > 5 || port[0] == '0' {
		return false
	}
	for _, character := range port {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

func (v *Validator) validateSNMPCommunity(device *Device, prefix string) {
	cfg := device.SNMPConfig
	if cfg.Enabled != nil && !*cfg.Enabled {
		return
	}

	configured := cfg.Enabled != nil || cfg.SysName != "" || cfg.SysDescr != "" || cfg.SysContact != "" ||
		cfg.SysLocation != "" || cfg.WalkFile != "" || len(cfg.WalkFiles) > 0 || len(cfg.AddMibs) > 0 ||
		len(cfg.CommunityIncludes) > 0 || len(cfg.AccessList) > 0 || cfg.SnmpAddr != nil ||
		cfg.Dot1DFdbTable != nil ||
		cfg.Dot1QFdbTable != nil ||
		cfg.Traps != nil
	if configured && strings.TrimSpace(cfg.Community) == "" {
		v.addError(prefix+".snmp_agent.community", i18n.FoundSNMPCommunityMissing, nil)
	}
	v.validateSNMPAddMibs(cfg.AddMibs, prefix)
}

func (v *Validator) validateSNMPAddMibs(mibs []AddMib, prefix string) {
	seen := make(map[string]struct{}, len(mibs))
	for i, mib := range mibs {
		oid := strings.TrimPrefix(strings.TrimSpace(mib.OID), ".")
		if !isValidOIDText(oid) {
			v.addError(fmt.Sprintf("%s.snmp_agent.add_mibs[%d].oid", prefix, i), i18n.FoundMIBOIDInvalid, nil)
		}
		if _, duplicate := seen[oid]; duplicate {
			v.addError(fmt.Sprintf("%s.snmp_agent.add_mibs[%d].oid", prefix, i), i18n.FoundMIBOIDTwice, nil)
		}
		seen[oid] = struct{}{}
		if strings.TrimSpace(mib.Type) == "" {
			v.addError(fmt.Sprintf("%s.snmp_agent.add_mibs[%d].type", prefix, i), i18n.FoundMIBTypeMissing, nil)
		}
	}
}

func isValidOIDText(oid string) bool {
	if oid == "" {
		return false
	}
	for part := range strings.SplitSeq(oid, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// validateDeviceIdentity validates device name and type fields.
func (v *Validator) validateDeviceIdentity(device *Device, prefix string, names map[string]bool) {
	if device.Name == "" {
		v.addError(prefix+".name", i18n.FoundDeviceNameRequired, nil)
	} else {
		if names[device.Name] {
			v.addError(prefix+".name", i18n.FoundDeviceNameTwice, apierr.Values{"name": device.Name})
		}

		names[device.Name] = true
	}

	if device.Type == "" {
		v.addError(prefix+".type", i18n.FoundDeviceTypeRequired, nil)
	} else {
		validTypes := []string{
			"router", "switch", "layer3-switch", "ap", "access-point", "server", "host", "workstation",
			"iot", "printer", "voip-phone", "firewall",
		}
		if !contains(validTypes, device.Type) {
			v.addWarning(prefix+".type", fmt.Sprintf("unknown device type: %s (valid: %s)",
				device.Type, strings.Join(validTypes, ", ")))
		}
	}
}

// validateDeviceMAC validates MAC address and checks for duplicates.
func (v *Validator) validateDeviceMAC(device *Device, prefix string, macs map[string]string) {
	if len(device.MACAddress) == 0 {
		return
	}

	mac := device.MACAddress.String()
	if mac == "" {
		v.addError(prefix+".mac_address", i18n.FoundMACInvalid, nil)

		return
	}

	if existingDevice, exists := macs[mac]; exists {
		v.addError(prefix+".mac_address", i18n.FoundMACTwice, apierr.Values{"mac": mac, "device": existingDevice})
	}

	macs[mac] = device.Name
}

// validateDeviceIPs validates IP addresses and checks for duplicates.
func (v *Validator) validateDeviceIPs(device *Device, prefix string, ips map[string]string) {
	for j, ip := range device.IPAddresses {
		if ip == nil {
			v.addError(fmt.Sprintf("%s.ip_addresses[%d]", prefix, j), i18n.FoundIPMissing, nil)

			continue
		}

		ipStr := ip.String()
		if existingDevice, exists := ips[ipStr]; exists {
			v.addError(fmt.Sprintf("%s.ip_addresses[%d]", prefix, j), i18n.FoundIPTwice,
				apierr.Values{"ip": ipStr, "device": existingDevice})
		}

		ips[ipStr] = device.Name
	}
}

// validateTTLConfig validates TTL configuration for traceroute simulation.
func (v *Validator) validateTTLConfig(device *Device, prefix string) {
	if device.TTLConfig == nil {
		return
	}

	if device.TTLConfig.TTL < 1 || device.TTLConfig.TTL > 255 {
		v.addError(prefix+".ttl.ttl", i18n.FoundTTLOutOfRange, apierr.Values{"ttl": device.TTLConfig.TTL})
	}

	if device.TTLConfig.IP != nil && device.TTLConfig.IP.To4() == nil {
		v.addError(prefix+".ttl.ip", i18n.FoundTTLAddressNotIPv4, nil)
	}

	if device.TTLConfig.Mask != nil && len(device.TTLConfig.Mask) != 4 {
		v.addError(prefix+".ttl.mask", i18n.FoundTTLMaskNotIPv4, nil)
	}
}

// validateSNMPAccessList validates SNMP access list entries.
func (v *Validator) validateSNMPAccessList(device *Device, prefix string) {
	if len(device.SNMPConfig.AccessList) == 0 {
		return
	}

	for i, ip := range device.SNMPConfig.AccessList {
		if ip == nil {
			v.addError(fmt.Sprintf("%s.snmp.access_list[%d]", prefix, i), i18n.FoundSNMPAccessAddressMissing, nil)
		}
	}
}

// validateNetBIOSNames validates NetBIOS name entries.
func (v *Validator) validateNetBIOSNames(device *Device, prefix string) {
	if device.NetBIOSConfig == nil {
		return
	}

	for i, name := range device.NetBIOSConfig.Names {
		if name.Name == "" {
			v.addError(fmt.Sprintf("%s.netbios.names[%d].name", prefix, i), i18n.FoundNetBIOSNameRequired, nil)

			continue
		}

		if len(name.Name) > netbiosMaxNameLen {
			v.addError(fmt.Sprintf("%s.netbios.names[%d].name", prefix, i), i18n.FoundNetBIOSNameTooLong, nil)
		}
	}
}

// validateSNMPTraps validates SNMP trap configuration.
func (v *Validator) validateSNMPTraps(device *Device, prefix string) {
	if device.SNMPConfig.Traps == nil || !device.SNMPConfig.Traps.Enabled {
		return
	}

	traps := device.SNMPConfig.Traps
	trapPrefix := prefix + ".snmp_agent.traps"

	v.validateTrapReceivers(traps.Receivers, trapPrefix)
}

// validateTrapReceivers validates SNMP trap receiver addresses.
func (v *Validator) validateTrapReceivers(receivers []string, trapPrefix string) {
	for i, receiver := range receivers {
		receiverPath := fmt.Sprintf("%s.receivers[%d]", trapPrefix, i)
		v.validateSingleTrapReceiver(receiver, receiverPath)
	}
}

// validateSingleTrapReceiver validates a single trap receiver address.
func (v *Validator) validateSingleTrapReceiver(receiver, path string) {
	if receiver == "" {
		v.addError(path, i18n.FoundTrapReceiverEmpty, nil)

		return
	}

	host, port, err := net.SplitHostPort(receiver)
	if err != nil {
		if ip := net.ParseIP(receiver); ip == nil {
			v.addError(path, i18n.FoundTrapReceiverInvalid, apierr.Values{"receiver": receiver})
		}

		return
	}

	if ip := net.ParseIP(host); ip == nil {
		v.addError(path, i18n.FoundTrapReceiverAddress, apierr.Values{"address": host})
		return
	}
	value, err := strconv.ParseUint(port, 10, 16)
	if !validPortSyntax(port) || err != nil || value == 0 {
		v.addError(path, i18n.FoundTrapReceiverPort, apierr.Values{"port": port})
	}
}

// validateDNSRecords validates DNS record configurations.
func (v *Validator) validateDNSRecords(device *Device, prefix string) {
	if device.DNSConfig == nil {
		return
	}

	dns := device.DNSConfig
	dnsPrefix := prefix + ".dns"

	// Validate forward records
	for i, record := range dns.ForwardRecords {
		recordPrefix := fmt.Sprintf("%s.forward_records[%d]", dnsPrefix, i)

		if record.Name == "" {
			v.addError(recordPrefix+".name", i18n.FoundDNSNameRequired, nil)
		} else if !isValidDomainName(record.Name) {
			v.addError(recordPrefix+".name", i18n.FoundDomainNameInvalid, apierr.Values{"name": record.Name})
		}

		if record.IP == nil {
			v.addError(recordPrefix+".ip", i18n.FoundDNSAddressRequired, nil)
		}

		if record.RCode < 0 || record.RCode > 15 {
			v.addError(recordPrefix+".rcode", i18n.FoundDNSRCodeOutOfRange, apierr.Values{"rcode": record.RCode})
		}
	}

	v.validateDNSForwarders(device, dnsPrefix)

	// Validate reverse records
	for i, record := range dns.ReverseRecords {
		recordPrefix := fmt.Sprintf("%s.reverse_records[%d]", dnsPrefix, i)

		if record.IP == nil {
			v.addError(recordPrefix+".ip", i18n.FoundReverseDNSAddressRequired, nil)
		}

		if record.Name == "" {
			v.addError(recordPrefix+".name", i18n.FoundReverseDNSNameRequired, nil)
		}

		if record.RCode < 0 || record.RCode > 15 {
			v.addError(recordPrefix+".rcode", i18n.FoundDNSRCodeOutOfRange, apierr.Values{"rcode": record.RCode})
		}
	}
}

// validateDNSForwarders rejects a server that forwards to itself, which would
// answer every unknown name by asking itself again.
func (v *Validator) validateDNSForwarders(device *Device, dnsPrefix string) {
	for i, forwarder := range device.DNSConfig.Forwarders {
		if slices.ContainsFunc(device.IPAddresses, forwarder.Equal) {
			v.addError(fmt.Sprintf("%s.forwarders[%d]", dnsPrefix, i), i18n.FoundDNSForwarderSelf,
				apierr.Values{"address": forwarder.String()})
		}
	}
}

// Helper functions

func (v *Validator) addError(field string, finding i18n.Finding, values apierr.Values) {
	v.addProblem(field, finding.Err(nil, values))
}

// addProblem adds what err says about field, with its code when err was made of a
// finding.
func (v *Validator) addProblem(field string, err error) {
	problem := NewConfigError(v.file, field, err.Error())
	if finding, ok := i18n.FindingOf(err, field); ok {
		problem.Text = finding.Text
	}
	v.errors.Add(problem)
}

func (v *Validator) addWarning(field, message string) {
	warn := NewConfigWarning(v.file, field, message)
	v.errors.Add(warn)
}

func contains(slice []string, item string) bool {
	return slices.Contains(slice, item)
}

var domainRegex = regexp.MustCompile(
	`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)*[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`,
)

func isValidDomainName(domain string) bool {
	if len(domain) > maxDomainNameLen {
		return false
	}

	return domainRegex.MatchString(domain)
}

// ValidateIPAddress validates an IP address string.
func ValidateIPAddress(ipStr string) error {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return fmt.Errorf("%w: %s", ErrInvalidIPAddressVal, ipStr)
	}

	return nil
}

// validatePortChannels validates port-channel configuration (v1.23.0).
func (v *Validator) validatePortChannels(device *Device, prefix string) {
	if len(device.PortChannels) == 0 {
		return
	}

	seenIDs := make(map[int]bool)
	memberInterfaces := make(map[string]int) // interface -> port-channel ID

	for i, pc := range device.PortChannels {
		pcPrefix := fmt.Sprintf("%s.port_channels[%d]", prefix, i)

		// Validate port-channel ID
		if pc.ID <= 0 {
			v.addError(pcPrefix+".id", i18n.FoundPortChannelIDNotPositive, nil)
		} else if seenIDs[pc.ID] {
			v.addError(pcPrefix+".id", i18n.FoundPortChannelIDTwice, apierr.Values{"id": pc.ID})
		}

		seenIDs[pc.ID] = true

		// Validate members
		if len(pc.Members) == 0 {
			v.addError(pcPrefix+".members", i18n.FoundPortChannelMembersMissing, nil)
		}

		for j, member := range pc.Members {
			if member == "" {
				v.addError(fmt.Sprintf("%s.members[%d]", pcPrefix, j), i18n.FoundPortChannelMemberEmpty, nil)
			} else if existingPC, exists := memberInterfaces[member]; exists {
				v.addError(fmt.Sprintf("%s.members[%d]", pcPrefix, j), i18n.FoundPortChannelMemberTaken,
					apierr.Values{"interface": member, "id": existingPC})
			} else {
				memberInterfaces[member] = pc.ID
			}
		}

		// Validate mode
		if pc.Mode != "" {
			validModes := []string{"active", "passive", "on"}
			if !contains(validModes, pc.Mode) {
				v.addWarning(pcPrefix+".mode", fmt.Sprintf("unknown LACP mode: %s (valid: %s)",
					pc.Mode, strings.Join(validModes, ", ")))
			}
		}
	}
}

// validateTrunkPorts validates trunk port configuration (v1.23.0).
func (v *Validator) validateTrunkPorts(device *Device, prefix string, deviceNames map[string]bool) {
	if len(device.TrunkPorts) == 0 {
		return
	}

	seenInterfaces := make(map[string]bool)

	for i, trunk := range device.TrunkPorts {
		trunkPrefix := fmt.Sprintf("%s.trunk_ports[%d]", prefix, i)
		v.validateSingleTrunkPort(&trunk, trunkPrefix, seenInterfaces, deviceNames)
		if !IsRoutedTopologyLink(device.Type, trunk) {
			v.validateTrunkVLANs(trunk.VLANs, trunk.NativeVLAN, trunkPrefix)
		}
	}
}

// validateSingleTrunkPort validates a single trunk port configuration.
func (v *Validator) validateSingleTrunkPort(
	trunk *TrunkPort,
	trunkPrefix string,
	seenInterfaces map[string]bool,
	deviceNames map[string]bool,
) {
	v.validateTrunkInterface(trunk.Interface, trunkPrefix, seenInterfaces)
	v.validateTrunkNativeVLAN(trunk.NativeVLAN, trunkPrefix)
	v.validateTrunkRemoteDevice(trunk.RemoteDevice, trunk.RemoteInterface, trunkPrefix, deviceNames)
}

// validateTrunkInterface validates trunk interface name and checks for duplicates.
func (v *Validator) validateTrunkInterface(
	iface, trunkPrefix string,
	seenInterfaces map[string]bool,
) {
	if iface == "" {
		v.addError(trunkPrefix+".interface", i18n.FoundTrunkInterfaceRequired, nil)

		return
	}

	if seenInterfaces[iface] {
		v.addError(trunkPrefix+".interface", i18n.FoundTrunkInterfaceTwice, apierr.Values{"interface": iface})

		return
	}

	seenInterfaces[iface] = true
}

// validateTrunkVLANs validates VLAN IDs on a trunk port.
//
// A port carrying a native VLAN and no tagged ones is an access port, which
// is how most host-facing links are authored; it has no allowed VLAN list by
// definition, so warning about the empty list there reports correct authoring
// as a mistake. The warning is for a port that declares neither.
func (v *Validator) validateTrunkVLANs(vlans []int, nativeVLAN int, trunkPrefix string) {
	if len(vlans) == 0 {
		if nativeVLAN == 0 {
			v.addWarning(trunkPrefix+".vlans", "trunk port has no allowed VLANs configured")
		}

		return
	}

	for j, vlan := range vlans {
		if !isValidVLANID(vlan) {
			v.addError(fmt.Sprintf("%s.vlans[%d]", trunkPrefix, j), i18n.FoundVLANOutOfRange,
				apierr.Values{"vlan": vlan, "min": minVLANID, "max": maxVLANID})
		}
	}
}

// validateTrunkNativeVLAN validates the native VLAN ID.
func (v *Validator) validateTrunkNativeVLAN(nativeVLAN int, trunkPrefix string) {
	if nativeVLAN == 0 {
		return
	}

	if !isValidVLANID(nativeVLAN) {
		v.addError(trunkPrefix+".native_vlan", i18n.FoundNativeVLANOutOfRange,
			apierr.Values{"vlan": nativeVLAN, "min": minVLANID, "max": maxVLANID})
	}
}

// validateTrunkRemoteDevice validates remote device references.
func (v *Validator) validateTrunkRemoteDevice(
	remoteDevice, remoteInterface, trunkPrefix string,
	deviceNames map[string]bool,
) {
	if remoteDevice == "" {
		return
	}

	if !deviceNames[remoteDevice] {
		v.addWarning(
			trunkPrefix+".remote_device",
			fmt.Sprintf("remote device %s not found in configuration", remoteDevice),
		)
	}

	if remoteInterface == "" {
		v.addWarning(
			trunkPrefix+".remote_interface",
			"remote_interface should be specified when remote_device is set",
		)
	}
}

// isValidVLANID checks if a VLAN ID is within valid range.
func isValidVLANID(vlan int) bool {
	return vlan >= minVLANID && vlan <= maxVLANID
}

// ValidateMACAddress validates a MAC address string.
func ValidateMACAddress(macStr string) error {
	_, err := net.ParseMAC(macStr)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidMACAddressVal, macStr)
	}

	return nil
}

// ValidatePort validates a port number.
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%w: %d", ErrInvalidPort, port)
	}

	return nil
}
