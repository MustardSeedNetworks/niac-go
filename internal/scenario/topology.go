package scenario

import "fmt"

func allTrunkVLANs() []int {
	return []int{vlanManagement, vlanData, vlanWiFiCorp, vlanWiFiGuest, vlanServers, vlanVoiceIoT}
}

type link struct {
	localInterface  string
	remoteDevice    string
	remoteInterface string
	vlans           []int
	fdbOnly         bool
	// channel is the port-channel number when the link is a bundle; members
	// are its physical ports, paired by position with remoteMembers.
	channel       int
	members       []string
	remoteMembers []string
}

type linkMap map[string][]link

func buildLinks(request Request) linkMap {
	links := make(linkMap)
	addEdge(links,
		endpoint{"LAB-EDGE-R1", "HundredGigabitEthernet0/0/1"},
		endpoint{"WAN-R1", "HundredGigabitEthernet0/0/1"}, []int{})
	addEdge(links,
		endpoint{"LAB-EDGE-R1", "HundredGigabitEthernet0/0/2"},
		endpoint{"WAN-R2", "HundredGigabitEthernet0/0/1"}, []int{})
	for siteIndex, site := range request.Sites {
		addSiteBackbone(links, site, siteIndex, request.Counts)
		addSiteLAN(links, site, request)
		addSiteEndpoints(links, site, request)
	}
	return links
}

type endpoint struct {
	device        string
	interfaceName string
}

func addEdge(links linkMap, left, right endpoint, vlans []int) {
	if vlans == nil {
		vlans = allTrunkVLANs()
	}
	leftVLANs := append([]int(nil), vlans...)
	rightVLANs := append([]int(nil), vlans...)
	links[left.device] = append(links[left.device], link{
		localInterface: left.interfaceName, remoteDevice: right.device,
		remoteInterface: right.interfaceName, vlans: leftVLANs,
	})
	links[right.device] = append(links[right.device], link{
		localInterface: right.interfaceName, remoteDevice: left.device,
		remoteInterface: left.interfaceName, vlans: rightVLANs,
	})
}

// bundleEnd is one side of a port-channel: its channel number on that device
// and its member ports.
type bundleEnd struct {
	device  string
	channel int
	members []string
}

func (end bundleEnd) interfaceName() string {
	return fmt.Sprintf("Port-channel%d", end.channel)
}

// addBundle joins two devices over a port-channel. The trunk is the bundle, so
// spanning tree, the bridge and the fabric see one link; the members carry the
// per-port discovery protocols.
func addBundle(links linkMap, left, right bundleEnd) {
	addEdge(links,
		endpoint{left.device, left.interfaceName()},
		endpoint{right.device, right.interfaceName()}, nil)
	leftLink := &links[left.device][len(links[left.device])-1]
	leftLink.channel, leftLink.members, leftLink.remoteMembers = left.channel, left.members, right.members
	rightLink := &links[right.device][len(links[right.device])-1]
	rightLink.channel, rightLink.members, rightLink.remoteMembers = right.channel, right.members, left.members
}

func addFDB(links linkMap, sw, interfaceName, remote, remoteInterface string, vlan int) {
	links[sw] = append(links[sw], link{
		localInterface: interfaceName, remoteDevice: remote, remoteInterface: remoteInterface,
		vlans: []int{vlan}, fdbOnly: true,
	})
}

func addMesh(links linkMap, left, right []string, prefix string, vlans []int) {
	index := 1
	for _, leftName := range left {
		for _, rightName := range right {
			interfaceName := fmt.Sprintf("%s%d", prefix, index)
			addEdge(links, endpoint{leftName, interfaceName}, endpoint{rightName, interfaceName}, vlans)
			index++
		}
	}
}

func addSiteBackbone(links linkMap, site Site, siteIndex int, counts Counts) {
	wan := numberedNames(site.Code+"-WAN-R", counts.SiteWANRouters)
	firewalls := numberedNames(site.Code+"-FW", counts.Firewalls)
	cores := numberedNames(site.Code+"-CORE-SW", counts.CoreSwitches)
	for index, wanName := range wan {
		provider := index%maxRedundantPeers + 1
		addEdge(links,
			endpoint{
				fmt.Sprintf("WAN-R%d", provider),
				fmt.Sprintf("HundredGigabitEthernet0/0/%d", siteIndex+firstSiteInterfaceIndex),
			},
			endpoint{wanName, "HundredGigabitEthernet0/0/1"}, []int{})
	}
	addMesh(links, wan, firewalls, "TenGigabitEthernet0/1/", []int{})
	addMesh(links, firewalls, cores, "HundredGigabitEthernet0/2/", []int{})
}

func addSiteLAN(links linkMap, site Site, request Request) {
	counts := request.Counts
	cores := numberedNames(site.Code+"-CORE-SW", counts.CoreSwitches)
	for distribution := 1; distribution <= counts.DistributionSwitches; distribution++ {
		distName := numberedName(site.Code+"-DIST-SW", distribution)
		for coreIndex, coreName := range cores {
			addBundle(links,
				bundleEnd{coreName, distribution, uplinkMembers(distribution)},
				bundleEnd{distName, coreIndex + 1, uplinkMembers(coreIndex + 1)})
		}
	}

	switch request.AccessLayer {
	case AccessLayerRing:
		addAccessRing(links, site, counts)
		addServerSwitches(links, site, counts)

		return
	case AccessLayerCollapsedCore:
		addAccessToCore(links, site, counts)
		addServerSwitches(links, site, counts)

		return
	case AccessLayerChain:
		addAccessChain(links, site, counts)
		addServerSwitches(links, site, counts)

		return
	case AccessLayerDualHomed:
	}

	distributionPairs := counts.DistributionSwitches / maxRedundantPeers
	accessPerPair := (counts.AccessSwitches + distributionPairs - 1) / distributionPairs
	for accessIndex := 1; accessIndex <= counts.AccessSwitches; accessIndex++ {
		pair := min((accessIndex-1)/accessPerPair, distributionPairs-1)
		firstDistribution := pair*maxRedundantPeers + 1
		distributionPort := (accessIndex-1)%accessPerPair + firstDistributionAccessPort
		for uplink := range maxRedundantPeers {
			distribution := firstDistribution + uplink
			addEdge(
				links,
				endpoint{
					numberedName(site.Code+"-DIST-SW", distribution),
					fmt.Sprintf("HundredGigabitEthernet1/0/%d", distributionPort),
				},
				endpoint{
					accessName(site, accessIndex),
					fmt.Sprintf("HundredGigabitEthernet1/0/%d", uplink+accessUplinkPortStart),
				},
				nil,
			)
		}
	}

	addServerSwitches(links, site, counts)
}

// uplinkMembers spreads a core-distribution bundle over two line cards, the
// way it is cabled so that losing a card leaves the bundle up. Port 1/0/n keeps
// the number the unbundled uplink had.
func uplinkMembers(port int) []string {
	return []string{
		fmt.Sprintf("HundredGigabitEthernet1/0/%d", port),
		fmt.Sprintf("HundredGigabitEthernet2/0/%d", port),
	}
}

func addServerSwitches(links linkMap, site Site, counts Counts) {
	cores := numberedNames(site.Code+"-CORE-SW", counts.CoreSwitches)
	for serverSwitch := 1; serverSwitch <= counts.ServerSwitches; serverSwitch++ {
		name := numberedName(site.Code+"-SRV-SW", serverSwitch)
		for coreIndex, coreName := range cores {
			addEdge(links,
				endpoint{coreName, fmt.Sprintf("HundredGigabitEthernet1/0/%d", serverSwitch+coreServerPortOffset)},
				endpoint{name, fmt.Sprintf("HundredGigabitEthernet1/0/%d", coreIndex+1)}, nil)
		}
	}
}

// addAccessToCore lands every access switch on both core switches. With no
// distribution tier the core is what the closets hang off, which is the whole
// point of collapsing it.
func addAccessToCore(links linkMap, site Site, counts Counts) {
	cores := numberedNames(site.Code+"-CORE-SW", counts.CoreSwitches)
	for accessIndex := 1; accessIndex <= counts.AccessSwitches; accessIndex++ {
		for coreIndex, coreName := range cores {
			addEdge(links,
				endpoint{
					coreName,
					fmt.Sprintf("HundredGigabitEthernet1/0/%d", accessIndex),
				},
				endpoint{
					accessName(site, accessIndex),
					fmt.Sprintf("HundredGigabitEthernet1/0/%d", coreIndex+accessUplinkPortStart),
				},
				nil)
		}
	}
}

// addAccessChain daisy-chains the access switches and uplinks only the head of
// the chain, which is how a store gets from the back office out along its lanes.
func addAccessChain(links linkMap, site Site, counts Counts) {
	for index := 1; index < counts.AccessSwitches; index++ {
		addEdge(links,
			endpoint{accessName(site, index), ringEastPort},
			endpoint{accessName(site, index+1), ringWestPort}, nil)
	}
	for distribution := 1; distribution <= maxRedundantPeers; distribution++ {
		addEdge(links,
			endpoint{
				numberedName(site.Code+"-DIST-SW", distribution),
				fmt.Sprintf("HundredGigabitEthernet1/0/%d", firstDistributionAccessPort),
			},
			endpoint{
				accessName(site, 1),
				fmt.Sprintf("HundredGigabitEthernet1/0/%d", distribution+accessUplinkPortStart-1),
			},
			nil)
	}
}

// addAccessRing closes the access tier into one ring and joins it to the
// distribution tier at two opposite points, so a break anywhere on the ring
// still leaves every cell a path out. Link-Live renders this as the loop it is
// rather than reducing it to a tree, which is what makes it worth generating.
func addAccessRing(links linkMap, site Site, counts Counts) {
	for index := 1; index <= counts.AccessSwitches; index++ {
		next := index%counts.AccessSwitches + 1
		addEdge(links,
			endpoint{accessName(site, index), ringEastPort},
			endpoint{accessName(site, next), ringWestPort}, nil)
	}
	for join := range maxRedundantPeers {
		accessIndex := join*counts.AccessSwitches/maxRedundantPeers + 1
		addEdge(links,
			endpoint{
				numberedName(site.Code+"-DIST-SW", join+1),
				fmt.Sprintf("HundredGigabitEthernet1/0/%d", firstDistributionAccessPort),
			},
			endpoint{
				accessName(site, accessIndex),
				fmt.Sprintf("HundredGigabitEthernet1/0/%d", accessUplinkPortStart),
			},
			nil)
	}
}

func addSiteEndpoints(links linkMap, site Site, request Request) {
	counts := request.Counts
	for accessIndex := 1; accessIndex <= counts.AccessSwitches; accessIndex++ {
		switchName := accessName(site, accessIndex)
		for slot := 1; slot <= counts.AccessPointsPerAccess; slot++ {
			addEdge(links,
				endpoint{switchName, fmt.Sprintf("TenGigabitEthernet1/0/%d", slot)},
				endpoint{accessPointName(site, accessIndex, slot), "mGigabitEthernet0"},
				[]int{vlanManagement, vlanWiFiCorp, vlanWiFiGuest})
		}
		for slot := 1; slot <= counts.WorkstationsPerAccess; slot++ {
			addFDB(links, switchName, fmt.Sprintf("GigabitEthernet1/0/%d", slot+workstationPortOffset),
				wiredEndpointName(request, site, accessIndex, slot), "eth0", vlanData)
		}
	}

	systems := workloadSystems(request.EndpointProfile)
	tier := dataCentreTier(request, site)
	services := make([]serverLeafPort, 0,
		len(serviceRoles())+counts.WirelessControllers+len(systems)+len(tier)+1)
	for _, role := range serviceRoles() {
		vlan, _ := servicePlacement(role)
		services = append(services, serverLeafPort{serviceName(request.EndpointProfile, role) + "01", "eth0", vlan})
	}
	for index := 1; index <= counts.WirelessControllers; index++ {
		services = append(services,
			serverLeafPort{fmt.Sprintf("WLC%02d", index), "TenGigabitEthernet0/0/0", vlanServers})
	}
	// After the controllers, so adding a vertical's system moves no port that
	// an existing server or controller already holds; the data centre tier
	// follows for the same reason.
	for _, system := range systems {
		services = append(services, serverLeafPort{system.name + "01", "eth0", vlanServers})
	}
	for _, system := range tier {
		services = append(services, serverLeafPort{system.name + "01", system.nic, vlanServers})
	}
	services = append(services, serverLeafPort{secondaryDNSServerName, "eth0", vlanServers})
	for index, service := range services {
		switchIndex := index%counts.ServerSwitches + 1
		addFDB(links, numberedName(site.Code+"-SRV-SW", switchIndex),
			fmt.Sprintf("TenGigabitEthernet1/0/%d", index+serverPortOffset), site.Code+"-"+service.name,
			service.nic, service.vlan)
	}
}

// serverLeafPort is one device patched into a site's server leaf: its name
// below the site code, the interface it uplinks on and the VLAN it lands in.
type serverLeafPort struct {
	name, nic string
	vlan      int
}
