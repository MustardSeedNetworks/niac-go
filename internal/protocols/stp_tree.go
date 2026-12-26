package protocols

import (
	"cmp"
	"encoding/binary"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

// stpPosition is where one bridge sits in its spanning tree: the root it
// agrees on, what it costs to reach it, and the port it reaches it through and
// the bridge at the other end of that port (both zero on the root itself). The
// BPDUs a bridge originates and its dot1dStp scalars both read this, so a
// consumer comparing the two sees one tree.
type stpPosition struct {
	root          uint64
	cost          uint32    // to the root, without the links inside an MST region
	age           uint16    // bridges between here and the root, a region being one
	timers        stpTimers // the root's, which the whole tree uses
	rootInterface string
	upstream      uint64
	upstreamCost  uint32

	// The place inside an MST region, which the connected mstp bridges form.
	regionalRoot uint64
	internalCost uint32
	internalHops uint8
}

func rootPosition(bridge *config.Device) stpPosition {
	id := stpBridgeID(bridge)
	return stpPosition{root: id, regionalRoot: id, timers: stpTimersOf(bridge)}
}

// below is the position of a bridge that reaches the root through a neighbor.
func (p stpPosition) below(bridge, neighbor *config.Device, rootInterface string) stpPosition {
	next := p
	next.rootInterface = rootInterface
	next.upstream, next.upstreamCost = stpBridgeID(neighbor), p.cost
	if stpVersion(bridge) == STPVersionMSTP && stpVersion(neighbor) == STPVersionMSTP {
		next.internalCost += snmp.STPPortPathCostDefault
		next.internalHops = min(p.internalHops+1, mstMaxHops)
		return next
	}
	next.cost += snmp.STPPortPathCostDefault
	next.age = min(p.age+1, stpMaxSeconds)
	next.regionalRoot, next.internalCost, next.internalHops = stpBridgeID(bridge), 0, 0
	return next
}

func (p stpPosition) snmp() snmp.SpanningTreePosition {
	tree := snmp.SpanningTreePosition{
		Root:          binary.BigEndian.AppendUint64(nil, p.root),
		Cost:          int(p.cost),
		RootInterface: p.rootInterface,
		HelloTime:     int(p.timers.hello),
		MaxAge:        int(p.timers.maxAge),
		ForwardDelay:  int(p.timers.forwardDelay),
	}
	if p.rootInterface != "" {
		tree.Upstream = binary.BigEndian.AppendUint64(nil, p.upstream)
		tree.UpstreamCost = int(p.upstreamCost)
	}
	return tree
}

type stpLink struct {
	remote          *config.Device
	remoteInterface string
}

// electSpanningTree runs the 802.1D election over the STP-enabled devices of
// one device table, joined by the trunks they author towards each other. Each
// connected set of bridges elects the lowest bridge ID as its root; every
// other bridge takes the port on its cheapest path there, ties going to the
// lower upstream bridge ID and then the lower local interface name. Every link
// costs the same, the path cost dot1dStpPortPathCost reports, except that the
// links inside an MST region add nothing to the cost outside it.
func electSpanningTree(devices []config.Device) map[*config.Device]stpPosition {
	byName := make(map[string]*config.Device)
	for i := range devices {
		if stpEnabled(&devices[i]) {
			byName[devices[i].Name] = &devices[i]
		}
	}

	links := make(map[*config.Device][]stpLink, len(byName))
	for _, device := range byName {
		for _, trunk := range device.TrunkPorts {
			remote, ok := byName[trunk.RemoteDevice]
			if !ok || trunk.FDBOnly || remote == device {
				continue
			}
			links[device] = append(links[device], stpLink{remote: remote, remoteInterface: trunk.RemoteInterface})
			links[remote] = append(links[remote], stpLink{remote: device, remoteInterface: trunk.Interface})
		}
	}

	positions := make(map[*config.Device]stpPosition, len(byName))
	for _, bridge := range sortedByBridgeID(byName) {
		if _, placed := positions[bridge]; placed {
			continue
		}
		placeTree(bridge, links, positions)
	}
	return positions
}

// placeTree places every bridge reachable from root, which is the lowest
// bridge ID of its component because bridges are visited in bridge ID order. A
// bridge whose position improves offers its neighbors theirs again.
func placeTree(root *config.Device, links map[*config.Device][]stpLink, positions map[*config.Device]stpPosition) {
	positions[root] = rootPosition(root)
	for queue := []*config.Device{root}; len(queue) > 0; queue = queue[1:] {
		upstream := queue[0]
		for _, link := range links[upstream] {
			offered := positions[upstream].below(link.remote, upstream, link.remoteInterface)
			current, placed := positions[link.remote]
			if !placed || offered.compare(current) < 0 {
				positions[link.remote] = offered
				queue = append(queue, link.remote)
			}
		}
	}
}

// compare orders the positions one bridge can take, the better one first. The
// bridges of an MST region settle on one regional root this way.
func (p stpPosition) compare(other stpPosition) int {
	return cmp.Or(
		cmp.Compare(p.cost, other.cost),
		cmp.Compare(p.regionalRoot, other.regionalRoot),
		cmp.Compare(p.internalCost, other.internalCost),
		cmp.Compare(p.upstream, other.upstream),
		cmp.Compare(p.rootInterface, other.rootInterface),
	)
}

func sortedByBridgeID(byName map[string]*config.Device) []*config.Device {
	bridges := make([]*config.Device, 0, len(byName))
	for _, device := range byName {
		bridges = append(bridges, device)
	}
	slices.SortFunc(bridges, func(a, b *config.Device) int {
		return cmp.Compare(stpBridgeID(a), stpBridgeID(b))
	})
	return bridges
}

func stpEnabled(device *config.Device) bool {
	return device.STPConfig != nil && device.STPConfig.Enabled && len(device.MACAddress) > 0
}

func stpBridgeID(device *config.Device) uint64 {
	return makeBridgeID(device.STPConfig.Priority(), device.MACAddress)
}
