package fabric

import (
	"bytes"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/deviceclass"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

const (
	bitsPerByte                     = 8
	maxUsableEndpointPrefixLen      = 30
	maxAnycastPrefixLenV6           = 127
	ethernetMACBytes                = 6
	fullByteMask               byte = 0xff
)

type dhcpLeaseMAC struct {
	address net.HardwareAddr
	mask    net.HardwareAddr
	device  string
}

func (c *scenarioCompiler) compileInterfaces(device *config.Device) map[string]Interface {
	compiled := make(map[string]Interface)
	names := make(map[string]struct{})
	for i, source := range device.Interfaces {
		if source.Network == "" && source.Address == "" && source.AddressV6 == "" {
			continue
		}
		field := fmt.Sprintf("devices[%s].interfaces[%d]", device.Name, i)
		if _, exists := names[source.Name]; exists {
			c.add(CodeDuplicateInterface, field+".name", i18n.FoundInterfaceNameTwice, nil)
			continue
		}
		names[source.Name] = struct{}{}
		iface, ok := c.compileInterface(device.Name, source, field)
		if !ok {
			continue
		}
		compiled[iface.Name] = iface
		c.report.Topology.Interfaces = append(c.report.Topology.Interfaces, iface)
		if source.DHCPRelay != "" {
			c.dhcpRelays = append(c.dhcpRelays, dhcpRelaySource{
				device: device, iface: iface, target: source.DHCPRelay, field: field + ".dhcp_relay",
			})
		}
		if deviceclass.RoutesIP(deviceclass.Parse(device.Type)) {
			c.report.Topology.Routes = append(c.report.Topology.Routes, Route{
				Device: device.Name, Destination: c.networks[iface.Network].Prefix,
				Via: iface.Name, Connected: true,
			})
		}
	}
	return compiled
}

func (c *scenarioCompiler) compileInterface(
	device string,
	source config.Interface,
	field string,
) (Interface, bool) {
	network, exists := c.networks[source.Network]
	if !exists {
		c.add(CodeUnknownNetwork, field+".network", i18n.FoundInterfaceNetworkUnknown, nil)
		return Interface{}, false
	}
	address, err := netip.ParsePrefix(source.Address)
	if err != nil || !address.Addr().Is4() {
		c.add(CodeInvalidInterfaceAddress, field+".address", i18n.FoundPrefixNotIPv4, nil)
		return Interface{}, false
	}
	if !network.Prefix.Contains(address.Addr()) {
		c.add(CodeAddressOutsideNetwork, field+".address", i18n.FoundAddressOutsideNetwork, nil)
		return Interface{}, false
	}
	if address.Bits() != network.Prefix.Bits() {
		c.add(
			CodeInterfacePrefixMismatch,
			field+".address",
			i18n.FoundAddressPrefixLength, nil,
		)
		return Interface{}, false
	}
	if isReservedEndpoint(network.Prefix, address.Addr()) {
		c.add(
			CodeReservedInterfaceAddr,
			field+".address",
			i18n.FoundAddressReserved, nil,
		)
		return Interface{}, false
	}
	if owner, assigned := c.addresses[address.Addr()]; assigned {
		c.add(
			CodeDuplicateInterfaceAddr,
			field+".address",
			i18n.FoundAddressTaken, apierr.Values{"device": owner},
		)
		return Interface{}, false
	}
	addressV6, ok := c.compileInterfaceV6(network, source.AddressV6, field+".address_v6")
	if !ok {
		return Interface{}, false
	}
	c.addresses[address.Addr()] = device
	if addressV6.IsValid() {
		c.addresses[addressV6.Addr()] = device
	}
	return Interface{
		Device:    device,
		Name:      source.Name,
		Network:   source.Network,
		Address:   address,
		AddressV6: addressV6,
	}, true
}

func (c *scenarioCompiler) compileInterfaceV6(
	network Network,
	value string,
	field string,
) (netip.Prefix, bool) {
	if value == "" {
		return netip.Prefix{}, true
	}
	if !network.PrefixV6.IsValid() {
		c.add(CodeAddressOutsideNetwork, field, i18n.FoundNetworkWithoutIPv6, nil)
		return netip.Prefix{}, false
	}
	address, err := netip.ParsePrefix(value)
	if err != nil || !address.Addr().Is6() || address.Addr().Is4In6() {
		c.add(CodeInvalidInterfaceAddress, field, i18n.FoundPrefixNotIPv6, nil)
		return netip.Prefix{}, false
	}
	if !network.PrefixV6.Contains(address.Addr()) {
		c.add(CodeAddressOutsideNetwork, field, i18n.FoundAddressOutsideNetwork, nil)
		return netip.Prefix{}, false
	}
	if address.Bits() != network.PrefixV6.Bits() {
		c.add(CodeInterfacePrefixMismatch, field, i18n.FoundAddressPrefixLength, nil)
		return netip.Prefix{}, false
	}
	// RFC 4291 2.6.1 reserves the all-zero interface identifier as the
	// subnet-router anycast address; RFC 6164 exempts /127 links.
	if network.PrefixV6.Bits() < maxAnycastPrefixLenV6 && address.Addr() == network.PrefixV6.Addr() {
		c.add(
			CodeReservedInterfaceAddr,
			field,
			i18n.FoundAddressAnycast, nil,
		)
		return netip.Prefix{}, false
	}
	if owner, assigned := c.addresses[address.Addr()]; assigned {
		c.add(
			CodeDuplicateInterfaceAddr,
			field,
			i18n.FoundAddressTaken, apierr.Values{"device": owner},
		)
		return netip.Prefix{}, false
	}
	return address, true
}

func (c *scenarioCompiler) compileRoutes(device *config.Device, interfaces map[string]Interface) {
	for i, source := range device.Routes {
		field := fmt.Sprintf("devices[%s].routes[%d]", device.Name, i)
		route, diagnostic := ValidateStaticRoute(
			StaticRouteSpec{
				Device: device.Name, Destination: source.Destination,
				Via: source.Via, NextHop: source.NextHop,
			},
			RouteValidationContext{Interfaces: interfaces, AddressOwners: c.addresses},
		)
		if diagnostic != nil {
			diagnostic.Field = field + "." + diagnostic.Field
			c.report.Diagnostics = append(c.report.Diagnostics, *diagnostic)
			continue
		}
		c.report.Topology.Routes = append(c.report.Topology.Routes, route)
	}
}

func (c *scenarioCompiler) compileDHCP(device *config.Device, interfaces map[string]Interface) {
	if device.DHCPConfig == nil || !hasDHCPPool(device.DHCPConfig) {
		return
	}
	start, startOK := ipToAddr(device.DHCPConfig.PoolStart)
	end, endOK := ipToAddr(device.DHCPConfig.PoolEnd)
	if !startOK || !endOK {
		c.add(
			CodeDHCPPoolOutsideNetwork,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolOutsideNetwork, nil,
		)
		return
	}
	candidates := make(map[string]Interface)
	for _, iface := range interfaces {
		network := c.networks[iface.Network]
		if network.Prefix.Contains(start) && network.Prefix.Contains(end) {
			candidates[iface.Network] = iface
		}
	}
	if len(candidates) == 0 {
		c.add(
			CodeDHCPPoolOutsideNetwork,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolNoNetwork, nil,
		)
		return
	}
	if len(candidates) > 1 {
		c.add(
			CodeDHCPNetworkAmbiguous,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolAmbiguous, nil,
		)
		return
	}
	for _, iface := range candidates {
		c.appendDHCPScope(device, iface)
	}
}

func hasDHCPPool(cfg *config.DHCPConfig) bool {
	return cfg.PoolStart != nil || cfg.PoolEnd != nil
}

func (c *scenarioCompiler) appendDHCPScope(device *config.Device, iface Interface) {
	network := c.networks[iface.Network]
	start, startOK := ipToAddr(device.DHCPConfig.PoolStart)
	end, endOK := ipToAddr(device.DHCPConfig.PoolEnd)
	if !startOK || !endOK || !network.Prefix.Contains(start) || !network.Prefix.Contains(end) {
		c.add(
			CodeDHCPPoolOutsideNetwork,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolOutsideNetwork, nil,
		)
		return
	}
	if start.Compare(end) > 0 {
		c.add(
			CodeInvalidDHCPRange,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolOrder, nil,
		)
		return
	}
	if isReservedEndpoint(network.Prefix, start) || isReservedEndpoint(network.Prefix, end) {
		c.add(
			CodeReservedDHCPAddress,
			"devices."+device.Name+".dhcp",
			i18n.FoundDHCPPoolReserved, nil,
		)
		return
	}
	router, routerOK := ipToAddr(device.DHCPConfig.Router)
	if !routerOK || !network.Prefix.Contains(router) || isReservedEndpoint(network.Prefix, router) {
		c.add(
			CodeInvalidDHCPRouter,
			"devices."+device.Name+".dhcp.router",
			i18n.FoundDHCPRouterInvalid, nil,
		)
		return
	}
	if !c.validateDHCPOptions(device, network) {
		return
	}
	if !c.validateDHCPPoolCollisions(device, iface, start, end) ||
		!c.validateDHCPLeases(device, network, start, end) {
		return
	}
	c.report.Topology.DHCPScopes = append(c.report.Topology.DHCPScopes, DHCPScope{
		Device: device.Name, Network: iface.Network, Start: start, End: end, Router: router,
	})
}

func (c *scenarioCompiler) validateDHCPPoolCollisions(
	device *config.Device,
	iface Interface,
	start netip.Addr,
	end netip.Addr,
) bool {
	field := "devices." + device.Name + ".dhcp"
	for address, owner := range c.addresses {
		if address.Compare(start) >= 0 && address.Compare(end) <= 0 {
			c.add(
				CodeDHCPAddressCollision,
				field,
				i18n.FoundDHCPPoolHasInterface, apierr.Values{"device": owner},
			)
			return false
		}
	}
	for _, scope := range c.report.Topology.DHCPScopes {
		if scope.Network == iface.Network && start.Compare(scope.End) <= 0 &&
			end.Compare(scope.Start) >= 0 {
			c.add(
				CodeDHCPAddressCollision,
				field,
				i18n.FoundDHCPPoolsOverlap, apierr.Values{"device": scope.Device},
			)
			return false
		}
	}
	for address, owner := range c.dhcpLeaseAddresses {
		if address.Compare(start) >= 0 && address.Compare(end) <= 0 {
			c.add(
				CodeDHCPAddressCollision,
				field,
				i18n.FoundDHCPPoolHasLease, apierr.Values{"device": owner},
			)
			return false
		}
	}
	return true
}

func (c *scenarioCompiler) validateDHCPOptions(device *config.Device, network Network) bool {
	field := "devices." + device.Name + ".dhcp"
	for index, server := range device.DHCPConfig.DomainNameServers {
		address, ok := ipToAddr(server)
		if !ok || !address.Is4() || !address.IsGlobalUnicast() {
			c.add(
				CodeInvalidDHCPOption,
				fmt.Sprintf("%s.domain_name_servers[%d]", field, index),
				i18n.FoundDHCPDNSInvalid, nil,
			)
			return false
		}
	}
	for _, option := range []struct {
		name    string
		address net.IP
	}{
		{name: "server_identifier", address: device.DHCPConfig.ServerIdentifier},
		{name: "next_server_ip", address: device.DHCPConfig.NextServerIP},
	} {
		if option.address == nil {
			continue
		}
		address, ok := ipToAddr(option.address)
		if !ok || !address.Is4() || !network.Prefix.Contains(address) ||
			isReservedEndpoint(network.Prefix, address) {
			c.add(
				CodeInvalidDHCPOption,
				field+"."+option.name,
				i18n.FoundDHCPOptionInvalid, nil,
			)
			return false
		}
	}
	return true
}

func (c *scenarioCompiler) validateDHCPLeases(
	device *config.Device,
	network Network,
	poolStart netip.Addr,
	poolEnd netip.Addr,
) bool {
	pendingAddresses := make(map[netip.Addr]string)
	pendingMACs := make([]dhcpLeaseMAC, 0, len(device.DHCPConfig.ClientLeases))
	for index, lease := range device.DHCPConfig.ClientLeases {
		address, mac, ok := c.validateDHCPLease(
			device,
			lease,
			index,
			network,
			poolStart,
			poolEnd,
			pendingAddresses,
			pendingMACs,
		)
		if !ok {
			return false
		}
		pendingAddresses[address] = device.Name
		pendingMACs = append(pendingMACs, mac)
	}
	maps.Copy(c.dhcpLeaseAddresses, pendingAddresses)
	c.dhcpLeaseMACs = append(c.dhcpLeaseMACs, pendingMACs...)
	return true
}

func (c *scenarioCompiler) validateDHCPLease(
	device *config.Device,
	lease config.DHCPLease,
	index int,
	network Network,
	poolStart netip.Addr,
	poolEnd netip.Addr,
	pendingAddresses map[netip.Addr]string,
	pendingMACs []dhcpLeaseMAC,
) (netip.Addr, dhcpLeaseMAC, bool) {
	field := fmt.Sprintf("devices.%s.dhcp.client_leases[%d]", device.Name, index)
	address, ok := ipToAddr(lease.ClientIP)
	if !ok || !address.Is4() || !network.Prefix.Contains(address) ||
		isReservedEndpoint(network.Prefix, address) || !validDHCPLeaseMAC(lease) {
		c.add(
			CodeInvalidDHCPLease,
			field,
			i18n.FoundDHCPLeaseInvalid, nil,
		)
		return netip.Addr{}, dhcpLeaseMAC{}, false
	}
	if !c.validateDHCPLeaseAddress(field, address, poolStart, poolEnd, pendingAddresses) {
		return netip.Addr{}, dhcpLeaseMAC{}, false
	}
	if owner, exists := overlappingDHCPLeaseMAC(lease, c.dhcpLeaseMACs); exists {
		c.add(
			CodeDHCPAddressCollision,
			field+".mac",
			i18n.FoundDHCPLeaseMACTaken, apierr.Values{"device": owner},
		)
		return netip.Addr{}, dhcpLeaseMAC{}, false
	}
	if owner, exists := overlappingDHCPLeaseMAC(lease, pendingMACs); exists {
		c.add(
			CodeDHCPAddressCollision,
			field+".mac",
			i18n.FoundDHCPLeaseMACTaken, apierr.Values{"device": owner},
		)
		return netip.Addr{}, dhcpLeaseMAC{}, false
	}
	return address, dhcpLeaseMAC{
		address: slices.Clone(lease.MACAddress),
		mask:    slices.Clone(lease.MACMask),
		device:  device.Name,
	}, true
}

func (c *scenarioCompiler) validateDHCPLeaseAddress(
	field string,
	address netip.Addr,
	poolStart netip.Addr,
	poolEnd netip.Addr,
	pendingAddresses map[netip.Addr]string,
) bool {
	if owner, exists := c.addresses[address]; exists {
		c.add(
			CodeDHCPAddressCollision,
			field+".ip",
			i18n.FoundDHCPLeaseIsInterface, apierr.Values{"device": owner},
		)
		return false
	}
	if address.Compare(poolStart) >= 0 && address.Compare(poolEnd) <= 0 {
		c.add(CodeDHCPAddressCollision, field+".ip", i18n.FoundDHCPLeaseInOwnPool, nil)
		return false
	}
	for _, scope := range c.report.Topology.DHCPScopes {
		if address.Compare(scope.Start) >= 0 && address.Compare(scope.End) <= 0 {
			c.add(
				CodeDHCPAddressCollision,
				field+".ip",
				i18n.FoundDHCPLeaseInPool, apierr.Values{"device": scope.Device},
			)
			return false
		}
	}
	if owner, exists := c.dhcpLeaseAddresses[address]; exists {
		c.add(
			CodeDHCPAddressCollision,
			field+".ip",
			i18n.FoundDHCPLeaseTaken, apierr.Values{"device": owner},
		)
		return false
	}
	if owner, exists := pendingAddresses[address]; exists {
		c.add(
			CodeDHCPAddressCollision,
			field+".ip",
			i18n.FoundDHCPLeaseTaken, apierr.Values{"device": owner},
		)
		return false
	}
	return true
}

func validDHCPLeaseMAC(lease config.DHCPLease) bool {
	if len(lease.MACAddress) != ethernetMACBytes || lease.MACAddress[0]&1 != 0 ||
		bytes.Equal(lease.MACAddress, make(net.HardwareAddr, ethernetMACBytes)) {
		return false
	}
	return len(lease.MACMask) == 0 || len(lease.MACMask) == ethernetMACBytes
}

func overlappingDHCPLeaseMAC(lease config.DHCPLease, assigned []dhcpLeaseMAC) (string, bool) {
	for _, candidate := range assigned {
		if dhcpLeaseMACsOverlap(
			lease.MACAddress,
			lease.MACMask,
			candidate.address,
			candidate.mask,
		) {
			return candidate.device, true
		}
	}
	return "", false
}

func dhcpLeaseMACsOverlap(left, leftMask, right, rightMask net.HardwareAddr) bool {
	for index := range ethernetMACBytes {
		leftConstraint := fullByteMask
		if len(leftMask) != 0 {
			leftConstraint = leftMask[index]
		}
		rightConstraint := fullByteMask
		if len(rightMask) != 0 {
			rightConstraint = rightMask[index]
		}
		if (left[index]^right[index])&leftConstraint&rightConstraint != 0 {
			return false
		}
	}
	return true
}

func isReservedEndpoint(prefix netip.Prefix, address netip.Addr) bool {
	if prefix.Bits() > maxUsableEndpointPrefixLen {
		return false
	}
	return address == prefix.Addr() || address == broadcastAddress(prefix)
}

func broadcastAddress(prefix netip.Prefix) netip.Addr {
	bytes := prefix.Addr().As4()
	wholeBytes := prefix.Bits() / bitsPerByte
	remainingBits := prefix.Bits() % bitsPerByte
	if remainingBits != 0 {
		bytes[wholeBytes] |= fullByteMask >> uint(remainingBits)
		wholeBytes++
	}
	for i := wholeBytes; i < len(bytes); i++ {
		bytes[i] = fullByteMask
	}
	return netip.AddrFrom4(bytes)
}

func ipToAddr(ip net.IP) (netip.Addr, bool) {
	addr, ok := netip.AddrFromSlice(ip)
	return addr.Unmap(), ok
}
