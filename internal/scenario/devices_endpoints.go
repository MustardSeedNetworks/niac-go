package scenario

import (
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

func serviceRoles() []string {
	return []string{"DNS", "DHCP", workloadServiceRole, "FILE", "NMS", "PERF"}
}

// workloadServiceRole is the service slot a vertical fills with the system it
// runs on. The other five are infrastructure every site has; this one is
// usually the busiest and most recognisable server on a discovery map, so a
// hospital's reads as its PACS archive rather than as a generic app server.
const workloadServiceRole = "APP"

// serviceIdentity names a site service and describes it in sysDescr. Only the
// workload slot varies by vertical; campus keeps a plain application server,
// which is the realism doc's "deliberately ordinary".
func serviceIdentity(profile, role string) (string, string) {
	if role != workloadServiceRole {
		return role, role + " service"
	}
	switch profile {
	case "hospital":
		return "PACS", "PACS archive"
	case "manufacturing":
		return "HIST", "SCADA historian"
	case "warehouse":
		return "WMS", "warehouse management system"
	case "retail":
		return "BOS", "retail back-office server"
	case "service-provider":
		return "PROV", "subscriber provisioning server"
	default:
		return role, role + " service"
	}
}

func serviceName(profile, role string) string {
	name, _ := serviceIdentity(profile, role)
	return name
}

// workloadSystem is one of a vertical's systems beyond the one its workload
// slot carries. The realism doc lists what each vertical runs; campus and
// enterprise-scale share a profile, are deliberately ordinary and run none, which
// also keeps enterprise-scale at its pinned size.
type workloadSystem struct {
	name, description, httpServer string
}

func workloadSystems(profile string) []workloadSystem {
	switch profile {
	case "hospital":
		return []workloadSystem{
			{"EMR", "electronic medical record system", "Microsoft-IIS/10.0"},
			{"LIS", "laboratory information system", "Microsoft-IIS/10.0"},
			{"RX", "pharmacy system", "Microsoft-IIS/10.0"},
		}
	case "manufacturing":
		return []workloadSystem{
			{"MES", "manufacturing execution system", "Microsoft-IIS/10.0"},
			{"OPC", "OPC UA server", "Microsoft-IIS/10.0"},
		}
	case "warehouse":
		return []workloadSystem{{"LBL", "label and print server", "Microsoft-IIS/10.0"}}
	case "retail":
		return []workloadSystem{{"INV", "inventory and pricing server", "nginx"}}
	case "service-provider":
		return []workloadSystem{{"AAA", "RADIUS and AAA server", "nginx"}}
	default:
		return nil
	}
}

// workloadSystemHost places the systems straight after the service servers on
// the servers VLAN, below the wireless controllers at controllerHostOffset. A
// vertical with more systems than that gap holds collides with a controller,
// and the config validator rejects the pack for the duplicate address.
func workloadSystemHost(index int) int {
	return serviceHostOffset + len(serviceRoles()) + index
}

// dataCentreSystem is one device of the shared storage, virtualisation and
// backup tier: its name below the site code, its catalog role, the sysDescr
// its platform reports, the interface it uplinks on and the Server header of
// its management UI.
type dataCentreSystem struct {
	name, role, sysDescr, nic, httpServer string
}

// dataCentreTier is what a vertical's workload systems run on and are backed
// up by. An organization keeps one in its main building rather than one per
// site, so it sits at the pack's first site. Campus and enterprise-scale run no
// workload systems and carry none, which also keeps enterprise-scale at its
// pinned size.
//
// The ESXi host serves its client over HTTPS alone: that client sends no Server
// header, and the simulator's default one would name the simulator.
func dataCentreTier(request Request, site Site) []dataCentreSystem {
	if len(workloadSystems(request.EndpointProfile)) == 0 || site.Code != request.Sites[0].Code {
		return nil
	}
	return []dataCentreSystem{
		{"ESX", "hypervisor", "VMware ESXi 8.0.3 build-24022510 VMware, Inc. x86_64", "vmnic0", ""},
		{"SAN", "storage-array", "NetApp Release 9.15.1P7: Thu Jan 16 06:12:43 UTC 2025", "e0a", "libzapid-httpd"},
		{
			"BKP", "backup-server",
			"Hardware: Intel64 Family 6 Model 143 Stepping 8 AT/AT COMPATIBLE - " +
				"Software: Windows Version 6.3 (Build 20348 Multiprocessor Free)",
			"Ethernet0", "Microsoft-IIS/10.0",
		},
	}
}

// dataCentreHost places the tier on the servers VLAN straight above the highest
// address a site's wireless controllers can take, so neither moves the other.
func dataCentreHost(index int) int {
	return controllerHostOffset + maxWirelessControllers + index
}

func buildSiteEndpoints(request Request, site Site, links linkMap) []converter.Device {
	workstationCount := request.Counts.AccessSwitches * request.Counts.WorkstationsPerAccess
	devices := make([]converter.Device, 0, workstationCount+len(serviceRoles())+
		request.Counts.WirelessControllers+len(workloadSystems(request.EndpointProfile))+
		len(dataCentreTier(request, site))+1)
	for accessIndex := 1; accessIndex <= request.Counts.AccessSwitches; accessIndex++ {
		for slot := 1; slot <= request.Counts.WorkstationsPerAccess; slot++ {
			index := (accessIndex-1)*request.Counts.WorkstationsPerAccess + slot
			devices = append(devices, endpointDevice(
				request, site, index, accessIndex, slot,
				siteIP(site, vlanData, workstationHostOffset+index),
			))
		}
	}
	devices = append(devices, medEndpoints(request, site, workstationCount)...)
	devices = append(devices, buildWirelessStations(request, site)...)
	for index, role := range serviceRoles() {
		devices = append(devices, serviceServer(request, site, role, index+1, links))
	}
	for index := 1; index <= request.Counts.WirelessControllers; index++ {
		devices = append(devices, wirelessController(request, site, index, links))
	}
	for index, system := range workloadSystems(request.EndpointProfile) {
		devices = append(devices, workloadServer(request, site, system, index+1, links))
	}
	for index, system := range dataCentreTier(request, site) {
		devices = append(devices, dataCentreServer(request, site, system, index+1, links))
	}
	return append(devices, secondaryDNSServer(request, site, links))
}

// secondaryDNSServerName is the site's second resolver below the site code. It
// is appended after every other server rather than added to serviceRoles, whose
// order fixes the address, identity and leaf port of every service and workload
// server; a new role there would move all of them.
const secondaryDNSServerName = "DNS02"

func secondaryDNSName(site Site) string {
	return site.Code + "-" + secondaryDNSServerName
}

// secondaryDNSServer answers exactly what DNS01 does, so a client handed both
// by DHCP gets the same answer from either and a tester's DNS test can fail
// over between them.
func secondaryDNSServer(request Request, site Site, links linkMap) converter.Device {
	address := siteIP(site, vlanServers, secondaryDNSServerHost)
	_, description := serviceIdentity(request.EndpointProfile, "DNS")
	// The host number keys the identity, as for the data centre tier, so it
	// cannot repeat a service or workload server's position.
	spec := deviceSpec{
		name: secondaryDNSName(site), role: "server", index: secondaryDNSServerHost,
		ips: []string{address}, site: &site,
		sysDescr: fmt.Sprintf("Dell PowerEdge R660 %s secondary %s", site.Code, description),
		interfaces: []converter.Interface{
			newInterface(
				"eth0",
				siteNetworkName(site, "servers"),
				address+"/24",
				speedTenGigabit,
				secondaryDNSServerName+" service uplink",
			),
		},
		vlan: vlanServers,
	}
	applyServiceCapabilities(request, site, "DNS", &spec)
	return managedDevice(request, spec, links)
}

// siteDNSServers is option 6 for every pool a site leases: the primary
// resolver, then the secondary.
func siteDNSServers(site Site) []string {
	return []string{siteIP(site, vlanServers, dnsServerHost), siteIP(site, vlanServers, secondaryDNSServerHost)}
}

func dataCentreServer(request Request, site Site, system dataCentreSystem, index int, links linkMap) converter.Device {
	host := dataCentreHost(index)
	address := siteIP(site, vlanServers, host)
	// The host number, not the tier position, keys the MAC: the tier shares
	// the server identity code with the services and workload systems, whose
	// positions it would otherwise repeat.
	spec := deviceSpec{
		name: site.Code + "-" + system.name + "01", role: system.role, index: host,
		ips: []string{address}, site: &site, sysDescr: system.sysDescr,
		interfaces: []converter.Interface{newInterface(
			system.nic, siteNetworkName(site, "servers"), address+"/24", speedTenGigabit,
			system.name+" service uplink",
		)},
		vlan: vlanServers, services: packServices(system.role),
	}
	if system.httpServer != "" {
		spec.http = &converter.HTTPConfig{Enabled: true, ServerName: system.httpServer}
	}
	return managedDevice(request, spec, links)
}

func workloadServer(request Request, site Site, system workloadSystem, index int, links linkMap) converter.Device {
	address := siteIP(site, vlanServers, workloadSystemHost(index))
	return managedDevice(request, deviceSpec{
		name: site.Code + "-" + system.name + "01", role: "server", index: len(serviceRoles()) + index,
		ips: []string{address}, site: &site,
		sysDescr: fmt.Sprintf("Dell PowerEdge R660 %s %s", site.Code, system.description),
		interfaces: []converter.Interface{newInterface(
			"eth0", siteNetworkName(site, "servers"), address+"/24", speedTenGigabit,
			system.name+" service uplink",
		)},
		vlan: vlanServers, http: &converter.HTTPConfig{Enabled: true, ServerName: system.httpServer},
		services: packServices(system.name), hl7: packHL7(request.EndpointProfile),
	}, links)
}

func serviceServer(request Request, site Site, role string, index int, links linkMap) converter.Device {
	vlan, network := servicePlacement(role)
	address := siteIP(site, vlan, serviceHostOffset+index)
	name, description := serviceIdentity(request.EndpointProfile, role)
	spec := deviceSpec{
		name: site.Code + "-" + name + "01", role: "server", index: index,
		ips: []string{address}, site: &site,
		sysDescr: fmt.Sprintf("Dell PowerEdge R660 %s %s", site.Code, description),
		interfaces: []converter.Interface{newInterface(
			"eth0", siteNetworkName(site, network), address+"/24", speedTenGigabit, name+" service uplink",
		)},
		vlan: vlan, services: packServices(role),
	}
	applyServiceCapabilities(request, site, role, &spec)
	return managedDevice(request, spec, links)
}

func servicePlacement(role string) (int, string) {
	if role == "DHCP" {
		return vlanData, "data"
	}
	return vlanServers, "servers"
}

func applyServiceCapabilities(request Request, site Site, role string, spec *deviceSpec) {
	switch role {
	case "DNS":
		records := siteDNSRecords(request, site)
		// A site resolver holds the site's names and forwards the rest to the
		// lab edge, which answers for every scenario host and the internet.
		spec.dns = &converter.DNSServer{
			ForwardRecords: records, ReverseRecords: records, Forwarders: []string{transitGateway},
		}
	case "DHCP":
		spec.dhcp = &converter.DhcpServer{
			ServerIdentifier:  siteIP(site, vlanData, dhcpServerHost),
			Router:            siteIP(site, vlanData, primaryCoreGatewayHost),
			SubnetMask:        "255.255.255.0",
			DomainNameServers: siteDNSServers(site),
			PoolStart:         siteIP(site, vlanData, dhcpPoolStartHost),
			PoolEnd:           siteIP(site, vlanData, dhcpPoolEndHost),
		}
		if request.Counts.WirelessClientsPerAP > 0 {
			spec.dhcp.Scopes = []converter.DhcpScope{{
				PoolStart: siteIP(site, vlanWiFiCorp, dhcpPoolStartHost),
				PoolEnd:   siteIP(site, vlanWiFiCorp, dhcpPoolEndHost),
				Router:    siteIP(site, vlanWiFiCorp, primaryCoreGatewayHost),
			}}
		}
	case workloadServiceRole:
		spec.http = &converter.HTTPConfig{Enabled: true, ServerName: "Microsoft-IIS/10.0"}
		if request.EndpointProfile == "hospital" {
			// The PACS archive is the DICOM peer of every modality.
			spec.dicom = &converter.DICOMConfig{Enabled: true}
		}
	case "FILE":
		spec.netbios = &converter.NetbiosConfig{
			Enabled: true, Name: site.Code + "-FILE01", Workgroup: "DEMO", NodeType: "H",
			Services: []string{"workstation", "fileserver"},
		}
	case "NMS":
		spec.http = &converter.HTTPConfig{Enabled: true, ServerName: "Grafana"}
	case "PERF":
		spec.iperf3 = &converter.IPerf3Config{Enabled: true, Port: performanceTestPort}
		spec.reflector = &converter.ReflectorConfig{
			LatencyMs: performanceLatencyMillis, JitterMs: performanceJitterMillis, DSCP: true,
		}
	default:
		panic("unknown service role: " + role)
	}
}

func siteDNSRecords(request Request, site Site) []converter.DNSRecord {
	roles := serviceRoles()
	workstationCount := request.Counts.AccessSwitches * request.Counts.WorkstationsPerAccess
	records := make([]converter.DNSRecord, 0, len(roles)+1+len(workloadSystems(request.EndpointProfile))+
		len(dataCentreTier(request, site))+workstationCount)
	for index, role := range roles {
		vlan, _ := servicePlacement(role)
		records = append(records, converter.DNSRecord{
			Name: fmt.Sprintf("%s-%s01.%s", strings.ToLower(site.Code),
				strings.ToLower(serviceName(request.EndpointProfile, role)), request.Domain),
			IP: siteIP(site, vlan, serviceHostOffset+index+1), TTL: dnsRecordTTL,
		})
	}
	records = append(records, converter.DNSRecord{
		Name: strings.ToLower(secondaryDNSName(site)) + "." + request.Domain,
		IP:   siteIP(site, vlanServers, secondaryDNSServerHost), TTL: dnsRecordTTL,
	})
	for index, system := range workloadSystems(request.EndpointProfile) {
		records = append(records, converter.DNSRecord{
			Name: fmt.Sprintf("%s-%s01.%s", strings.ToLower(site.Code), strings.ToLower(system.name),
				request.Domain),
			IP: siteIP(site, vlanServers, workloadSystemHost(index+1)), TTL: dnsRecordTTL,
		})
	}
	for index, system := range dataCentreTier(request, site) {
		records = append(records, converter.DNSRecord{
			Name: fmt.Sprintf("%s-%s01.%s", strings.ToLower(site.Code), strings.ToLower(system.name),
				request.Domain),
			IP: siteIP(site, vlanServers, dataCentreHost(index+1)), TTL: dnsRecordTTL,
		})
	}
	for accessIndex := 1; accessIndex <= request.Counts.AccessSwitches; accessIndex++ {
		for slot := 1; slot <= request.Counts.WorkstationsPerAccess; slot++ {
			index := (accessIndex-1)*request.Counts.WorkstationsPerAccess + slot
			records = append(records, converter.DNSRecord{
				Name: strings.ToLower(wiredEndpointName(request, site, accessIndex, slot)) + "." + request.Domain,
				IP:   siteIP(site, vlanData, workstationHostOffset+index), TTL: dnsRecordTTL,
			})
		}
	}
	return append(records, wirelessStationDNSRecords(request, site)...)
}

func wirelessController(request Request, site Site, index int, links linkMap) converter.Device {
	address := siteIP(site, vlanServers, controllerHostOffset+index)
	return managedDevice(request, deviceSpec{
		name: wirelessControllerName(site, index), role: "controller", index: index,
		ips: []string{address}, site: &site,
		sysDescr: fmt.Sprintf("Cisco Catalyst 9800-L %s wireless controller %d", site.Code, index),
		interfaces: []converter.Interface{newInterface(
			"TenGigabitEthernet0/0/0", siteNetworkName(site, "servers"), address+"/24", speedTenGigabit,
			"Wireless control plane",
		)},
		vlan: vlanServers, http: &converter.HTTPConfig{Enabled: true, ServerName: "Cisco IOS XE"},
		services: packServices("controller"),
	}, links)
}

// medEndpoints appends the phones and cameras that make LLDP-MED visible.
//
// They are appended rather than mixed into the wired round-robin on purpose.
// Adding two kinds to that rotation changes which kind every later slot gets,
// so 13 of the hospital pack's existing devices became different devices --
// and the pack's Link-Live acceptance was verified against those exact 75.
// Appending leaves every verified device where it was and makes the diff
// purely additive.
func medEndpoints(request Request, site Site, workstationCount int) []converter.Device {
	counts := map[string]int{"voip-phone": medPhonesPerSite, "ip-camera": medCamerasPerSite}
	order := []string{"voip-phone", "ip-camera"}

	devices := make([]converter.Device, 0, medPhonesPerSite+medCamerasPerSite)
	offset := workstationCount
	for _, role := range order {
		for index := 1; index <= counts[role]; index++ {
			offset++
			devices = append(devices, medEndpoint(request, site, role, index, offset))
		}
	}

	return devices
}

const (
	// medPhonesPerSite and medCamerasPerSite are deliberately small: they exist
	// so a discovery tool has something to classify by MED, not to model a real
	// handset count. Growing them re-signs every pack manifest.
	medPhonesPerSite  = 2
	medCamerasPerSite = 1
)

// medEndpoint builds one MED-advertising endpoint.
func medEndpoint(request Request, site Site, role string, index, hostOffset int) converter.Device {
	profile := profileByRole(role)
	prefix := "PHONE"
	if role == "ip-camera" {
		prefix = "CAM"
	}
	name := fmt.Sprintf("%s-%s-%02d", site.Code, prefix, index)
	address := siteIP(site, vlanVoiceIoT, workstationHostOffset+hostOffset)
	access := newInterface(
		"eth0",
		siteNetworkName(site, "voice-iot"),
		address+"/24",
		speedOneGigabit,
		profile.Platform+" access",
	)
	access.InUtilization, access.OutUtilization = baselineLoad(name+"/eth0", loadEndpoint)

	device := converter.Device{
		Name: name, Type: profile.DeviceType, Vendor: profile.Vendor,
		// hostOffset, not index: it continues the wired endpoints' numbering, so
		// a phone and a camera at index 1 cannot land on the same MAC as each
		// other or on the first workstation's.
		MACSuffix: identitySuffix(&site, role, hostOffset), IPs: []string{address}, VLAN: vlanVoiceIoT,
		Interfaces: []converter.Interface{access},
		Icmp:       &converter.IcmpConfig{Enabled: true, TTL: unixTTL},
		SnmpAgent: &converter.SnmpAgent{
			Community: request.SNMPCommunity, SysName: name,
			SysDescr:    profile.Platform + ", " + profile.Software,
			SysLocation: site.Location, SysContact: "netops@" + request.Domain,
		},
		Mdns: &converter.MdnsConfig{
			Enabled: true, Hostname: strings.ToLower(name),
			Services: packMDNSServices(role, profile),
		},
		HTTP: packHTTP(role), Services: packServices(role),
		Properties: map[string]string{
			"role": role, "site": site.Code, "model": profile.Model,
			"platform": profile.Platform, "software": profile.Software,
		},
		SIP:   packSIP(role, profile),
		ONVIF: packONVIF(role, profile),
		Lldp: &converter.LldpConfig{
			Enabled:           true,
			SystemDescription: profile.Platform + " - " + name,
			MED:               medProfileFor(role, profile, apSerialNumber(identitySuffix(&site, role, hostOffset))),
		},
	}

	return device
}

// medProfileFor is the MED block each endpoint class advertises.
//
// A phone is a class III communication device on a tagged voice VLAN; a camera
// is a class II media endpoint on the same segment. Both draw PoE, which is
// what a switch reads to budget power.
func medProfileFor(role string, profile DeviceProfile, serial string) *converter.LldpMedConfig {
	deviceType, application, watts := "endpoint_class3", "voice", medPhoneTenthWatts
	if role == "ip-camera" {
		deviceType, application, watts = "endpoint_class2", "streaming_video", medCameraTenthWatts
	}

	return &converter.LldpMedConfig{
		DeviceType: deviceType,
		NetworkPolicies: []converter.LldpMedNetworkPolicy{{
			Application: application, Tagged: true, VLANID: vlanVoiceIoT,
			Priority: medVoicePriority, DSCP: medVoiceDSCP,
		}},
		Power: &converter.LldpMedPower{
			DeviceType: "pd", Source: "pse", Priority: "high", ValueTenthWatts: watts,
		},
		Inventory: &converter.LldpMedInventory{
			SoftwareRevision: profile.Software,
			SerialNumber:     serial,
			Manufacturer:     profile.Vendor,
			ModelName:        profile.Model,
		},
	}
}

const (
	// medPhoneTenthWatts is a class-2 handset's draw; medCameraTenthWatts a
	// class-3 PTZ camera's. Both in the TLV's own 0.1 W unit.
	medPhoneTenthWatts  = 65
	medCameraTenthWatts = 128
	medVoicePriority    = 5
	medVoiceDSCP        = 46
)
