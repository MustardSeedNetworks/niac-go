package snmp

import (
	"net"
	"net/netip"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// refreshDeviceStateIPMIBs projects the effective host network into the IP
// address table and all three route tables. Every row it writes is recorded,
// so the next refresh removes exactly what this one served. A mask fault
// replaces an interface's connected route: the configured row for its
// canonical prefix is withdrawn while the fault holds, and served again once
// the fault clears (niac-go#3308).
func (a *Agent) refreshDeviceStateIPMIBs(snapshot devicestate.Snapshot) {
	for oid := range a.stateIPOIDs {
		a.mib.Delete(oid)
	}
	owned := make(map[string]struct{})
	track := func(oid string, value *OIDValue) {
		a.mib.Set(oid, value)
		owned[oid] = struct{}{}
	}
	drop := func(oid string, _ *OIDValue) { a.mib.Delete(oid) }

	network := snapshot.EffectiveHostNetwork()
	effective := make(map[string]netip.Prefix, len(network.Interfaces))
	for _, iface := range network.Interfaces {
		effective[iface.Name] = iface.Address
	}
	for _, iface := range snapshot.Network.Interfaces {
		if !iface.Address.IsValid() || !iface.Address.Addr().Is4() {
			continue
		}
		set := track
		if effective[iface.Name] != iface.Address {
			set = drop
		}
		a.registerRoute(set, iface.Address.Masked().Addr().String(), prefixMask(iface.Address), iface.Name,
			unspecifiedIPv4, IPRouteTypeDirect, IPRouteProtoLocal)
	}

	for _, iface := range network.Interfaces {
		if !iface.Address.IsValid() || !iface.Address.Addr().Is4() {
			continue
		}
		index, ok := a.InterfaceIndex(iface.Name)
		if !ok {
			continue
		}
		a.registerIPAddrEntry(track, iface.Address.Addr().String(), index, prefixMask(iface.Address))
	}
	for _, route := range network.Routes {
		if !route.Destination.IsValid() || !route.Destination.Addr().Is4() {
			continue
		}
		nextHop := unspecifiedIPv4
		routeType := IPRouteTypeDirect
		protocol := IPRouteProtoLocal
		if !route.Connected {
			nextHop = route.NextHop.String()
			routeType = IPRouteTypeIndirect
			protocol = IPRouteProtoNetMgmt
		}
		a.registerRoute(track, route.Destination.Masked().Addr().String(), prefixMask(route.Destination),
			route.Via, nextHop, routeType, protocol)
	}
	a.stateIPOIDs = owned
}

func prefixMask(prefix netip.Prefix) net.IPMask {
	return net.CIDRMask(prefix.Bits(), prefix.Addr().BitLen())
}
