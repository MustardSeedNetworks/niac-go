// Package cabling says which links a dead port takes down and which devices
// that leaves with no path to the tester.
package cabling

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// cableEnd is one port with a cable in it.
type cableEnd struct {
	device *config.Device
	port   string
}

type cable struct {
	near, far cableEnd
}

// Graph is the fleet's physical wiring as its trunk ports author it. A port
// that goes dark takes the port at the other end of its cable down with it,
// and every device whose last path to the tester ran over that cable falls
// silent. A device with no authored cable is never cut off.
type Graph struct {
	mu     sync.Mutex
	order  []*config.Device
	cables map[*config.Device][]cable
	// far holds what each port is cabled to; bundles names the port-channel a
	// member belongs to and members the reverse.
	far     map[cableEnd][]cableEnd
	bundles map[cableEnd]cableEnd
	members map[cableEnd][]cableEnd
	dark    map[cableEnd]bool
	// testers are the devices the clients are plugged into. Without a port
	// pool nothing says where that is, and the largest piece of each cabled
	// group is taken as the side the tester is on.
	testers []*config.Device
	cut     atomic.Pointer[map[*config.Device]bool]
}

// New wires every segment of cfg from its trunk ports.
func New(cfg *config.Config) *Graph {
	g := &Graph{
		cables:  make(map[*config.Device][]cable),
		far:     make(map[cableEnd][]cableEnd),
		bundles: make(map[cableEnd]cableEnd),
		members: make(map[cableEnd][]cableEnd),
		dark:    make(map[cableEnd]bool),
	}
	segments := cfg.NormalizedSegments()
	for index := range segments {
		g.wire(segments[index].Devices)
	}
	return g
}

// wire connects one segment's devices. A name is unique only within a segment.
func (g *Graph) wire(devices []config.Device) {
	byName := make(map[string]*config.Device, len(devices))
	for index := range devices {
		byName[devices[index].Name] = &devices[index]
		g.order = append(g.order, &devices[index])
	}
	for index := range devices {
		device := &devices[index]
		for _, trunk := range device.TrunkPorts {
			peer := byName[trunk.RemoteDevice]
			if peer == nil || peer == device {
				continue
			}
			near := g.physicalPorts(device, trunk.Interface)
			far := g.physicalPorts(peer, farPort(device, trunk, peer))
			for index := range min(len(near), len(far)) {
				g.connect(near[index], far[index])
			}
		}
	}
}

// farPort is the peer's end of a trunk. Where only the peer's own trunk says
// which port that is, the two describe one cable and not two.
func farPort(device *config.Device, trunk config.TrunkPort, peer *config.Device) string {
	if trunk.RemoteInterface != "" {
		return trunk.RemoteInterface
	}
	name := ""
	for _, back := range peer.TrunkPorts {
		if back.RemoteDevice != device.Name {
			continue
		}
		if name != "" {
			return ""
		}
		name = back.Interface
	}
	return name
}

// physicalPorts is the port a trunk names, or its members in order when that
// port is a bundle: member and far member pair by position.
func (g *Graph) physicalPorts(device *config.Device, name string) []cableEnd {
	end := cableEnd{device: device, port: name}
	channel, bundled := config.PortChannelFor(device, name)
	if !bundled || len(channel.Members) == 0 {
		return []cableEnd{end}
	}
	if known := g.members[end]; known != nil {
		return known
	}
	for _, member := range channel.Members {
		port := cableEnd{device: device, port: member}
		g.members[end] = append(g.members[end], port)
		g.bundles[port] = end
	}
	return g.members[end]
}

func (g *Graph) connect(near, far cableEnd) {
	if slices.Contains(g.far[near], far) {
		return
	}
	g.far[near] = append(g.far[near], far)
	g.far[far] = append(g.far[far], near)
	g.cables[near.device] = append(g.cables[near.device], cable{near: near, far: far})
	g.cables[far.device] = append(g.cables[far.device], cable{near: far, far: near})
}

// SetDark records the ports of one device that offer no carrier of their own,
// and reports whether that changed any.
func (g *Graph) SetDark(device *config.Device, dark []string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	changed := false
	next := make(map[string]bool, len(dark))
	for _, port := range dark {
		next[port] = true
		end := cableEnd{device: device, port: port}
		if !g.dark[end] {
			g.dark[end] = true
			changed = true
		}
	}
	for end := range g.dark {
		if end.device == device && !next[end.port] {
			delete(g.dark, end)
			changed = true
		}
	}
	if changed {
		g.updateCut()
	}
	return changed
}

// PlugInto says which devices the clients are cabled to.
func (g *Graph) PlugInto(testers []*config.Device) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.testers = testers
	g.updateCut()
}

// CutOff reports whether faults have left device with no path to the tester.
func (g *Graph) CutOff(device *config.Device) bool {
	if g == nil {
		return false
	}
	cut := g.cut.Load()
	return cut != nil && (*cut)[device]
}

// Devices is every device, in configuration order.
func (g *Graph) Devices() []*config.Device { return g.order }

// Wired reports whether device has an authored cable.
func (g *Graph) Wired(device *config.Device) bool { return len(g.cables[device]) > 0 }

// Behind is what each port of device leads to: every other device it can reach,
// under the port with the shortest way there. Dead links do not change it.
func (g *Graph) Behind(device *config.Device) map[string][]*config.Device {
	type step struct {
		device *config.Device
		port   string
	}
	seen := map[*config.Device]bool{device: true}
	var queue []step
	visit := func(from *config.Device, port string) {
		for _, link := range g.cables[from] {
			if seen[link.far.device] {
				continue
			}
			seen[link.far.device] = true
			by := port
			if from == device {
				by = link.near.port
			}
			queue = append(queue, step{device: link.far.device, port: by})
		}
	}
	result := make(map[string][]*config.Device)
	visit(device, "")
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		result[next.port] = append(result[next.port], next.device)
		visit(next.device, next.port)
	}
	return result
}

// PortState is, per device, the ports that lost their carrier to something
// beyond the port, and every port whose link is dead for whatever reason.
func (g *Graph) PortState() (map[*config.Device][]string, map[*config.Device]map[string]bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	lost := make(map[*config.Device][]string)
	dead := make(map[*config.Device]map[string]bool)
	mark := func(end cableEnd, isLost bool) {
		if isLost {
			lost[end.device] = append(lost[end.device], end.port)
		}
		if isLost || g.dark[end] {
			if dead[end.device] == nil {
				dead[end.device] = make(map[string]bool)
			}
			dead[end.device][end.port] = true
		}
	}
	for end := range g.far {
		mark(end, g.lost(end))
	}
	for bundle, members := range g.members {
		mark(bundle, !slices.ContainsFunc(members, func(member cableEnd) bool {
			return !g.offline(member) && !g.lost(member)
		}))
	}
	return lost, dead
}

// offline reports whether a port offers no carrier, its bundle being shut
// included.
func (g *Graph) offline(end cableEnd) bool {
	if g.dark[end] {
		return true
	}
	bundle, member := g.bundles[end]
	return member && g.dark[bundle]
}

func (g *Graph) lost(end cableEnd) bool {
	if bundle, member := g.bundles[end]; member && g.dark[bundle] {
		return true
	}
	return len(g.far[end]) > 0 && !slices.ContainsFunc(g.far[end], func(far cableEnd) bool { return !g.offline(far) })
}

func (g *Graph) updateCut() {
	cut := make(map[*config.Device]bool)
	if len(g.testers) > 0 {
		g.markCut(cut, g.reach(g.testers, false), g.reach(g.testers, true))
		g.cut.Store(&cut)
		return
	}
	grouped := make(map[*config.Device]bool)
	for _, device := range g.order {
		if grouped[device] {
			continue
		}
		group := g.reach([]*config.Device{device}, false)
		for member := range group {
			grouped[member] = true
		}
		g.markCut(cut, group, g.largestPiece(group))
	}
	g.cut.Store(&cut)
}

func (g *Graph) markCut(cut, group, reached map[*config.Device]bool) {
	for device := range group {
		if !reached[device] {
			cut[device] = true
		}
	}
}

func (g *Graph) largestPiece(group map[*config.Device]bool) map[*config.Device]bool {
	var largest map[*config.Device]bool
	seen := make(map[*config.Device]bool, len(group))
	for _, device := range g.order {
		if !group[device] || seen[device] {
			continue
		}
		piece := g.reach([]*config.Device{device}, true)
		for member := range piece {
			seen[member] = true
		}
		if len(piece) > len(largest) {
			largest = piece
		}
	}
	return largest
}

// reach is every device cabled, directly or through others, to one of from.
func (g *Graph) reach(from []*config.Device, liveOnly bool) map[*config.Device]bool {
	reached := make(map[*config.Device]bool)
	queue := slices.Clone(from)
	for len(queue) > 0 {
		device := queue[0]
		queue = queue[1:]
		if reached[device] {
			continue
		}
		reached[device] = true
		for _, link := range g.cables[device] {
			if !liveOnly || (!g.offline(link.near) && !g.offline(link.far)) {
				queue = append(queue, link.far.device)
			}
		}
	}
	return reached
}
