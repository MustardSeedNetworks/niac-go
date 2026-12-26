// Package flows splits the traffic an interface counted into the conversations
// a flow exporter reports. It adds no traffic of its own: what it returns for
// an interface always adds up to what that interface counted.
package flows

import (
	"cmp"
	"hash/fnv"
	"math/bits"
	"net/netip"
	"slices"
	"strconv"
)

const (
	protocolTCP = 6
	protocolUDP = 17
	// tcpFlagsSeen is SYN, ACK, PSH and FIN, what a whole TCP conversation shows.
	tcpFlagsSeen = 0x1b

	// frameOverhead is the Ethernet header and FCS: an interface counts them, a
	// flow counts from the IP header on.
	frameOverhead = 18
	// smallestPacket is an IP header and a UDP header.
	smallestPacket = 28

	// A client's port comes from the dynamic range, which also bounds how many
	// conversations of one interface can be told apart.
	firstClientPort = 49152
	clientPorts     = 16384

	weightScale = 1 << 20
	ipv6Share   = 5 // one conversation in five uses IPv6 where both ends have it

	unknownHostCount = 254
)

// Device is what exports the flows. Traffic that leaves by no port was for one
// of its addresses.
type Device struct {
	Name      string
	Addresses []netip.Addr
}

// Port is one interface a device exports flows for, and what it counted in the
// interval.
type Port struct {
	Index uint32
	// InOctets and InPackets are everything received, InUnicast the packets of
	// it that belong to a conversation.
	InOctets, InPackets, InUnicast uint64
	// OutOctets says how much of the other ports' traffic leaves here.
	OutOctets uint64
	// Hosts are the addresses reached through the port. Without any, the port
	// leads out of the scenario.
	Hosts []netip.Addr
}

// Flow is one conversation in one direction, as it entered the device.
type Flow struct {
	Source, Destination         netip.Addr
	SourcePort, DestinationPort uint16
	Protocol, TCPFlags          uint8
	Input, Output               uint32
	Packets, Octets             uint64
}

type application struct {
	protocol uint8
	port     uint16
}

func applications() []application {
	return []application{
		{protocolTCP, 443},
		{protocolTCP, 443},
		{protocolTCP, 443},
		{protocolUDP, 443},
		{protocolTCP, 445},
		{protocolTCP, 80},
		{protocolTCP, 3389},
		{protocolTCP, 1433},
		{protocolTCP, 22},
		{protocolUDP, 53},
		{protocolUDP, 5004},
		{protocolTCP, 993},
	}
}

// Split divides what the ports received into at most count conversations. The
// same device and ports give the same conversations every time; only their
// sizes follow the counters. A conversation changes where it leaves only when
// the ports' shares of the outgoing traffic shift.
//
// When a port's share gives it more or fewer conversations than last time, they
// appear and disappear at the small end. The large ones stay.
//
// Per input port, the packets are exactly InUnicast and the octets exactly the
// unicast share of InOctets without the Ethernet framing. A port with traffic
// gets at least one flow and never more flows than packets. With more such
// ports than count, the quietest are left out.
func Split(device Device, ports []Port, count int) []Flow {
	active := activePorts(ports)
	if len(active) > count {
		slices.SortStableFunc(active, func(a, b int) int { return cmp.Compare(ports[b].InOctets, ports[a].InOctets) })
		active = active[:max(count, 0)]
		slices.Sort(active)
	}
	var total uint64
	for _, index := range active {
		total += ports[index].InOctets
	}
	var result []Flow
	for _, index := range active {
		port := &ports[index]
		share := 1 + mulDiv(uint64(max(count-len(active), 0)), port.InOctets, max(total, 1))
		share = min(share, port.InUnicast, clientPorts)
		result = append(result, splitPort(device, ports, index, share)...)
	}
	return result
}

// ActivePorts is how many ports have traffic to report.
func ActivePorts(ports []Port) int { return len(activePorts(ports)) }

func activePorts(ports []Port) []int {
	var active []int
	for index := range ports {
		if ports[index].InUnicast > 0 {
			active = append(active, index)
		}
	}
	return active
}

func splitPort(device Device, ports []Port, index int, count uint64) []Flow {
	port := &ports[index]
	octets := flowOctets(port)
	flows := make([]Flow, 0, count)
	for n := range count {
		flows = append(flows, Conversation(device, ports, index, n))
	}

	// The first conversation is the largest and the others fall off behind it.
	// Rounding always leaves something over, and it goes to the first.
	var weights uint64
	for n := range count {
		weights += weightScale / (n + 1)
	}
	packetsLeft, octetsLeft := port.InUnicast, octets
	for n := range flows {
		flows[n].Packets = 1 + mulDiv(port.InUnicast-count, weightScale/(uint64(n)+1), weights)
		flows[n].Octets = mulDiv(octets, flows[n].Packets, port.InUnicast)
		packetsLeft -= flows[n].Packets
		octetsLeft -= flows[n].Octets
	}
	flows[0].Packets += packetsLeft
	flows[0].Octets += octetsLeft
	return flows
}

// flowOctets is the part of what a port received that its flows account for.
func flowOctets(port *Port) uint64 {
	unicast := mulDiv(port.InOctets, port.InUnicast, max(port.InPackets, port.InUnicast))
	framing := port.InUnicast * frameOverhead
	return max(unicast, framing+port.InUnicast*smallestPacket) - framing
}

// Conversation is the nth conversation that comes in through ports[index], and
// the same one every time. It leaves out how much was counted.
func Conversation(device Device, ports []Port, index int, n uint64) Flow {
	flow := conversation(device, ports, index, n)
	firstPort := hash(device.Name, ports[index].Index, "port") % clientPorts
	client := uint16(firstClientPort + (firstPort+n)%clientPorts)
	if flow.SourcePort == 0 {
		flow.SourcePort = client
	} else {
		flow.DestinationPort = client
	}
	return flow
}

// conversation leaves the client's port at zero.
func conversation(device Device, ports []Port, index int, n uint64) Flow {
	port := &ports[index]
	seed := func(what string) uint64 { return hash(device.Name, port.Index, what+strconv.FormatUint(n, 10)) }
	flow := Flow{Input: port.Index}
	beyond := device.Addresses
	if out := outputPort(ports, index, seed("output")); out != nil {
		flow.Output, beyond = out.Index, out.Hosts
	}
	ipv6 := useIPv6(port.Hosts, beyond, seed("family"))
	flow.Source = pickHost(port.Hosts, ipv6, seed("source"), unknownSource())
	flow.Destination = pickHost(beyond, ipv6, seed("destination"), unknownDestination())

	known := applications()
	app := known[seed("application")%uint64(len(known))]
	flow.Protocol = app.protocol
	if app.protocol == protocolTCP {
		flow.TCPFlags = tcpFlagsSeen
	}
	if seed("direction")%2 == 0 {
		flow.DestinationPort = app.port
	} else {
		flow.SourcePort = app.port
	}
	return flow
}

// outputPort picks where a conversation leaves, busier ports more often. The
// seed is scaled to the total, so the same shares give the same port however
// much was sent. It is nil when no other port sends anything: the traffic was
// for the device itself.
func outputPort(ports []Port, input int, seed uint64) *Port {
	var total uint64
	for index := range ports {
		if index != input {
			total += ports[index].OutOctets
		}
	}
	if total == 0 {
		return nil
	}
	at, _ := bits.Mul64(seed, total)
	for index := range ports {
		if index == input {
			continue
		}
		if at < ports[index].OutOctets {
			return &ports[index]
		}
		at -= ports[index].OutOctets
	}
	return nil
}

func hasFamily(hosts []netip.Addr, ipv6 bool) bool {
	return slices.ContainsFunc(hosts, func(host netip.Addr) bool { return host.Is6() == ipv6 })
}

// useIPv6 decides a conversation's address family. Nothing is known about the
// far side of a port without hosts, so it takes the family of the other side.
func useIPv6(source, destination []netip.Addr, seed uint64) bool {
	both := func(ipv6 bool) bool {
		return (len(source) == 0 || hasFamily(source, ipv6)) &&
			(len(destination) == 0 || hasFamily(destination, ipv6))
	}
	if !both(true) || len(source)+len(destination) == 0 {
		return false
	}
	return !both(false) || seed%ipv6Share == 0
}

// unknownHosts are the networks that stand in for hosts no one knows. The two
// ends use different ones, so a conversation never has one address twice.
type unknownHosts struct {
	ipv4 [4]byte
	ipv6 [16]byte
}

func unknownSource() unknownHosts {
	return unknownHosts{ipv4: [4]byte{198, 51, 100}, ipv6: [16]byte{0x20, 0x01, 0x0d, 0xb8}}
}

func unknownDestination() unknownHosts {
	return unknownHosts{ipv4: [4]byte{203, 0, 113}, ipv6: [16]byte{0x20, 0x01, 0x0d, 0xb8, 7: 1}}
}

// pickHost takes one of the hosts, or an unknown one where none has the family.
func pickHost(hosts []netip.Addr, ipv6 bool, seed uint64, unknown unknownHosts) netip.Addr {
	if hasFamily(hosts, ipv6) {
		for at := seed % uint64(len(hosts)); ; at = (at + 1) % uint64(len(hosts)) {
			if hosts[at].Is6() == ipv6 {
				return hosts[at]
			}
		}
	}
	host := byte(1 + seed%unknownHostCount)
	if ipv6 {
		unknown.ipv6[15] = host
		return netip.AddrFrom16(unknown.ipv6)
	}
	unknown.ipv4[3] = host
	return netip.AddrFrom4(unknown.ipv4)
}

// mulDiv is a*b/c without overflow. Callers keep the result within 64 bits.
func mulDiv(a, b, c uint64) uint64 {
	high, low := bits.Mul64(a, b)
	quotient, _ := bits.Div64(high, low, c)
	return quotient
}

func hash(device string, port uint32, what string) uint64 {
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(device + "\x00" + strconv.FormatUint(uint64(port), 10) + "\x00" + what))
	value := sum.Sum64()
	// FNV leaves the low bits of similar strings alike, and they are what a
	// remainder uses.
	const (
		half = 33
		odd  = 0xff51afd7ed558ccd
	)
	value ^= value >> half
	value *= odd
	return value ^ value>>half
}
