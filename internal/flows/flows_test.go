package flows_test

import (
	"cmp"
	"math/rand/v2"
	"net/netip"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/flows"
)

func addresses(values ...string) []netip.Addr {
	result := make([]netip.Addr, 0, len(values))
	for _, value := range values {
		result = append(result, netip.MustParseAddr(value))
	}
	return result
}

type total struct{ packets, octets, flows uint64 }

func perInput(got []flows.Flow) map[uint32]total {
	result := make(map[uint32]total)
	for _, flow := range got {
		sum := result[flow.Input]
		sum.packets += flow.Packets
		sum.octets += flow.Octets
		sum.flows++
		result[flow.Input] = sum
	}
	return result
}

// The numbers a flow collector adds up have to be the ones IF-MIB counted.
func TestFlowsAddUpToWhatThePortCounted(t *testing.T) {
	const hundredGigabitMinute = 750_000_000_000
	tests := []struct {
		name   string
		port   flows.Port
		octets uint64
	}{
		{"even", flows.Port{InOctets: 9000, InPackets: 10, InUnicast: 10}, 9000 - 180},
		{"with broadcast", flows.Port{InOctets: 9000, InPackets: 10, InUnicast: 9}, 8100 - 162},
		{"uneven", flows.Port{InOctets: 1_000_003, InPackets: 1009, InUnicast: 997}, 988_110 - 17_946},
		{"one packet", flows.Port{InOctets: 900, InPackets: 1, InUnicast: 1}, 882},
		{"three packets", flows.Port{InOctets: 1000, InPackets: 3, InUnicast: 3}, 946},
		{"tiny frames", flows.Port{InOctets: 100, InPackets: 10, InUnicast: 10}, 280},
		{"a full 100G minute", flows.Port{
			InOctets: hundredGigabitMinute, InPackets: 833_333_333, InUnicast: 791_666_667,
		}, 712_500_000_585 - 14_250_000_006},
	}
	for _, test := range tests {
		for _, count := range []int{1, 7, 600} {
			test.port.Index = 3
			got := flows.Split(flows.Device{Name: "edge-1"}, []flows.Port{test.port}, count)
			sum := perInput(got)[3]
			if sum.packets != test.port.InUnicast || sum.octets != test.octets {
				t.Errorf("%s in %d flows: %d packets and %d octets, want %d and %d",
					test.name, count, sum.packets, sum.octets, test.port.InUnicast, test.octets)
			}
			if want := min(uint64(count), test.port.InUnicast); sum.flows != want {
				t.Errorf("%s: %d flows, want %d", test.name, sum.flows, want)
			}
		}
	}
}

func randomPorts(random *rand.Rand) []flows.Port {
	ports := make([]flows.Port, 1+random.IntN(6))
	for index := range ports {
		unicast := random.Uint64N(1 << (1 + random.UintN(30)))
		packets := unicast + random.Uint64N(unicast/10+1)
		ports[index] = flows.Port{
			Index: uint32(index + 1), InUnicast: unicast, InPackets: packets,
			InOctets: packets * (64 + random.Uint64N(1454)), OutOctets: random.Uint64N(1 << 40),
		}
	}
	return ports
}

func TestEveryFlowIsPossible(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		ports := randomPorts(random)
		got := flows.Split(flows.Device{Name: "edge-1"}, ports, len(ports)+random.IntN(900))
		seen := make(map[flows.Flow]bool)
		for _, flow := range got {
			if flow.Packets == 0 || flow.Octets < 28*flow.Packets {
				t.Fatalf("impossible flow %+v", flow)
			}
			if flow.Source == flow.Destination || flow.Input == flow.Output {
				t.Fatalf("flow goes back where it came from: %+v", flow)
			}
			// What tells two conversations apart is everything but their size
			// and where they leave.
			flow.Packets, flow.Octets, flow.Output = 0, 0, 0
			if seen[flow] {
				t.Fatalf("two flows of one conversation: %+v", flow)
			}
			seen[flow] = true
		}
		sums := perInput(got)
		for _, port := range ports {
			if sums[port.Index].packets != port.InUnicast {
				t.Fatalf("port %d: %d packets, want %d", port.Index, sums[port.Index].packets, port.InUnicast)
			}
		}
	}
}

func TestAQuietPortHasNoFlows(t *testing.T) {
	ports := []flows.Port{{Index: 1, OutOctets: 500}, {Index: 2, InOctets: 64, InPackets: 1}}
	if got := flows.Split(flows.Device{Name: "edge-1"}, ports, 100); len(got) != 0 {
		t.Fatalf("flows = %+v, want none", got)
	}
}

// The limit holds even where every port wants a flow: the quietest go without.
func TestThereAreNeverMoreFlowsThanAskedFor(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 500 {
		count := random.IntN(40)
		if got := flows.Split(flows.Device{Name: "edge-1"}, randomPorts(random), count); len(got) > count {
			t.Fatalf("%d flows, asked for %d", len(got), count)
		}
	}
	ports := []flows.Port{
		{Index: 1, InOctets: 5e6, InPackets: 1e4, InUnicast: 1e4},
		{Index: 2, InOctets: 1e6, InPackets: 1e4, InUnicast: 1e4},
		{Index: 3, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4},
	}
	sums := perInput(flows.Split(flows.Device{Name: "edge-1"}, ports, 2))
	if len(sums) != 2 || sums[1].packets != 1e4 || sums[3].packets != 1e4 {
		t.Errorf("flows by port: %+v, want all of ports 1 and 3", sums)
	}
}

func TestHostsStandBehindTheirPorts(t *testing.T) {
	inside := addresses("10.0.0.5", "10.0.0.6", "fd00::5")
	servers := addresses("10.1.0.5", "fd00:1::5")
	outside := func(host netip.Addr, networks ...string) bool {
		return slices.ContainsFunc(networks, func(network string) bool {
			return netip.MustParsePrefix(network).Contains(host)
		})
	}
	ports := []flows.Port{
		{Index: 1, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, OutOctets: 5e6, Hosts: inside},
		{Index: 2, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, OutOctets: 5e6, Hosts: servers},
		{Index: 3, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, OutOctets: 5e6},
	}
	behind := func(port uint32, host netip.Addr) bool {
		if port == 3 {
			return outside(host, "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/63")
		}
		return slices.Contains(ports[port-1].Hosts, host)
	}
	families := make(map[bool]int)
	outputs := make(map[uint32]int)
	for _, flow := range flows.Split(flows.Device{Name: "edge-1"}, ports, 300) {
		if !behind(flow.Input, flow.Source) || !behind(flow.Output, flow.Destination) {
			t.Fatalf("a host is behind the wrong port: %+v", flow)
		}
		if flow.Source.Is6() != flow.Destination.Is6() {
			t.Fatalf("mixed address families: %+v", flow)
		}
		families[flow.Source.Is6()]++
		outputs[flow.Output]++
	}
	if families[true] == 0 || families[false] == 0 {
		t.Errorf("flows by family (IPv6 = true): %v, want both", families)
	}
	if len(outputs) != len(ports) {
		t.Errorf("flows by output port: %v, want all three", outputs)
	}
}

func TestTheSameTrafficGivesTheSameConversations(t *testing.T) {
	ports := []flows.Port{
		{Index: 1, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, OutOctets: 5e6, Hosts: addresses("10.0.0.5")},
		{Index: 2, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, OutOctets: 5e6},
	}
	first := flows.Split(flows.Device{Name: "edge-1"}, ports, 50)
	if !slices.Equal(first, flows.Split(flows.Device{Name: "edge-1"}, ports, 50)) {
		t.Error("the same ports gave other flows")
	}
	if slices.Equal(first, flows.Split(flows.Device{Name: "edge-2"}, ports, 50)) {
		t.Error("two devices gave the same flows")
	}
}

// Counters never grow by the same amount twice, and a conversation must not
// move because of that.
func TestConversationsStayWhereTheyAre(t *testing.T) {
	device := flows.Device{Name: "edge-1", Addresses: addresses("10.9.9.9")}
	interval := func(scale uint64) []flows.Port {
		return []flows.Port{
			{
				Index: 1, InOctets: 900_000 * scale, InPackets: 1000 * scale, InUnicast: 1000 * scale,
				OutOctets: 700_001 * scale, Hosts: addresses("10.0.0.5", "10.0.0.6", "10.0.0.7"),
			},
			{
				Index: 2, InOctets: 450_000 * scale, InPackets: 500 * scale, InUnicast: 500 * scale,
				OutOctets: 300_007 * scale, Hosts: addresses("10.1.0.5", "10.1.0.6"),
			},
			{Index: 3, OutOctets: 200_003 * scale},
		}
	}
	conversations := func(scale uint64) []flows.Flow {
		got := flows.Split(device, interval(scale), 90)
		for index := range got {
			got[index].Packets, got[index].Octets = 0, 0
		}
		return got
	}
	first := conversations(1)
	for scale := uint64(2); scale <= 20; scale++ {
		if got := conversations(scale); !slices.Equal(got, first) {
			t.Fatalf("interval %d has other conversations than the first", scale)
		}
	}
}

func TestMoreConversationsJoinAtTheSmallEnd(t *testing.T) {
	ports := []flows.Port{{Index: 1, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4}}
	few := flows.Split(flows.Device{Name: "edge-1"}, ports, 10)
	many := flows.Split(flows.Device{Name: "edge-1"}, ports, 25)
	for index := range few {
		if few[index].Source != many[index].Source || few[index].SourcePort != many[index].SourcePort ||
			few[index].DestinationPort != many[index].DestinationPort {
			t.Errorf("conversation %d changed: %+v, then %+v", index, few[index], many[index])
		}
	}
	bySize := func(a, b flows.Flow) int { return cmp.Compare(b.Packets, a.Packets) }
	if !slices.IsSortedFunc(many, bySize) {
		t.Error("the conversations are not ordered from large to small")
	}
}

func TestTrafficForTheDeviceGoesToItsAddress(t *testing.T) {
	ports := []flows.Port{{
		Index: 1, InOctets: 9e6, InPackets: 1e4, InUnicast: 1e4, Hosts: addresses("10.0.0.5", "fd00::5"),
	}}
	tests := []struct {
		name string
		own  []netip.Addr
		want func(netip.Addr) bool
	}{
		{"both families", addresses("10.9.9.9", "fd00:9::9"), func(host netip.Addr) bool {
			return slices.Contains(addresses("10.9.9.9", "fd00:9::9"), host)
		}},
		{"IPv6 only", addresses("fd00:9::9"), func(host netip.Addr) bool {
			return host == netip.MustParseAddr("fd00:9::9")
		}},
		{"no address", nil, func(host netip.Addr) bool {
			return netip.MustParsePrefix("203.0.113.0/24").Contains(host) ||
				netip.MustParsePrefix("2001:db8:0:1::/64").Contains(host)
		}},
	}
	for _, test := range tests {
		for _, flow := range flows.Split(flows.Device{Name: "edge-1", Addresses: test.own}, ports, 50) {
			if flow.Output != 0 || !test.want(flow.Destination) || flow.Source.Is6() != flow.Destination.Is6() {
				t.Fatalf("%s: %+v", test.name, flow)
			}
		}
	}
}
