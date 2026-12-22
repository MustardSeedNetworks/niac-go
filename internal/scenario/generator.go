package scenario

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

const (
	// interface Warning; a pack authors its trouble spots at or above it.

	// neighborSettleCycles is how many advertisement intervals a consumer waits
	// before a neighbour table is trustworthy: one to transmit, one to prove
	// nothing further arrives.
	neighborSettleCycles = 2

	transitSubnet    = "10.254.200.0/24"
	transitGateway   = "10.254.200.1"
	internetLoopback = "8.8.8.8"

	// unspecifiedNextHop is the next hop an agent serves for a connected route.
	unspecifiedNextHop = "0.0.0.0"
)

// ErrInvalidRequest identifies authoring input that cannot produce a valid scenario.
var ErrInvalidRequest = errors.New("invalid scenario request")

type vlanDefinition struct {
	id         int
	slug       string
	thirdOctet int
}

func vlanDefinitions() []vlanDefinition {
	return []vlanDefinition{
		{vlanManagement, "mgmt", vlanManagement},
		{vlanData, "data", vlanData},
		{vlanWiFiCorp, "wifi-corp", vlanWiFiCorp},
		{vlanWiFiGuest, "wifi-guest", vlanWiFiGuest},
		{vlanServers, "servers", vlanServers},
		{vlanVoiceIoT, "voice-iot", vlanVoiceIoT},
	}
}

// Generate builds and validates one portable scenario. It has no filesystem,
// runtime, or network side effects.
func Generate(request Request) (Result, error) {
	if err := validateRequest(request); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}

	links := buildLinks(request)
	authored := converter.Config{
		Networks:    buildNetworks(request),
		Attachments: []converter.LogicalAttachment{testerAttachment(request)},
		Devices:     buildDevices(request, links),
	}
	if err := associateWirelessStations(request, authored.Devices); err != nil {
		return Result{}, err
	}
	if err := applyFaults(&authored, request.Faults); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInvalidRequest, err)
	}
	if err := converter.ValidateConfig(&authored); err != nil {
		return Result{}, fmt.Errorf("generated authoring config: %w", err)
	}

	data, err := yaml.Marshal(authored)
	if err != nil {
		return Result{}, fmt.Errorf("marshal generated scenario: %w", err)
	}
	runtimeConfig, err := config.LoadYAMLBytes(data)
	if err != nil {
		return Result{}, fmt.Errorf("load generated scenario: %w", err)
	}
	validation := config.NewValidator("generated-scenario.yaml").Validate(runtimeConfig)
	if !validation.Valid {
		return Result{}, errors.New(validation.Format())
	}

	identity, err := buildIdentity(request)
	if err != nil {
		return Result{}, err
	}
	manifest, err := buildManifest(&authored, runtimeConfig)
	if err != nil {
		return Result{}, err
	}
	manifest.Identity = identity

	return Result{YAML: data, Manifest: manifest, Config: runtimeConfig}, nil
}

// testerAttachment puts the tester where a technician actually plugs one in:
// the spare ports of the first site's access switches. A client without a pin
// lands on the first access switch; a pin moves it to any other access switch
// of that site on the running session.
//
// It was the lab edge router's transit link, which nobody patches into, and
// which put every tester on one pack in the same place. The access tier is the
// default rather than the only choice -- every access and server switch offers
// a pool, and an operator or AP-4 can name another one.
func testerAttachment(request Request) converter.LogicalAttachment {
	site := request.Sites[0]
	var pool []converter.AttachmentPort
	for index := 1; index <= request.Counts.AccessSwitches; index++ {
		pool = append(pool, converter.AttachmentPort{
			Device: accessName(site, index),
			Ports:  sparePortNames("GigabitEthernet1/0/"),
		})
	}
	return converter.LogicalAttachment{Name: request.AttachmentName, At: pool}
}

func buildDevices(request Request, links linkMap) []converter.Device {
	devices := []converter.Device{
		labEdge(request, links),
		providerWANRouter(request, 1, links),
		providerWANRouter(request, secondProviderWANRouterIndex, links),
	}
	for siteIndex := range request.Sites {
		site := request.Sites[siteIndex]
		for index := 1; index <= request.Counts.SiteWANRouters; index++ {
			devices = append(devices, managedDevice(request, siteWANRouter(site, siteIndex, index), links))
		}
		for index := 1; index <= request.Counts.Firewalls; index++ {
			devices = append(devices, managedDevice(request, siteFirewall(site, siteIndex, index), links))
		}
		devices = append(devices, buildSiteLAN(request, site, siteIndex, links)...)
		devices = append(devices, buildSiteEndpoints(request, site, links)...)
	}
	setLabEdgeDNS(devices, request.Domain)
	return devices
}

func buildNetworks(request Request) []converter.Network {
	networks := []converter.Network{
		{Name: "lab-transit", Subnet: transitSubnet, VirtualVLAN: vlanManagement},
		{Name: "lab-wan", Subnet: "203.0.113.0/29"},
		{Name: "internet-loopback", Subnet: internetLoopback + "/32"},
	}
	for siteIndex, site := range request.Sites {
		for _, kind := range []string{"wan", "security", "core"} {
			name, subnet, _ := transit(site, kind, siteIndex)
			subnetV6, _ := transitV6(site, kind)
			networks = append(networks, converter.Network{Name: name, Subnet: subnet, SubnetV6: subnetV6})
		}
		for _, vlan := range vlanDefinitions() {
			networks = append(networks, converter.Network{
				Name:        siteNetworkName(site, vlan.slug),
				Subnet:      fmt.Sprintf("10.%d.%d.0/24", site.Octet, vlan.thirdOctet),
				SubnetV6:    siteSubnetV6(site, vlan.thirdOctet),
				VirtualVLAN: vlan.id,
			})
		}
	}
	return networks
}

func buildManifest(authored *converter.Config, runtime *config.Config) (Manifest, error) {
	names := make([]string, 0, len(authored.Devices))
	for _, device := range authored.Devices {
		names = append(names, device.Name)
	}
	sort.Strings(names)

	networks := make([]string, 0, len(authored.Networks))
	for _, network := range authored.Networks {
		networks = append(networks, fmt.Sprintf("%s|%s|%s|%d",
			network.Name, network.Subnet, network.SubnetV6, network.VirtualVLAN))
	}
	sort.Strings(networks)

	edgeSet := make(map[string]bool)
	for _, device := range authored.Devices {
		for _, port := range device.TrunkPorts {
			local := device.Name + "|" + port.Interface
			remote := port.RemoteDevice + "|" + port.RemoteInterface
			vlans := intList(port.VLANs)
			if port.FDBOnly {
				edgeSet["FDB|"+local+"|"+remote+"|"+vlans] = true
				continue
			}
			if remote < local {
				local, remote = remote, local
			}
			edgeSet["LINK|"+local+"|"+remote+"|"+vlans] = true
		}
	}
	edges := make([]string, 0, len(edgeSet))
	for edge := range edgeSet {
		edges = append(edges, edge)
	}
	sort.Strings(edges)

	protocols, err := buildProtocolConfigDigest(runtime)
	if err != nil {
		return Manifest{}, err
	}
	links := deadLinksAtBaseline(runtime)
	conditions, err := buildBaselineConditions(runtime, links)
	if err != nil {
		return Manifest{}, err
	}

	return Manifest{
		SchemaVersion: ManifestSchemaVersion,
		DeviceCount:   len(authored.Devices), NetworkCount: len(authored.Networks), LinkCount: len(edges),
		DeviceNamesSHA256: hashLines(names), NetworksSHA256: hashLines(networks), LinksSHA256: hashLines(edges),
		Interfaces:   buildInterfaceTruth(authored),
		Observations: buildObservations(runtime, links),
		Timing:       buildTiming(authored),
		Baseline:     conditions,
		Down:         links.downInterfaces(),
		Silent:       links.silentDevices(),

		ProtocolConfigSHA256: protocols,
	}, nil
}

// protocolConfig is the part of a runtime device a collector or tester meets
// through its protocols: every service and discovery setting, and nothing that
// the names, networks, links and interfaces digests already pin. A protocol
// added to config.Device has to be added here, or changing it moves no digest.
type protocolConfig struct {
	TTL          *config.TTLConfig
	Babble       bool
	SNMP         config.SNMPConfig
	SNMPv3       *config.SNMPv3Config
	DHCP         *config.DHCPConfig
	DHCPv6       *config.DHCPv6Config
	DNS          *config.DNSConfig
	LLDP         *config.LLDPConfig
	CDP          *config.CDPConfig
	EDP          *config.EDPConfig
	FDP          *config.FDPConfig
	STP          *config.STPConfig
	PoE          *config.PoEConfig
	WiFi         *config.WiFiConfig
	HTTP         *config.HTTPConfig
	FTP          *config.FTPConfig
	NetBIOS      *config.NetBIOSConfig
	MDNS         *config.MDNSConfig
	ICMP         *config.ICMPConfig
	ICMPv6       *config.ICMPv6Config
	OSFinger     *config.OSFingerprintConfig
	SSH          *config.SSHConfig
	SIP          *config.SIPConfig
	ONVIF        *config.ONVIFConfig
	JetDirect    *config.JetDirectConfig
	DICOM        *config.DICOMConfig
	HL7          *config.HL7Config
	Modbus       *config.ModbusConfig
	EtherNetIP   *config.EtherNetIPConfig
	Syslog       *config.SyslogConfig
	IPerf3       *config.IPerf3Config
	Reflector    *config.ReflectorConfig
	PortChannels []config.PortChannel
}

// buildProtocolConfigDigest hashes each device's effective protocol config as
// the runtime decoded it, one line per device in name order.
func buildProtocolConfigDigest(runtime *config.Config) (string, error) {
	lines := make([]string, 0, len(runtime.Devices))
	for i := range runtime.Devices {
		device := &runtime.Devices[i]
		encoded, err := json.Marshal(protocolConfig{
			TTL: device.TTLConfig, Babble: device.Babble, SNMP: portableSNMP(device.SNMPConfig),
			SNMPv3: device.SNMPv3Config, DHCP: device.DHCPConfig, DHCPv6: device.DHCPv6Config,
			DNS: device.DNSConfig, LLDP: device.LLDPConfig, CDP: device.CDPConfig,
			EDP: device.EDPConfig, FDP: device.FDPConfig, STP: device.STPConfig,
			PoE: device.PoEConfig, WiFi: device.WiFiConfig, HTTP: device.HTTPConfig,
			FTP: device.FTPConfig, NetBIOS: device.NetBIOSConfig, MDNS: device.MDNSConfig,
			ICMP: device.ICMPConfig, ICMPv6: device.ICMPv6Config, OSFinger: device.OSFingerprintConfig,
			SSH: device.SSHConfig, SIP: device.SIPConfig, ONVIF: device.ONVIFConfig,
			JetDirect: device.JetDirectConfig, DICOM: device.DICOMConfig, HL7: device.HL7Config,
			Modbus: device.ModbusConfig, EtherNetIP: device.EtherNetIPConfig,
			Syslog: device.SyslogConfig, IPerf3: device.IPerf3, Reflector: device.ReflectorConfig,
			PortChannels: device.PortChannels,
		})
		if err != nil {
			return "", fmt.Errorf("digest protocol config of %q: %w", device.Name, err)
		}
		lines = append(lines, device.Name+"|"+string(encoded))
	}
	sort.Strings(lines)

	return hashLines(lines), nil
}

// portableSNMP is snmp with each walk named rather than placed: the loader
// resolves a shipped walk into this host's content library, and where that
// library lives is no part of what the scenario promises.
func portableSNMP(snmp config.SNMPConfig) config.SNMPConfig {
	if snmp.WalkFile != "" {
		snmp.WalkFile = filepath.Base(snmp.WalkFile)
	}
	walks := make([]string, len(snmp.WalkFiles))
	for i, walk := range snmp.WalkFiles {
		walks[i] = filepath.Base(walk)
	}
	snmp.WalkFiles = walks
	return snmp
}

// buildIdentity digests the request that produced the scenario. Generation is
// deterministic, so this digest is the seed a consumer replays from.
func buildIdentity(request Request) (Identity, error) {
	encoded, err := json.Marshal(request)
	if err != nil {
		return Identity{}, fmt.Errorf("digest scenario request: %w", err)
	}
	sum := sha256.Sum256(encoded)

	return Identity{
		RequestSHA256:   hex.EncodeToString(sum[:]),
		Domain:          request.Domain,
		AccessLayer:     string(request.AccessLayer),
		EndpointProfile: request.EndpointProfile,
	}, nil
}

// buildInterfaceTruth digests the operational facts an ifTable collector reads,
// and lifts out every authored fault so the manifest carries a pack's finding
// as expected truth rather than leaving a consumer to infer it.
func buildInterfaceTruth(authored *converter.Config) InterfaceTruth {
	lines := make([]string, 0)
	faults := make([]PackFault, 0)
	for _, device := range authored.Devices {
		for _, fault := range device.Faults {
			faults = append(faults, PackFault{
				Device: device.Name, Type: fault.Type, Value: fault.Value,
			})
		}
		for _, iface := range device.Interfaces {
			lines = append(lines, fmt.Sprintf("%s|%s|%s|%d|%s|%s|%s|%d",
				device.Name, iface.Name, iface.Type, iface.Speed, iface.Duplex,
				iface.AdminStatus, iface.OperStatus, iface.MTU))
			if iface.Duplex == "half" {
				faults = append(faults, PackFault{
					Device: device.Name, Interface: iface.Name, Type: faultHalfDuplex,
				})
			}
			for _, fault := range iface.Faults {
				faults = append(faults, PackFault{
					Device: device.Name, Interface: iface.Name,
					Type: fault.Type, Value: fault.Value,
				})
			}
		}
	}
	sort.Strings(lines)
	sort.Slice(faults, func(i, j int) bool {
		if faults[i].Device != faults[j].Device {
			return faults[i].Device < faults[j].Device
		}
		if faults[i].Interface != faults[j].Interface {
			return faults[i].Interface < faults[j].Interface
		}

		return faults[i].Type < faults[j].Type
	})

	return InterfaceTruth{Count: len(lines), SHA256: hashLines(lines), Faults: faults}
}

// buildObservations records what each SEED collector finds when it polls the
// running scenario: SEED walks every SNMP agent, so a device counts toward a
// collector only when its agent serves at least one row of that table. Each
// count follows how the agent builds the table, not what the scenario authors
// around it (#2353): a device with no agent serves nothing, every addressed
// interface serves a connected route, a switch learns its peer's MAC on every
// switched trunk port, a neighbour table holds a row only for a port with
// a neighbour, and a PSE serves a power row for every Ethernet port. A
// collector no agent serves a row for is omitted rather than
// recorded as zero -- see the Observation doc comment for why those differ.
// TestPackManifestObservationsMatchTheServedTables walks the served tables of
// every pack and holds this to them.
func buildObservations(runtime *config.Config, links baselineLinks) map[string]Observation {
	observations := make(map[string]Observation)
	roster := make(map[string]bool, len(runtime.Devices))
	for i := range runtime.Devices {
		roster[runtime.Devices[i].Name] = true
	}

	for i := range runtime.Devices {
		device := &runtime.Devices[i]
		if !config.SNMPv2Enabled(device.SNMPConfig) && !config.SNMPv3Enabled(device.SNMPv3Config) {
			continue
		}
		if links.silent(device) {
			continue
		}
		observe(observations, CollectorSysInfo, 1, false)
		observe(observations, CollectorIfTable, len(device.Interfaces), true)
		observe(observations, CollectorRouting, servedRoutes(device), true)
		observe(observations, CollectorFDB, learnedFDBPorts(device, roster, links.dead[device]), true)
		hasNeighbour := snmp.HasDiscoveryNeighbour(device, links.dead[device])
		observe(observations, CollectorLLDP, present(hasNeighbour && device.LLDPConfig != nil &&
			device.LLDPConfig.Enabled), false)
		observe(observations, CollectorCDP, present(hasNeighbour && device.CDPConfig != nil &&
			device.CDPConfig.Enabled), false)
		observe(observations, CollectorPoE, snmp.SynthesizedPoEPorts(device), true)
	}

	return observations
}

// observe adds one device's rows to a collector's observation. Collectors whose
// answer is one row per device report only a device count.
func observe(observations map[string]Observation, collector string, rows int, tabular bool) {
	if rows == 0 {
		return
	}
	observation := observations[collector]
	observation.Devices++
	if tabular {
		observation.Rows += rows
	}
	observations[collector] = observation
}

func present(enabled bool) int {
	if enabled {
		return 1
	}

	return 0
}

// servedRoutes counts the ipCidrRouteTable rows an agent serves: a connected
// route for each addressed interface and each authored route that leaves
// through one, keyed as the table indexes them, so two interfaces on one
// subnet serve one row.
func servedRoutes(device *config.Device) int {
	interfaces := make(map[string]bool, len(device.Interfaces))
	rows := make(map[string]bool)
	for _, iface := range device.Interfaces {
		interfaces[iface.Name] = true
		if _, network, err := net.ParseCIDR(iface.Address); err == nil && network.IP.To4() != nil {
			rows[network.String()+"|"+unspecifiedNextHop] = true
		}
	}
	for _, route := range device.Routes {
		_, network, err := net.ParseCIDR(route.Destination)
		if err != nil || network.IP.To4() == nil || !interfaces[route.Via] {
			continue
		}
		nextHop := route.NextHop
		if nextHop == "" {
			nextHop = unspecifiedNextHop
		}
		rows[network.String()+"|"+nextHop] = true
	}

	return len(rows)
}

// learnedFDBPorts counts the bridge ports a switch serves a learned MAC on:
// every switched trunk port whose peer is in the scenario, fdb_only or not.
func learnedFDBPorts(device *config.Device, roster, dead map[string]bool) int {
	if !snmp.SynthesizesBridgeMIB(device) {
		return 0
	}
	ports := make(map[string]bool)
	for _, port := range device.TrunkPorts {
		if roster[port.RemoteDevice] && !dead[port.Interface] && !config.IsRoutedTopologyLink(device.Type, port) {
			ports[port.Interface] = true
		}
	}

	return len(ports)
}

// buildTiming derives the wait tolerance from the advertisement intervals of
// the protocols the scenario actually authors. A pack that advertises only LLDP
// and CDP settles in two 15s cycles; one that authors FDP needs two 60s cycles.
func buildTiming(authored *converter.Config) Timing {
	var timing Timing
	for _, device := range authored.Devices {
		if device.Lldp != nil && device.Lldp.Enabled {
			timing.LLDPIntervalSeconds = max(timing.LLDPIntervalSeconds,
				cmp.Or(device.Lldp.AdvertiseInterval, config.DefaultLLDPAdvertiseInterval))
		}
		if device.Cdp != nil && device.Cdp.Enabled {
			timing.CDPIntervalSeconds = max(timing.CDPIntervalSeconds,
				cmp.Or(device.Cdp.AdvertiseInterval, config.DefaultCDPAdvertiseInterval))
		}
		if device.Fdp != nil && device.Fdp.Enabled {
			timing.FDPIntervalSeconds = max(timing.FDPIntervalSeconds,
				cmp.Or(device.Fdp.AdvertiseInterval, config.DefaultFDPAdvertiseInterval))
		}
	}
	slowest := max(timing.LLDPIntervalSeconds, timing.CDPIntervalSeconds, timing.FDPIntervalSeconds)
	timing.NeighborsStableAfterSeconds = slowest * neighborSettleCycles

	return timing
}

func hashLines(lines []string) string {
	hash := sha256.Sum256([]byte(strings.Join(lines, "\n") + "\n"))
	return hex.EncodeToString(hash[:])
}

func intList(values []int) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = strconv.Itoa(value)
	}
	return strings.Join(parts, ",")
}

func siteIP(site Site, thirdOctet, host int) string {
	return fmt.Sprintf("10.%d.%d.%d", site.Octet, thirdOctet, host)
}

func siteNetworkName(site Site, slug string) string {
	return strings.ToLower(site.Code) + "-" + slug
}

func transit(site Site, kind string, siteIndex int) (string, string, int) {
	var base int
	switch kind {
	case "wan":
		base = 8
	case "security":
		base = 40
	case "core":
		base = 72
	default:
		panic("invalid transit kind: " + kind)
	}
	base += transitBlockSize * siteIndex
	return strings.ToLower(site.Code) + "-" + kind + "-transit",
		fmt.Sprintf("203.0.113.%d/29", base), base
}

// applyFaults arms the conditions a pack starts in. A device or interface that
// does not exist is a typo, and a typo that quietly leaves the map healthy is
// the one outcome worth failing on: the whole point of a pack's finding is that
// an engineer finds it.
func applyFaults(authored *converter.Config, faults []PackFault) error {
	for _, fault := range faults {
		if fault.Interface == "" {
			device := findAuthoredDevice(authored, fault.Device)
			if device == nil {
				return fmt.Errorf("authored fault device %s does not exist", fault.Device)
			}
			device.Faults = append(device.Faults, converter.DeviceFault{
				Type: fault.Type, Value: fault.Value,
			})

			continue
		}
		iface := findAuthoredInterface(authored, fault.Device, fault.Interface)
		if iface == nil {
			return fmt.Errorf(
				"authored fault interface %s %s does not exist", fault.Device, fault.Interface,
			)
		}
		// Duplex is served from the port's configuration (dot3StatsDuplexStatus,
		// ethernet only), so the finding authors the port rather than a fault.
		if fault.Type == faultHalfDuplex {
			if iface.Type != "ethernet" {
				return fmt.Errorf("half_duplex on %s %s: duplex is served on ethernet ports only",
					fault.Device, fault.Interface)
			}
			iface.Duplex = "half"

			continue
		}
		iface.Faults = append(iface.Faults, converter.InterfaceFault{
			Type: fault.Type, Value: fault.Value,
		})
		// A saturation fault is a rate, and the runtime adds it to whatever the
		// interface already carries. Leaving the generated band underneath it
		// reports the sum: measured, an 88% fault on the hospital's 70% band
		// served 158% utilization, which is not a number any interface can
		// report. Authoring the band away restores what the retired
		// Request.Congestion did by assignment.
		if fault.Type == faultHighUtilization {
			iface.InUtilization = 0
			iface.OutUtilization = 0
		}
	}

	return nil
}

func findAuthoredDevice(authored *converter.Config, name string) *converter.Device {
	for index := range authored.Devices {
		if authored.Devices[index].Name == name {
			return &authored.Devices[index]
		}
	}

	return nil
}

func findAuthoredInterface(authored *converter.Config, device, name string) *converter.Interface {
	for deviceIndex := range authored.Devices {
		if authored.Devices[deviceIndex].Name != device {
			continue
		}
		for index := range authored.Devices[deviceIndex].Interfaces {
			if authored.Devices[deviceIndex].Interfaces[index].Name == name {
				return &authored.Devices[deviceIndex].Interfaces[index]
			}
		}
	}

	return nil
}
