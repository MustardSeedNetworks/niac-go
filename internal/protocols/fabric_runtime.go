package protocols

import (
	"bytes"
	"net"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/cabling"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/deviceclass"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

type fabricRuntime struct {
	binding           fabric.CompiledBinding
	topology          fabric.Topology
	attachmentNetwork string
	devicesByName     map[string]*config.Device
	interfacesByAddr  map[netip.Addr]fabricEndpoint
	attachmentRouters []fabricRouter
	// routesByDevice is every device's compiled IPv4 routes, read when no
	// device state holds the live table.
	routesByDevice map[*config.Device][]fabricRoute
	attachmentDHCP []*config.Device
	// dhcpRelays holds the relayed scope of each attachment DHCP server
	// that has no interface on the attachment network.
	dhcpRelays   map[*config.Device]fabricDHCPRelay
	deviceStates map[*config.Device]*devicestate.Store
	// placement is set when the bound attachment is a port pool; a
	// network-scoped attachment names no port to place a client on.
	placement *clientPlacement
	// hostMAC is the bound NIC's own address, the NIAC host's end of the real
	// cable. Its kernel talks on that link too, and libpcap reports those
	// frames like any client's.
	hostMAC net.HardwareAddr
	// cabling says which devices a dead link has cut off from the tester.
	cabling *cabling.Graph
	// interfacesByAddrV6 is kept apart from interfacesByAddr, whose readers
	// all mean an IPv4 address that device state can renumber.
	interfacesByAddrV6 map[netip.Addr]fabricEndpoint
}

type fabricEndpoint struct {
	device        *config.Device
	interfaceName string
	network       string
	mac           net.HardwareAddr
}

type fabricDHCPRelay struct {
	scope  fabric.DHCPScope
	mask   net.IPMask
	device *config.Device
}

type fabricRouter struct {
	device              *config.Device
	attachmentIP        netip.Addr
	attachmentInterface string
	mac                 net.HardwareAddr
}

type fabricRoute struct {
	destination netip.Prefix
	via         string
	nextHop     netip.Addr
	connected   bool
}

type fabricResolution struct {
	device         *config.Device
	replySourceMAC net.HardwareAddr
	routed         bool
	firstHopIP     netip.Addr
	firstHopMAC    net.HardwareAddr
	firstHopDevice *config.Device
	egressNetwork  string
	routeVia       string
}

type fabricNotificationEgress struct {
	device *config.Device
	source netip.Addr
	target netip.Addr
}

func newFabricRuntime(topology *fabric.Topology, cfg *config.Config) *fabricRuntime {
	if topology == nil || cfg == nil {
		return nil
	}

	runtime := &fabricRuntime{
		binding: topology.Binding,
		topology: fabric.Topology{
			Binding:     topology.Binding,
			Networks:    slices.Clone(topology.Networks),
			Interfaces:  slices.Clone(topology.Interfaces),
			Routes:      slices.Clone(topology.Routes),
			DHCPScopes:  slices.Clone(topology.DHCPScopes),
			Attachments: slices.Clone(topology.Attachments),
		},
		attachmentNetwork: topology.Binding.Network,
		hostMAC:           interfaceMAC(topology.Binding.Interface),
		devicesByName:     make(map[string]*config.Device, len(cfg.Devices)),
		interfacesByAddr:  make(map[netip.Addr]fabricEndpoint, len(topology.Interfaces)),
	}
	for i := range cfg.Devices {
		device := &cfg.Devices[i]
		runtime.devicesByName[device.Name] = device
	}
	runtime.indexInterfaces(topology.Interfaces)
	runtime.indexInterfacesV6(topology.Interfaces)
	runtime.indexAttachmentRouters(topology)
	runtime.indexRoutes(topology.Routes)
	runtime.indexAttachmentDHCP(topology.DHCPScopes)
	for _, attachment := range topology.Attachments {
		if attachment.Name == topology.Binding.Attachment {
			runtime.placement = newClientPlacement(attachment)
		}
	}

	return runtime
}

func (r *fabricRuntime) acceptsFrame(vlan int, tagged bool) bool {
	if r == nil {
		return true
	}

	switch r.binding.Mode {
	case fabric.ModeDirect, fabric.ModeAccess:
		return !tagged && vlan <= 0
	case fabric.ModeTrunk:
		return tagged && vlan == int(r.binding.AccessVLAN)
	default:
		return false
	}
}

func (r *fabricRuntime) acceptsIPv4Source(sourceIP, destinationIP net.IP, protocol uint8) bool {
	if r == nil {
		return true
	}
	source, sourceOK := netip.AddrFromSlice(sourceIP)
	destination, destinationOK := netip.AddrFromSlice(destinationIP)
	if !sourceOK || !destinationOK {
		return false
	}
	source = source.Unmap()
	destination = destination.Unmap()
	if source == netip.IPv4Unspecified() {
		return protocol == IPProtocolUDP &&
			destination == netip.AddrFrom4([4]byte{0xff, 0xff, 0xff, 0xff})
	}
	if !source.Is4() || source.IsMulticast() {
		return false
	}
	for _, network := range r.topology.Networks {
		if network.Name == r.attachmentNetwork {
			return config.ValidIPv4Host(network.Prefix, source)
		}
	}
	return false
}

func (r *fabricRuntime) indexAttachmentDHCP(scopes []fabric.DHCPScope) {
	r.dhcpRelays = make(map[*config.Device]fabricDHCPRelay)
	for _, scope := range scopes {
		if scope.Network != r.attachmentNetwork {
			continue
		}
		server := r.devicesByName[scope.Device]
		r.attachmentDHCP = append(r.attachmentDHCP, server)
		if scope.Relay.Device == "" {
			continue
		}
		r.dhcpRelays[server] = fabricDHCPRelay{
			scope:  scope,
			mask:   r.attachmentMask(),
			device: r.devicesByName[scope.Relay.Device],
		}
	}
}

func (r *fabricRuntime) attachmentMask() net.IPMask {
	for _, network := range r.topology.Networks {
		if network.Name == r.attachmentNetwork {
			return net.CIDRMask(network.Prefix.Bits(), network.Prefix.Addr().BitLen())
		}
	}
	return nil
}

// dhcpServerReachable reports whether an attachment DHCP server can answer
// right now: through its own attachment interface, or because its relay can
// still route a request to it.
func (r *fabricRuntime) dhcpServerReachable(server *config.Device) bool {
	relay, relayed := r.dhcpRelays[server]
	if !relayed {
		return r.deviceOnAttachment(server)
	}
	resolution, routed := r.resolveIPv4(relay.scope.Relay.Server, relay.device.MACAddress)
	return routed && resolution.device == server
}

func (r *fabricRuntime) indexInterfaces(interfaces []fabric.Interface) {
	for _, iface := range interfaces {
		device := r.devicesByName[iface.Device]
		if device == nil {
			continue
		}
		r.interfacesByAddr[iface.Address.Addr()] = fabricEndpoint{
			device: device, interfaceName: iface.Name,
			network: iface.Network, mac: cloneMAC(device.MACAddress),
		}
	}
}

func (r *fabricRuntime) indexAttachmentRouters(topology *fabric.Topology) {
	for _, iface := range topology.Interfaces {
		device := r.devicesByName[iface.Device]
		if iface.Network != r.attachmentNetwork || device == nil ||
			!deviceclass.RoutesIP(deviceclass.Parse(device.Type)) {
			continue
		}
		r.attachmentRouters = append(r.attachmentRouters, fabricRouter{
			device: device, attachmentIP: iface.Address.Addr(), attachmentInterface: iface.Name,
			mac: cloneMAC(device.MACAddress),
		})
	}
}

func (r *fabricRuntime) indexRoutes(routes []fabric.Route) {
	r.routesByDevice = make(map[*config.Device][]fabricRoute)
	for _, route := range routes {
		device := r.devicesByName[route.Device]
		if device == nil {
			continue
		}
		r.routesByDevice[device] = append(r.routesByDevice[device], fabricRoute{
			destination: route.Destination,
			via:         route.Via,
			nextHop:     route.NextHop,
			connected:   route.Connected,
		})
	}
}

func (r *fabricRuntime) resolveIPv4(
	dst netip.Addr,
	ingressMAC net.HardwareAddr,
) (fabricResolution, bool) {
	if r == nil || !dst.Is4() {
		return fabricResolution{}, false
	}
	endpoint, exists := r.endpointForAddress(dst)
	if !exists {
		return fabricResolution{}, false
	}
	if !r.interfaceAvailable(endpoint.device, endpoint.interfaceName) {
		return fabricResolution{}, false
	}
	if endpoint.network == r.attachmentNetwork {
		return fabricResolution{
			device: endpoint.device, replySourceMAC: cloneMAC(endpoint.mac), egressNetwork: endpoint.network,
		}, true
	}

	router, route := r.routeFor(dst, ingressMAC)
	if router == nil {
		return fabricResolution{}, false
	}
	firstHopIP, found := r.interfaceAddress(
		router.device,
		router.attachmentInterface,
		router.attachmentIP,
	)
	if !found {
		return fabricResolution{}, false
	}
	return fabricResolution{
		device: endpoint.device, replySourceMAC: cloneMAC(router.mac), routed: true,
		firstHopIP:  firstHopIP,
		firstHopMAC: cloneMAC(router.mac), firstHopDevice: router.device,
		egressNetwork: endpoint.network, routeVia: route.via,
	}, true
}

func (r *fabricRuntime) notificationEgress(
	routerDevice *config.Device,
	destination netip.Addr,
) (fabricNotificationEgress, bool) {
	if r == nil || routerDevice == nil || !destination.Is4() {
		return fabricNotificationEgress{}, false
	}
	for i := range r.attachmentRouters {
		router := &r.attachmentRouters[i]
		if router.device != routerDevice ||
			!r.interfaceAvailable(router.device, router.attachmentInterface) {
			continue
		}
		for _, route := range r.routesFor(router.device) {
			if !route.connected || route.via != router.attachmentInterface ||
				!route.destination.Contains(destination) {
				continue
			}
			source, found := r.interfaceAddress(
				router.device,
				router.attachmentInterface,
				router.attachmentIP,
			)
			if !found {
				return fabricNotificationEgress{}, false
			}
			return fabricNotificationEgress{
				device: router.device,
				source: source,
				target: destination,
			}, true
		}
	}
	return fabricNotificationEgress{}, false
}

func (r *fabricRuntime) interfaceAddress(
	device *config.Device,
	name string,
	fallback netip.Addr,
) (netip.Addr, bool) {
	if state := r.deviceStates[device]; state != nil {
		for _, iface := range state.Snapshot().Network.Interfaces {
			if iface.Name == name {
				return iface.Address.Addr(), iface.Address.IsValid()
			}
		}
		return netip.Addr{}, false
	}
	return fallback, fallback.IsValid()
}

func (r *fabricRuntime) deviceOwnsIPv4(device *config.Device, ip net.IP) bool {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	endpoint, exists := r.endpointForAddress(addr.Unmap())
	return exists && endpoint.device == device
}

func (r *fabricRuntime) resolveARP(ip net.IP) (*config.Device, bool) {
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return nil, false
	}
	endpoint, exists := r.endpointForAddress(addr.Unmap())
	if !exists || endpoint.network != r.attachmentNetwork ||
		!r.interfaceAvailable(endpoint.device, endpoint.interfaceName) {
		return nil, false
	}
	return endpoint.device, true
}

func (r *fabricRuntime) endpointForAddress(address netip.Addr) (fabricEndpoint, bool) {
	if r.deviceStates == nil {
		endpoint, found := r.interfacesByAddr[address]
		return endpoint, found
	}
	for _, endpoint := range r.interfacesByAddr {
		state := r.deviceStates[endpoint.device]
		if state == nil {
			continue
		}
		for _, iface := range state.Snapshot().Network.Interfaces {
			if iface.Name == endpoint.interfaceName && iface.Address.IsValid() &&
				iface.Address.Addr() == address {
				return endpoint, true
			}
		}
	}
	return fabricEndpoint{}, false
}

func (r *fabricRuntime) routeFor(
	dst netip.Addr,
	ingressMAC net.HardwareAddr,
) (*fabricRouter, fabricRoute) {
	bestBits := -1
	var best *fabricRouter
	var bestRoute fabricRoute
	for i := range r.attachmentRouters {
		router := &r.attachmentRouters[i]
		if !bytes.Equal(router.mac, ingressMAC) ||
			!r.interfaceAvailable(router.device, router.attachmentInterface) {
			continue
		}
		for _, route := range r.routesFor(router.device) {
			if r.routeAvailable(router.device, route) &&
				route.destination.Contains(dst) && route.destination.Bits() > bestBits {
				bestBits = route.destination.Bits()
				best = router
				bestRoute = route
			}
		}
	}
	return best, bestRoute
}

func (r *fabricRuntime) routeAvailable(device *config.Device, route fabricRoute) bool {
	if !r.interfaceAvailable(device, route.via) {
		return false
	}
	if r.deviceStates != nil && !route.connected &&
		!validateStaticRoute(r.deviceStates, device, devicestate.Route{
			Destination: route.destination,
			Via:         route.via,
			NextHop:     route.nextHop,
		}) {
		return false
	}
	if route.connected {
		return true
	}
	nextHop, exists := r.endpointForAddress(route.nextHop)
	return exists && nextHop.device != device &&
		r.interfaceAvailable(nextHop.device, nextHop.interfaceName)
}

func (r *fabricRuntime) routesFor(device *config.Device) []fabricRoute {
	if r.deviceStates == nil {
		return r.routesByDevice[device]
	}
	state := r.deviceStates[device]
	if state == nil {
		return nil
	}
	routes := state.Snapshot().Network.Routes
	result := make([]fabricRoute, 0, len(routes))
	for _, route := range routes {
		result = append(result, fabricRoute{
			destination: route.Destination,
			via:         route.Via,
			nextHop:     route.NextHop,
			connected:   route.Connected,
		})
	}
	return result
}

func (s *Stack) staticRouteValidator(device *config.Device) func(devicestate.Route) bool {
	return func(route devicestate.Route) bool {
		return validateStaticRoute(s.deviceStates, device, route)
	}
}

func validateStaticRoute(
	states map[*config.Device]*devicestate.Store,
	device *config.Device,
	route devicestate.Route,
) bool {
	state := states[device]
	if state == nil {
		return false
	}
	interfaces := make(map[string]fabric.Interface)
	for _, iface := range state.Snapshot().Network.Interfaces {
		interfaces[iface.Name] = fabric.Interface{
			Device: device.Name, Name: iface.Name, Network: iface.Network, Address: iface.Address,
		}
	}
	owners := make(map[netip.Addr]string)
	duplicates := make(map[netip.Addr]struct{})
	for candidate, candidateState := range states {
		for _, iface := range candidateState.Snapshot().Network.Interfaces {
			if iface.Address.IsValid() {
				address := iface.Address.Addr()
				if _, exists := owners[address]; exists {
					duplicates[address] = struct{}{}
				}
				owners[address] = candidate.Name
			}
		}
	}
	for address := range duplicates {
		delete(owners, address)
	}
	_, diagnostic := fabric.ValidateStaticRoute(
		fabric.StaticRouteSpec{
			Device: device.Name, Destination: route.Destination.String(),
			Via: route.Via, NextHop: route.NextHop.String(),
		},
		fabric.RouteValidationContext{Interfaces: interfaces, AddressOwners: owners},
	)
	return diagnostic == nil
}

func (r *fabricRuntime) bindDeviceStates(states map[*config.Device]*devicestate.Store) {
	r.deviceStates = states
}

func (r *fabricRuntime) bindCabling(wiring *cabling.Graph) {
	r.cabling = wiring
	r.plugTesters()
}

// plugTesters tells the cabling which switches the clients hang off: those
// with a client on them, or every pool switch until one is seen.
func (r *fabricRuntime) plugTesters() {
	if r.cabling == nil || r.placement == nil {
		return
	}
	var testers []*config.Device
	for _, port := range r.placement.occupiedPorts() {
		if device := r.devicesByName[port.Device]; device != nil && !slices.Contains(testers, device) {
			testers = append(testers, device)
		}
	}
	r.cabling.PlugInto(testers)
}

func (r *fabricRuntime) interfaceAvailable(device *config.Device, name string) bool {
	if r.cabling.CutOff(device) {
		return false
	}
	if r.deviceStates == nil {
		return true
	}
	state := r.deviceStates[device]
	if state == nil {
		return false
	}
	for _, iface := range state.Snapshot().Network.Interfaces {
		if iface.Name == name {
			return iface.AdminUp && iface.OperUp
		}
	}
	return false
}

// portAdminUp reports whether a pool port is administratively enabled. Its
// carrier is not asked: a spare port is down until a client is plugged in.
func (r *fabricRuntime) portAdminUp(port fabric.AttachmentPort) bool {
	if r.deviceStates == nil {
		return true
	}
	state := r.deviceStates[r.devicesByName[port.Device]]
	if state == nil {
		return false
	}
	for _, iface := range state.Snapshot().Network.Interfaces {
		if iface.Name == port.Interface {
			return iface.AdminUp
		}
	}
	return false
}

// interfaceMAC is the hardware address of the named host interface, or nil when
// this host has no such interface; a session bound to one could not capture
// on it anyway, so there is nothing of its own to tell apart.
func interfaceMAC(name string) net.HardwareAddr {
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil
	}
	return iface.HardwareAddr
}

func cloneMAC(mac net.HardwareAddr) net.HardwareAddr {
	return append(net.HardwareAddr(nil), mac...)
}
