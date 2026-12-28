package fabric

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/deviceclass"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// dhcpRelaySource is one authored `dhcp_relay` on a compiled interface.
type dhcpRelaySource struct {
	device *config.Device
	iface  Interface
	target string
	field  string
	// address is target, parsed once the relay is validated.
	address netip.Addr
}

// compileRelayedDHCP binds every `dhcp.scopes` pool to the router interface
// that relays its network to the server. It runs after every device's
// interfaces are known, because the relay and the server are usually
// different devices.
func (c *scenarioCompiler) compileRelayedDHCP(interfacesByDevice []map[string]Interface) {
	relays := c.validDHCPRelays()
	used := make([]bool, len(relays))
	for i := range c.cfg.Devices {
		device := &c.cfg.Devices[i]
		if interfacesByDevice[i] == nil || device.DHCPConfig == nil {
			continue
		}
		for index, scope := range device.DHCPConfig.Scopes {
			field := fmt.Sprintf("devices.%s.dhcp.scopes[%d]", device.Name, index)
			c.compileRelayedScope(device, interfacesByDevice[i], scope, field, relays, used)
		}
	}
	for i, relay := range relays {
		if !used[i] {
			c.add(
				CodeInvalidDHCPRelay,
				relay.field,
				i18n.FoundDHCPRelayWithoutScope, nil,
			)
		}
	}
}

func (c *scenarioCompiler) validDHCPRelays() []dhcpRelaySource {
	valid := make([]dhcpRelaySource, 0, len(c.dhcpRelays))
	for _, relay := range c.dhcpRelays {
		if !deviceclass.RoutesIP(deviceclass.Parse(relay.device.Type)) {
			c.add(CodeInvalidDHCPRelay, relay.field, i18n.FoundDHCPRelayNotRouter, nil)
			continue
		}
		target, err := netip.ParseAddr(relay.target)
		if err != nil || !target.Is4() {
			c.add(CodeInvalidDHCPRelay, relay.field, i18n.FoundDHCPRelayTargetNotIPv4, nil)
			continue
		}
		relay.address = target
		valid = append(valid, relay)
	}
	return valid
}

func (c *scenarioCompiler) compileRelayedScope(
	device *config.Device,
	interfaces map[string]Interface,
	scope config.DHCPScope,
	field string,
	relays []dhcpRelaySource,
	used []bool,
) {
	start, startOK := ipToAddr(scope.PoolStart)
	end, endOK := ipToAddr(scope.PoolEnd)
	network, found := c.networkContaining(start)
	if !startOK || !endOK || !found || !network.Prefix.Contains(end) {
		c.add(CodeDHCPPoolOutsideNetwork, field, i18n.FoundDHCPScopeNoNetwork, nil)
		return
	}
	if start.Compare(end) > 0 {
		c.add(CodeInvalidDHCPRange, field, i18n.FoundDHCPPoolOrder, nil)
		return
	}
	if isReservedEndpoint(network.Prefix, start) || isReservedEndpoint(network.Prefix, end) {
		c.add(CodeReservedDHCPAddress, field, i18n.FoundDHCPPoolReserved, nil)
		return
	}
	router, routerOK := ipToAddr(scope.Router)
	if !routerOK || !network.Prefix.Contains(router) || isReservedEndpoint(network.Prefix, router) {
		c.add(CodeInvalidDHCPRouter, field+".router", i18n.FoundDHCPRouterInvalid, nil)
		return
	}
	serverAddresses := make(map[netip.Addr]bool, len(interfaces))
	for _, iface := range interfaces {
		if iface.Network == network.Name {
			c.add(
				CodeInvalidDHCPRelay,
				field,
				i18n.FoundDHCPScopeAttached, nil,
			)
			return
		}
		serverAddresses[iface.Address.Addr()] = true
	}
	relaysToServer := func(relay dhcpRelaySource) bool {
		return relay.iface.Network == network.Name && serverAddresses[relay.address]
	}
	relayIndex := slices.IndexFunc(relays, relaysToServer)
	if relayIndex < 0 {
		c.add(
			CodeInvalidDHCPRelay,
			field,
			i18n.FoundDHCPScopeWithoutRelay, apierr.Values{"network": network.Name},
		)
		return
	}
	if !c.validateDHCPPoolCollisions(device, Interface{Network: network.Name}, start, end) {
		return
	}
	for i, relay := range relays {
		if relaysToServer(relay) {
			used[i] = true
		}
	}
	relay := relays[relayIndex]
	c.report.Topology.DHCPScopes = append(c.report.Topology.DHCPScopes, DHCPScope{
		Device: device.Name, Network: network.Name, Start: start, End: end, Router: router,
		Relay: DHCPRelay{
			Device: relay.device.Name, Interface: relay.iface.Name,
			Address: relay.iface.Address.Addr(), Server: relay.address,
		},
	})
}

func (c *scenarioCompiler) networkContaining(address netip.Addr) (Network, bool) {
	for _, name := range slices.Sorted(maps.Keys(c.networks)) {
		if network := c.networks[name]; network.Prefix.Contains(address) {
			return network, true
		}
	}
	return Network{}, false
}
