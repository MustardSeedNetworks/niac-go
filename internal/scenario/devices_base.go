package scenario

import (
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

type deviceSpec struct {
	name       string
	role       string
	index      int
	ips        []string
	site       *Site
	interfaces []converter.Interface
	routes     []converter.Route
	vlan       int
	sysDescr   string
	model      string
	platform   string
	software   string
	dhcp       *converter.DhcpServer
	dns        *converter.DNSServer
	http       *converter.HTTPConfig
	services   []string
	netbios    *converter.NetbiosConfig
	iperf3     *converter.IPerf3Config
	reflector  *converter.ReflectorConfig
	poe        *converter.PoeConfig
	stp        *converter.StpConfig
	icmpv6     *converter.Icmpv6Config
	dicom      *converter.DICOMConfig
	hl7        *converter.HL7Config
}

func managedDevice(request Request, spec deviceSpec, links linkMap) converter.Device {
	profile := profileByRole(spec.role)
	model, platform, software := profile.Model, profile.Platform, profile.Software
	if spec.model != "" {
		model = spec.model
	}
	if spec.platform != "" {
		platform = spec.platform
	}
	if spec.software != "" {
		software = spec.software
	}
	interfaces := append([]converter.Interface(nil), spec.interfaces...)
	interfaces = addLinkedInterfaces(interfaces, links[spec.name])
	applyBaselineUtilization(spec.name, spec.role, interfaces, links[spec.name])
	properties := map[string]string{
		"role": spec.role, "model": model, "platform": platform,
		"software": software, "sysObjectID": profile.SysObjectID,
	}
	if spec.site != nil {
		properties["site"] = spec.site.Code
	}
	if spec.role == "ap" {
		properties["wifiStandard"] = "Wi-Fi 7"
	}

	location := "Global WAN"
	if spec.site != nil {
		location = spec.site.Location
	}
	macSuffix := identitySuffix(spec.site, spec.role, spec.index)
	device := converter.Device{
		Name: spec.name, Type: profile.DeviceType, Vendor: profile.Vendor,
		MACSuffix: macSuffix, IPs: spec.ips,
		VLAN: spec.vlan, Interfaces: interfaces, Routes: siteDeviceRoutes(spec),
		SnmpAgent: &converter.SnmpAgent{
			Community: request.SNMPCommunity, SysName: spec.name, SysDescr: spec.sysDescr,
			SysLocation: location, SysContact: "netops@" + request.Domain,
			Traps:    siteTraps(spec, request.SNMPCommunity),
			WalkFile: packWalk(profile),
		},
		Icmp:       &converter.IcmpConfig{Enabled: true, TTL: managedDeviceTTL},
		Icmpv6:     spec.icmpv6,
		TrunkPorts: authoredTrunkPorts(links[spec.name]), Properties: properties,
		Dhcp: spec.dhcp, DNS: spec.dns, HTTP: spec.http, Services: spec.services, Netbios: spec.netbios,
		IPerf3: spec.iperf3, Reflector: spec.reflector, Poe: spec.poe, Stp: spec.stp, DICOM: spec.dicom, HL7: spec.hl7,
		Syslog: siteSyslog(spec),
		Snmpv3: packSNMPv3(),
	}
	device.PortChannels = authoredPortChannels(links[spec.name])
	device.SSH, device.OSFingerprint = packSSH(spec.role, software)
	if platform != "" {
		device.Lldp = &converter.LldpConfig{
			Enabled: true, SystemDescription: platform + " - " + spec.name,
		}
		if profile.Vendor == "cisco" {
			device.Cdp = &converter.CdpConfig{
				Enabled: true, Platform: platform, SoftwareVersion: software,
			}
		}
	}
	if answersEntityMIB(profile.DeviceType) {
		device.SnmpAgent.AddMibs = chassisEntityMIBs(
			spec.name, profile.Vendor, model, platform, software, macSuffix)
	}
	if spec.role == "ap" {
		radios := apRadioIndexes(device.TrunkPorts, device.Interfaces)
		device.SnmpAgent.AddMibs = apDiscoveryMIBs(spec.name, spec.site.Code, radios)
		device.Wifi = accessPointWiFi(spec.site.Code, macSuffix, siteWirelessController(request, *spec.site))
		device.Lldp = withAccessPointMED(device.Lldp, profile, macSuffix)
	}

	return device
}

// siteDeviceRoutes gives a site device that authors no routes of its own the
// management default gateway a real one carries: `ip default-gateway` on a
// switch or access point, the default route on a server. The gateway is the
// primary core's SVI on the device's own VLAN. Without it every notification to
// the site collector, which sits on the servers VLAN, failed for want of a
// route (#2410).
func siteDeviceRoutes(spec deviceSpec) []converter.Route {
	if spec.site == nil || len(spec.routes) > 0 {
		return spec.routes
	}
	for _, iface := range spec.interfaces {
		if iface.Address != "" {
			return []converter.Route{route(
				"0.0.0.0/0", iface.Name, siteIP(*spec.site, spec.vlan, primaryCoreGatewayHost),
			)}
		}
	}
	return nil
}

func endpointDevice(
	request Request,
	site Site,
	index, accessIndex, slot int,
	address string,
) converter.Device {
	kind := wiredEndpointKind(request, accessIndex, slot)
	access := newInterface(
		"eth0",
		siteNetworkName(site, "data"),
		address+"/24",
		speedOneGigabit,
		"Wired client access",
	)
	return hostDevice(request, site, kind, hostPlacement{
		name: wiredEndpointName(request, site, accessIndex, slot), macSuffix: identitySuffix(&site, kind.role, index),
		address: address, vlan: vlanData, nic: access,
	})
}

// hostPlacement is where one end host sits: its name, identity, address and
// the one interface it reaches the network on.
type hostPlacement struct {
	name      string
	macSuffix uint32
	address   string
	vlan      int
	nic       converter.Interface
}

// hostDevice builds an end host of one kind, wired or wireless; only its
// placement differs.
func hostDevice(request Request, site Site, kind endpointKind, placement hostPlacement) converter.Device {
	profile := profileByRole(kind.role)
	name := placement.name
	access := placement.nic
	// Every endpoint of a kind has the same interface name, so the seed carries
	// the device name too or the whole fleet reads one identical number.
	access.InUtilization, access.OutUtilization = baselineLoad(name+"/"+access.Name, loadEndpoint)
	device := converter.Device{
		Name: name, Type: profile.DeviceType, Vendor: profile.Vendor,
		MACSuffix: placement.macSuffix, IPs: []string{placement.address}, VLAN: placement.vlan,
		Interfaces: []converter.Interface{access},
		Icmp:       &converter.IcmpConfig{Enabled: true, TTL: kind.ttl},
		OSFingerprint: &converter.OSFingerprintConfig{
			OSType: kind.osType, TTL: kind.ttl, WindowSize: kind.windowSize,
			MSS: windowsMSS, DontFragment: true,
		},
		Properties: map[string]string{
			"role": kind.role, "site": site.Code, "model": profile.Model,
			"platform": profile.Platform, "software": profile.Software,
		},
	}
	device.JetDirect = packJetDirect(profile)
	device.Ftp = packFTP(profile)
	device.DICOM = packDICOM(kind.role)
	device.Modbus = packModbus(kind.role)
	device.EtherNetIP = packEtherNetIP(kind.role, name)
	if !kind.personalComputer {
		// Appliances answer SNMP for their own identity. A discovery tool names
		// a host from sysName first and only falls back to a reverse lookup,
		// which it resolves through its own resolver rather than the simulated
		// one — so without an agent here these render as bare IP addresses on
		// the map. Infusion pumps, imaging, patient monitors, PLCs and label
		// printers carry an agent in the real world too, and a discovery tool
		// is meant to file them as managed rather than as ordinary hosts.
		device.SnmpAgent = &converter.SnmpAgent{
			Community: request.SNMPCommunity, SysName: name,
			// Platform and software already read the way a real agent reports
			// itself ("Siemens Healthineers MR imaging system, Embedded clinical
			// software"). The raw vendor field is a lowercase lookup key and
			// renders as "siemens MAGNETOM Vida" on a discovery map.
			SysDescr:    profile.Platform + ", " + profile.Software,
			SysLocation: site.Location, SysContact: "netops@" + request.Domain,
			WalkFile: packWalk(profile),
		}
		device.Properties["sysObjectID"] = profile.SysObjectID
	}
	if kind.osType == "windows" {
		device.Netbios = &converter.NetbiosConfig{
			Enabled: true, Name: name, Workgroup: "DEMO", NodeType: "H", Services: []string{"workstation"},
		}
	} else {
		// Windows announces itself over NetBIOS; everything else - Apple
		// hardware, printers, and the embedded Linux inside clinical and
		// industrial gear - uses multicast DNS. A device with neither is
		// unnamed to a browser.
		device.Mdns = &converter.MdnsConfig{
			Enabled: true, Hostname: strings.ToLower(name),
			Services: packMDNSServices(kind.role, profile),
		}
	}
	return device
}

// packMDNSServices advertises the services a device of this class offers. A
// printer that does not answer a print-service browse is just an unnamed host
// to anything looking for printers. IPP is announced by the HP alone: Zebra's
// guide says its printers cannot be found that way yet. A web page is announced
// only where one is served; the other devices announce their name alone.
func packMDNSServices(role string, profile DeviceProfile) []converter.MdnsService {
	const (
		ippPort  = 631
		rawPort  = 9100
		httpPort = 80
	)

	switch {
	case profile.DeviceType == "printer":
		services := []converter.MdnsService{{Type: "_pdl-datastream._tcp", Port: rawPort}}
		if profile.Vendor == "hewlett packard" {
			services = append(services,
				converter.MdnsService{Type: "_ipp._tcp", Port: ippPort, TXT: []string{"rp=ipp/print"}})
		}
		return services
	case packHTTP(role) != nil:
		return []converter.MdnsService{{Type: "_http._tcp", Port: httpPort}}
	default:
		return nil
	}
}

func newInterface(
	name, network, address string,
	speed int,
	description string,
) converter.Interface {
	interfaceType := "ethernet"
	mtu := standardMTU
	switch {
	case strings.HasPrefix(name, "Vlan"):
		interfaceType = "l2vlan"
		mtu = 9000
	case strings.HasPrefix(name, "Loopback"):
		interfaceType = "loopback"
		mtu = 65535
	case speed >= speedTenGigabit:
		mtu = 9000
	}
	return converter.Interface{
		Name: name, Type: interfaceType, Network: network, Address: address,
		MTU: mtu, Speed: speed, Duplex: "full", AdminStatus: "up", OperStatus: "up",
		Description: description,
	}
}

func addLinkedInterfaces(interfaces []converter.Interface, links []link) []converter.Interface {
	byName := make(map[string]int, len(interfaces))
	for index := range interfaces {
		byName[interfaces[index].Name] = index
	}
	for _, peer := range links {
		bundleSpeed := 0
		for position, member := range peer.members {
			speed := interfaceSpeed(member)
			bundleSpeed += speed
			iface := newInterface(member, "", "", speed,
				fmt.Sprintf("to %s %s", peer.remoteDevice, peer.remoteMembers[position]))
			iface.VLANs = append([]int(nil), peer.vlans...)
			interfaces = append(interfaces, iface)
		}
		description := fmt.Sprintf("to %s %s", peer.remoteDevice, peer.remoteInterface)
		if peer.channel > 0 {
			// The aggregate is typed by its name, as ieee8023adLag; an
			// ethernet type would override that.
			iface := newInterface(peer.localInterface, "", "", bundleSpeed, description)
			iface.Type = ""
			iface.VLANs = append([]int(nil), peer.vlans...)
			interfaces = append(interfaces, iface)
			continue
		}
		if index, found := byName[peer.localInterface]; found {
			interfaces[index].Description = description
			interfaces[index].VLANs = append([]int(nil), peer.vlans...)
			continue
		}
		speed := interfaceSpeed(peer.localInterface)
		iface := newInterface(peer.localInterface, "", "", speed, description)
		iface.VLANs = append([]int(nil), peer.vlans...)
		byName[peer.localInterface] = len(interfaces)
		interfaces = append(interfaces, iface)
	}
	return interfaces
}

func interfaceSpeed(name string) int {
	switch {
	case strings.HasPrefix(name, "HundredGigabit"):
		return speedHundredGigabit
	case strings.HasPrefix(name, "TenGigabit"), strings.HasPrefix(name, "mGigabit"):
		return speedTenGigabit
	default:
		return speedOneGigabit
	}
}

func authoredPortChannels(links []link) []converter.PortChannel {
	var channels []converter.PortChannel
	for _, peer := range links {
		if peer.channel == 0 {
			continue
		}
		channels = append(channels, converter.PortChannel{
			ID: peer.channel, Members: append([]string(nil), peer.members...), Mode: "active",
		})
	}
	return channels
}

func authoredTrunkPorts(links []link) []converter.TrunkPort {
	ports := make([]converter.TrunkPort, 0, len(links))
	for _, peer := range links {
		ports = append(ports, converter.TrunkPort{
			Interface: peer.localInterface, VLANs: append([]int(nil), peer.vlans...),
			NativeVLAN: nativeVLAN(peer.vlans), RemoteDevice: peer.remoteDevice,
			RemoteInterface: peer.remoteInterface, FDBOnly: peer.fdbOnly,
		})
	}
	return ports
}

func nativeVLAN(vlans []int) int {
	if len(vlans) == 0 {
		return 0
	}
	for _, vlan := range vlans {
		if vlan == vlanManagement {
			return vlan
		}
	}
	return vlans[0]
}

// Access points draw PoE and carry the voice and guest policies their clients
// use, so they advertise LLDP-MED. Without it a discovery tool sees an
// anonymous endpoint where a pack means to show an access point, which is what
// a tester checking the hospital pack against a real one notices first.
func withAccessPointMED(
	lldp *converter.LldpConfig,
	profile DeviceProfile,
	macSuffix uint32,
) *converter.LldpConfig {
	if lldp == nil {
		return nil
	}

	lldp.MED = &converter.LldpMedConfig{
		// An access point is the network's side of the MED conversation: it
		// tells attached endpoints which VLAN and priority to use.
		DeviceType: "network_connectivity",
		NetworkPolicies: []converter.LldpMedNetworkPolicy{
			{Application: "voice", Tagged: true, VLANID: vlanVoiceIoT, Priority: apVoicePriority, DSCP: apVoiceDSCP},
		},
		Power: &converter.LldpMedPower{
			DeviceType:      "pd",
			Source:          "pse",
			Priority:        "high",
			ValueTenthWatts: apPowerTenthWatts,
		},
		Inventory: &converter.LldpMedInventory{
			SoftwareRevision: profile.Software,
			SerialNumber:     apSerialNumber(macSuffix),
			Manufacturer:     profile.Vendor,
			ModelName:        profile.Model,
		},
	}

	return lldp
}

// apSerialNumber derives a stable, obviously-simulated serial from the device's
// MAC suffix, so two access points in a pack never share one.
func apSerialNumber(macSuffix uint32) string {
	return fmt.Sprintf("NIAC%06X", macSuffix)
}

const (
	// apVoicePriority is the 802.1p priority a voice policy advertises.
	apVoicePriority = 5
	// apVoiceDSCP is expedited forwarding, what voice traffic is marked with.
	apVoiceDSCP = 46
	// apPowerTenthWatts is a Wi-Fi 7 access point's draw, in the TLV's own
	// 0.1 W units: 25.5 W, an 802.3at class 4 device.
	apPowerTenthWatts = 255
)

// packSNMPv3 is the USM user every managed device serves alongside the v2c
// community. Endpoint appliances stay v2c-only: the v3 surface is the
// infrastructure an NMS is configured to poll securely.
func packSNMPv3() *converter.Snmpv3Config {
	return &converter.Snmpv3Config{
		Enabled: true,
		Users: []converter.Snmpv3User{{
			Username:     defaultSNMPv3User,
			AuthProtocol: "sha256",
			AuthPassword: defaultSNMPv3AuthKey,
			PrivProtocol: "aes",
			PrivPassword: defaultSNMPv3PrivKey,
		}},
	}
}
