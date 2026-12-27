package protocols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const dhcpv6ClientAddress = "fe80::ff:fe00:201"

func dhcpv6Pool(first, last string) *config.DHCPv6Config {
	return &config.DHCPv6Config{
		Enabled: true, PreferredLifetime: 1000, ValidLifetime: 2000, Preference: 7,
		Pools: []config.DHCPv6Pool{{Network: "fd00:51:d2::/64", RangeStart: first, RangeEnd: last}},
	}
}

func dhcpv6Device(name string, last byte, block *config.DHCPv6Config) config.Device {
	return config.Device{
		Name: name, Type: "server", MACAddress: net.HardwareAddr{2, 0, 0, 0, 9, last},
		IPAddresses: []net.IP{net.ParseIP(fmt.Sprintf("fd00:51:d2::%x", last))}, DHCPv6Config: block,
	}
}

// dhcpv6Stack is a session without networks.
func dhcpv6Stack(devices ...config.Device) *Stack {
	return NewStackWithTransport(idleTransport{}, &config.Config{Devices: devices}, logging.NewDebugConfig(0))
}

// dhcpv6NetworkStack is a session with networks whose core serves the
// tester's, as an SVI does.
func dhcpv6NetworkStack(t *testing.T, block *config.DHCPv6Config) *Stack {
	t.Helper()
	cfg := dualStackPlacementConfig()
	for index := range cfg.Devices {
		if cfg.Devices[index].Name == placementCore {
			cfg.Devices[index].DHCPv6Config = block
		}
	}
	stack := NewStackWithTransport(idleTransport{}, cfg, logging.NewDebugConfig(0))
	stack.ConfigureFabric(compilePlacement(t, cfg))
	return stack
}

func dhcpv6Identifier(mac net.HardwareAddr) []byte {
	return append([]byte{0, 3, 0, 1}, mac...)
}

func clientOption(mac net.HardwareAddr) layers.DHCPv6Option {
	return layers.NewDHCPv6Option(layers.DHCPv6OptClientID, dhcpv6Identifier(mac))
}

func associationOption(iaid byte, addresses ...string) layers.DHCPv6Option {
	data := append([]byte{0, 0, 0, iaid}, make([]byte, 8)...)
	for _, address := range addresses {
		data = append(data, encodeDHCPv6Option(dhcpv6Address(netip.MustParseAddr(address), 0, 0))...)
	}
	return layers.NewDHCPv6Option(layers.DHCPv6OptIANA, data)
}

func dhcpv6Frame(
	t *testing.T, mac net.HardwareAddr, kind layers.DHCPv6MsgType, options ...layers.DHCPv6Option,
) *Packet {
	t.Helper()
	group := net.ParseIP("ff02::1:2")
	ip := &layers.IPv6{
		Version: 6, NextHeader: layers.IPProtocolUDP, HopLimit: 1,
		SrcIP: net.ParseIP(dhcpv6ClientAddress), DstIP: group,
	}
	udp := &layers.UDP{SrcPort: dhcpv6ClientPort, DstPort: UDPPortDHCPv6}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{SrcMAC: mac, DstMAC: IPv6MulticastToMAC(group), EthernetType: layers.EthernetTypeIPv6},
		ip, udp, &layers.DHCPv6{MsgType: kind, TransactionID: []byte{1, 2, 3}, Options: options})
	if err != nil {
		t.Fatal(err)
	}
	packet, err := ParsePacket(buffer.Bytes(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

// askDHCPv6 puts a client's message on the wire and returns what each server
// sent back to that client.
func askDHCPv6(
	t *testing.T, stack *Stack, mac net.HardwareAddr, kind layers.DHCPv6MsgType, options ...layers.DHCPv6Option,
) []*layers.DHCPv6 {
	t.Helper()
	return exchangeDHCPv6(t, stack, mac, dhcpv6Frame(t, mac, kind, options...))
}

func exchangeDHCPv6(t *testing.T, stack *Stack, mac net.HardwareAddr, frame *Packet) []*layers.DHCPv6 {
	t.Helper()
	stack.decodePacket(frame)
	var replies []*layers.DHCPv6
	for len(stack.sendQueue) > 0 {
		packet := <-stack.sendQueue
		frame := gopacket.NewPacket(packet.Buffer[:packet.Length], layers.LayerTypeEthernet, gopacket.Default)
		reply, ok := frame.Layer(layers.LayerTypeDHCPv6).(*layers.DHCPv6)
		if !ok {
			continue
		}
		ethernet, _ := frame.LinkLayer().(*layers.Ethernet)
		ip, _ := frame.NetworkLayer().(*layers.IPv6)
		udp, _ := frame.TransportLayer().(*layers.UDP)
		if ethernet == nil || !bytes.Equal(ethernet.DstMAC, mac) ||
			ip == nil || ip.DstIP.String() != dhcpv6ClientAddress || !ip.SrcIP.IsLinkLocalUnicast() ||
			udp == nil || udp.SrcPort != 547 || udp.DstPort != 546 {
			t.Fatalf("a client cannot hear %v", frame)
		}
		if !bytes.Equal(reply.TransactionID, []byte{1, 2, 3}) {
			t.Errorf("transaction %x, want the client's", reply.TransactionID)
		}
		replies = append(replies, reply)
	}
	return replies
}

func onlyReply(t *testing.T, replies []*layers.DHCPv6, kind layers.DHCPv6MsgType) *layers.DHCPv6 {
	t.Helper()
	if len(replies) != 1 || replies[0].MsgType != kind {
		t.Fatalf("replies %v, want one %s", replies, kind)
	}
	return replies[0]
}

func dhcpv6OptionOf(message *layers.DHCPv6, code layers.DHCPv6Opt) []byte {
	for _, option := range message.Options {
		if option.Code == code {
			return option.Data
		}
	}
	return nil
}

// associationText is the addresses with their lifetimes, or the status, of the
// first association in message.
func associationText(t *testing.T, message *layers.DHCPv6) string {
	t.Helper()
	data := dhcpv6OptionOf(message, layers.DHCPv6OptIANA)
	if len(data) < dhcpv6IAHeaderLen {
		t.Fatalf("no address association in %v", message)
	}
	var text strings.Builder
	for rest := data[dhcpv6IAHeaderLen:]; len(rest) > 0; {
		length := int(binary.BigEndian.Uint16(rest[2:]))
		value := rest[4 : 4+length]
		if layers.DHCPv6Opt(binary.BigEndian.Uint16(rest)) == layers.DHCPv6OptIAAddr {
			fmt.Fprintf(&text, "%s %d %d;", netip.AddrFrom16([16]byte(value)),
				binary.BigEndian.Uint32(value[16:]), binary.BigEndian.Uint32(value[20:]))
		} else {
			fmt.Fprintf(&text, "%s;", layers.DHCPv6StatusCode(binary.BigEndian.Uint16(value)))
		}
		rest = rest[4+length:]
	}
	return text.String()
}

func serverOption(t *testing.T, message *layers.DHCPv6) layers.DHCPv6Option {
	t.Helper()
	identifier := dhcpv6OptionOf(message, layers.DHCPv6OptServerID)
	if identifier == nil {
		t.Fatalf("no server identifier in %v", message)
	}
	return layers.NewDHCPv6Option(layers.DHCPv6OptServerID, identifier)
}

// A client's whole life with a server, in both kinds of session.
func TestDHCPv6LeasesAnAddress(t *testing.T) {
	block := dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff")
	stacks := map[string]*Stack{
		"without networks": dhcpv6Stack(dhcpv6Device("srv", 2, block)),
		"with networks":    dhcpv6NetworkStack(t, block),
	}
	for name, stack := range stacks {
		t.Run(name, func(t *testing.T) { leaseAndRelease(t, stack) })
	}
}

func leaseAndRelease(t *testing.T, stack *Stack) {
	t.Helper()
	const leased = "fd00:51:d2::100 1000 2000;"
	mac := placementClient(1)
	ask := func(kind layers.DHCPv6MsgType, options ...layers.DHCPv6Option) *layers.DHCPv6 {
		t.Helper()
		replies := askDHCPv6(t, stack, mac, kind, append(options, clientOption(mac))...)
		return onlyReply(t, replies, layers.DHCPv6MsgTypeReply)
	}
	offer := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	if got := associationText(t, offer); got != leased {
		t.Errorf("offered %q, want %q", got, leased)
	}
	if got := dhcpv6OptionOf(offer, layers.DHCPv6OptPreference); !bytes.Equal(got, []byte{7}) {
		t.Errorf("preference %v, want 7", got)
	}
	server, mine := serverOption(t, offer), associationOption(1, "fd00:51:d2::100")
	foreign := associationOption(9, "fd00:51:d2::100")
	for _, step := range []struct {
		kind    layers.DHCPv6MsgType
		options []layers.DHCPv6Option
		want    string
	}{
		{layers.DHCPv6MsgTypeRequest, []layers.DHCPv6Option{server, mine}, leased},
		{layers.DHCPv6MsgTypeRenew, []layers.DHCPv6Option{server, mine}, leased},
		{layers.DHCPv6MsgTypeRebind, []layers.DHCPv6Option{mine}, leased},
		{layers.DHCPv6MsgTypeRelease, []layers.DHCPv6Option{server, foreign}, "NoBinding;"},
		{layers.DHCPv6MsgTypeDecline, []layers.DHCPv6Option{server, foreign}, "NoBinding;"},
	} {
		if got := associationText(t, ask(step.kind, step.options...)); got != step.want {
			t.Errorf("%s answered %q, want %q", step.kind, got, step.want)
		}
	}

	released := ask(layers.DHCPv6MsgTypeRelease, server, mine)
	if got := dhcpv6OptionOf(released, layers.DHCPv6OptStatusCode); !bytes.Equal(got, []byte{0, 0}) {
		t.Errorf("release answered status %v", got)
	}
	next := placementClient(2)
	offer = onlyReply(t, askDHCPv6(t, stack, next, layers.DHCPv6MsgTypeSolicit,
		clientOption(next), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	if got := associationText(t, offer); got != leased {
		t.Errorf("the released address went to nobody: next client got %q", got)
	}
	if stats := stack.GetStats(); stats.DHCPOffers != 2 || stats.DHCPAcks != 3 {
		t.Errorf("counted %d offers and %d grants, want 2 and 3", stats.DHCPOffers, stats.DHCPAcks)
	}
}

// The identifier survives a restart and so does a client's address: the new
// server takes the client's word for one that is free.
func TestDHCPv6ClientKeepsItsAddressOverARestart(t *testing.T) {
	device := dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff"))
	mac := placementClient(1)
	offer := onlyReply(t, askDHCPv6(t, dhcpv6Stack(device), mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)

	again := onlyReply(t, askDHCPv6(t, dhcpv6Stack(device), mac, layers.DHCPv6MsgTypeRenew,
		clientOption(mac), serverOption(t, offer), associationOption(1, "fd00:51:d2::150")), layers.DHCPv6MsgTypeReply)

	if got := associationText(t, again); got != "fd00:51:d2::150 1000 2000;" {
		t.Errorf("renewed to %q", got)
	}
}

// A client that comes from another network is told that its address ends.
func TestDHCPv6EndsAForeignAddress(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")))
	mac := placementClient(1)
	server := layers.NewDHCPv6Option(layers.DHCPv6OptServerID, dhcpv6Identifier(net.HardwareAddr{2, 0, 0, 0, 9, 2}))
	foreign := associationOption(1, "fd00:99::5")

	renewed := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeRenew,
		clientOption(mac), server, foreign), layers.DHCPv6MsgTypeReply)
	if got := associationText(t, renewed); got != "NoBinding;fd00:99::5 0 0;" {
		t.Errorf("renew answered %q", got)
	}
	if got := askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeRebind, clientOption(mac), foreign); len(got) != 0 {
		t.Errorf("rebind of an unknown address answered %v", got)
	}
	for address, want := range map[string][]byte{"fd00:99::5": {0, 4}, "fd00:51:d2::7": {0, 0}} {
		confirmed := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeConfirm,
			clientOption(mac), associationOption(1, address)), layers.DHCPv6MsgTypeReply)
		if got := dhcpv6OptionOf(confirmed, layers.DHCPv6OptStatusCode); !bytes.Equal(got, want) {
			t.Errorf("confirm of %s answered status %v, want %v", address, got, want)
		}
	}
	requested := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeRequest,
		clientOption(mac), server, foreign), layers.DHCPv6MsgTypeReply)
	if got := associationText(t, requested); got != "NotOnLink;" {
		t.Errorf("request answered %q", got)
	}
}

// One message takes a few leases at most, and its answer fits a frame.
func TestDHCPv6MessageIsBounded(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff")))
	mac := placementClient(1)
	message := func(associations int, addresses ...string) []layers.DHCPv6Option {
		options := []layers.DHCPv6Option{clientOption(mac)}
		for index := range associations {
			options = append(options, associationOption(byte(index), addresses...))
		}
		return options
	}
	stack.decodePacket(dhcpv6Frame(t, mac, layers.DHCPv6MsgTypeSolicit, message(maxDHCPv6Associations)...))
	if len(stack.sendQueue) != 1 {
		t.Fatalf("%d answers to a full message, want 1", len(stack.sendQueue))
	}
	if answer := <-stack.sendQueue; answer.Length > 1280 {
		t.Errorf("the answer is %d bytes long", answer.Length)
	}
	for _, options := range [][]layers.DHCPv6Option{
		message(maxDHCPv6Associations + 1), message(3, "fd00:51:d2::1", "fd00:51:d2::2", "fd00:51:d2::3"),
	} {
		if got := askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit, options...); len(got) != 0 {
			t.Errorf("a message that asks for too much was answered: %v", got)
		}
	}
}

// The largest answer: every association gets its address and hears the end of
// the one it named, next to the longest identifier and as many settings as a
// scenario may have.
func TestDHCPv6LargestAnswerFitsAFrame(t *testing.T) {
	block := dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")
	for range 38 {
		block.DNSServers = append(block.DNSServers, net.ParseIP("fd00::53"))
	}
	block.DomainList = []string{"abcdefghij"}
	if err := block.Validate(); err != nil {
		t.Fatal(err)
	}
	device := dhcpv6Device("server", 1, block)
	server, err := newDHCPv6Server(&device)
	if err != nil {
		t.Fatal(err)
	}
	link := dhcpv6Link{contains: server.inNetwork, occupied: func(netip.Addr) bool { return false }}
	request := dhcpv6Request{
		DHCPv6: &layers.DHCPv6{MsgType: layers.DHCPv6MsgTypeRequest, TransactionID: []byte{1, 2, 3}},
		client: make([]byte, maxDUIDSize), server: server.duid,
	}
	for iaid := range byte(maxDHCPv6Associations) {
		request.associations = append(request.associations, dhcpv6Association{iaid: [dhcpv6IAIDLen]byte{iaid}})
	}
	server.answer(request, link)
	request.MsgType = layers.DHCPv6MsgTypeRenew
	for index := range request.associations {
		request.associations[index].addresses = []netip.Addr{netip.AddrFrom16([ipv6AddrSize]byte{15: byte(index + 1)})}
	}
	reply := server.answer(request, link)
	stack := dhcpv6Stack(device)
	if err = stack.sendDHCPv6Reply(&device, reply, dhcpv6Frame(t, device.MACAddress, layers.DHCPv6MsgTypeRenew),
		net.ParseIP(dhcpv6ClientAddress)); err != nil {
		t.Fatal(err)
	}
	packet := <-stack.sendQueue
	const largest = 1500
	const ethernetHeader = 14
	if size := packet.Length - ethernetHeader; size > largest || size < largest-100 {
		t.Errorf("the answer has %d octets, want just under %d", size, largest)
	}
}

// A block that reaches the server without lifetimes gets the usual ones.
func TestDHCPv6ServerHasLifetimes(t *testing.T) {
	block := dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")
	block.PreferredLifetime, block.ValidLifetime = 0, 0
	device := dhcpv6Device("server", 1, block)
	server, err := newDHCPv6Server(&device)
	if err != nil || server.config.PreferredLifetime == 0 || server.config.ValidLifetime == 0 {
		t.Errorf("lifetimes %+v, %v", server, err)
	}
}

// Clients ask while the scenario is reloaded.
func TestDHCPv6AnswersDuringReloads(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff")))
	mac := placementClient(1)
	frame := dhcpv6Frame(t, mac, layers.DHCPv6MsgTypeSolicit, clientOption(mac), associationOption(1))
	var asking sync.WaitGroup
	asking.Go(func() {
		for range 200 {
			stack.decodePacket(frame)
			for len(stack.sendQueue) > 0 {
				<-stack.sendQueue
			}
		}
	})
	for range 20 {
		err := stack.ReloadConfig(&config.Config{Devices: []config.Device{
			dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff")),
		}})
		if err != nil {
			t.Error(err)
		}
	}
	asking.Wait()
}

func TestDHCPv6PoolOfOneAddress(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::2", "fd00:51:d2::3")))
	now := time.Now()
	for _, server := range stack.dhcpv6Servers {
		server.now = func() time.Time { return now }
	}
	offer := func(last byte) string {
		mac := placementClient(last)
		return associationText(t, onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
			clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise))
	}
	// ::2 is the server's own address.
	if got := offer(1); got != "fd00:51:d2::3 1000 2000;" {
		t.Errorf("first client was offered %q", got)
	}
	if got := offer(2); got != "NoAddressAvailable;" {
		t.Errorf("second client was offered %q", got)
	}
	now = now.Add(dhcpv6OfferHold)
	if got := offer(2); got != "fd00:51:d2::3 1000 2000;" {
		t.Errorf("an offer nobody took still blocks its address: %q", got)
	}
}

func TestDHCPv6DeclinedAddressStaysOut(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")))
	mac := placementClient(1)
	offer := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeDecline,
		clientOption(mac), serverOption(t, offer), associationOption(1, "fd00:51:d2::100"))

	next := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	if got := associationText(t, next); got != "fd00:51:d2::101 1000 2000;" {
		t.Errorf("after a decline the client was offered %q", got)
	}
}

// A client that declines everything it gets leaves the leases to the others,
// and its oldest address comes back when it has declined too many.
func TestDHCPv6DeclinedAddressesAreBounded(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff")))
	mac, now := placementClient(1), time.Now()
	for _, server := range stack.dhcpv6Servers {
		server.now = func() time.Time { return now }
		for index := range maxDHCPv6Declined + 1 {
			now = now.Add(time.Second)
			offer := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
				clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
			offered := fmt.Sprintf("fd00:51:d2::%x", 0x100+index)
			askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeDecline,
				clientOption(mac), serverOption(t, offer), associationOption(1, offered))
		}
		if len(server.declined) != maxDHCPv6Declined || len(server.held) != 0 {
			t.Errorf("%d declined and %d held", len(server.declined), len(server.held))
		}
	}
	next := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	if got := associationText(t, next); got != "fd00:51:d2::100 1000 2000;" {
		t.Errorf("then the client was offered %q", got)
	}
}

// No client gets the address of a simulated device on its link, nor the one
// all routers share. The same address in another segment does not count.
func TestDHCPv6PassesAddressesInUse(t *testing.T) {
	pool := dhcpv6Pool("fd00:51:d2::", "fd00:51:d2::ff")
	segments := &config.Config{Segments: []config.Segment{
		{Tag: 10, Devices: []config.Device{dhcpv6Device("a", 1, pool), dhcpv6Device("b", 2, nil)}},
		{Tag: 20, Devices: []config.Device{dhcpv6Device("c", 1, pool)}},
	}}
	onVLAN := dhcpv6Device("b", 2, nil)
	onVLAN.VLAN = 30
	networks := dualStackPlacementConfig()
	for index := range networks.Devices {
		device := &networks.Devices[index]
		switch device.Name {
		case placementCore: // it has ::2 on the client's network
			device.DHCPv6Config = pool
		case placementAccess:
			device.IPAddresses = append(device.IPAddresses, net.ParseIP("fd00:51:d2::1"))
		}
	}
	fabricStack := NewStackWithTransport(idleTransport{}, networks, logging.NewDebugConfig(0))
	fabricStack.ConfigureFabric(compilePlacement(t, networks))

	mac := placementClient(1)
	for name, test := range map[string]struct {
		stack *Stack
		vlan  int
		want  string
	}{
		"one table":             {dhcpv6Stack(dhcpv6Device("a", 1, pool), onVLAN), 30, "fd00:51:d2::3"},
		"segment with both":     {NewStackWithTransport(idleTransport{}, segments, logging.NewDebugConfig(0)), 10, "fd00:51:d2::3"},
		"segment with one only": {NewStackWithTransport(idleTransport{}, segments, logging.NewDebugConfig(0)), 20, "fd00:51:d2::2"},
		"networks":              {fabricStack, 0, "fd00:51:d2::3"},
	} {
		t.Run(name, func(t *testing.T) {
			frame := dhcpv6Frame(t, mac, layers.DHCPv6MsgTypeSolicit, clientOption(mac), associationOption(1))
			frame.VLAN = test.vlan
			offer := onlyReply(t, exchangeDHCPv6(t, test.stack, mac, frame), layers.DHCPv6MsgTypeAdvertise)
			if got := associationText(t, offer); got != test.want+" 1000 2000;" {
				t.Errorf("offered %q, want %s", got, test.want)
			}
		})
	}
}

// Neither a pool of a whole /64 nor clients that never stop asking may cost
// more than the table.
func TestDHCPv6TableIsBounded(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::", "fd00:51:d2::ffff:ffff:ffff:ffff")))
	link := dhcpv6Link{
		contains: func(netip.Addr) bool { return true }, occupied: func(netip.Addr) bool { return false },
	}
	for _, server := range stack.dhcpv6Servers {
		for index := range maxDHCPv6Leases + 1 {
			binding := dhcpv6Binding{duid: strconv.Itoa(index)}
			address, ok := server.free(link)
			if ok != (index < maxDHCPv6Leases) {
				t.Fatalf("client %d got an address: %t", index, ok)
			}
			if ok {
				server.hold(binding, address, time.Hour)
			}
		}
	}
	mac := placementClient(1)
	refused := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit,
		clientOption(mac), associationOption(1)), layers.DHCPv6MsgTypeAdvertise)
	if got := associationText(t, refused); got != "NoAddressAvailable;" {
		t.Errorf("a full server offered %q", got)
	}
}

func TestDHCPv6GivesItsSettings(t *testing.T) {
	block := &config.DHCPv6Config{
		Enabled:    true,
		DNSServers: []net.IP{net.ParseIP("fd00::53")}, DomainList: []string{"a.example"},
		SNTPServers: []net.IP{net.ParseIP("fd00::1")}, NTPServers: []net.IP{net.ParseIP("fd00::2")},
		SIPServers: []net.IP{net.ParseIP("fd00::3")}, SIPDomains: []string{"sip.example."},
	}
	mac := placementClient(1)
	reply := onlyReply(t, askDHCPv6(t, dhcpv6Stack(dhcpv6Device("srv", 2, block)), mac,
		layers.DHCPv6MsgTypeInformationRequest), layers.DHCPv6MsgTypeReply)
	for code, want := range map[layers.DHCPv6Opt]string{
		layers.DHCPv6OptDNSServers:            string(net.ParseIP("fd00::53")),
		layers.DHCPv6OptDomainList:            "\x01a\x07example\x00",
		layers.DHCPv6OptSNTPServers:           string(net.ParseIP("fd00::1")),
		layers.DHCPv6OptNTPServer:             "\x00\x01\x00\x10" + string(net.ParseIP("fd00::2")),
		layers.DHCPv6OptSIPServersAddressList: string(net.ParseIP("fd00::3")),
		layers.DHCPv6OptSIPServersDomainList:  "\x03sip\x07example\x00",
	} {
		if got := dhcpv6OptionOf(reply, code); string(got) != want {
			t.Errorf("option %s is %x, want %x", code, got, want)
		}
	}
}

// Two servers are two servers, and a client's Request reaches the one it names.
func TestDHCPv6ServersAreApart(t *testing.T) {
	stack := dhcpv6Stack(
		dhcpv6Device("one", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")),
		dhcpv6Device("two", 3, dhcpv6Pool("fd00:51:d2::200", "fd00:51:d2::2ff")),
		dhcpv6Device("off", 4, &config.DHCPv6Config{Pools: dhcpv6Pool("fd00:51:d2::300", "fd00:51:d2::3ff").Pools}),
		dhcpv6Device("none", 5, nil),
	)
	mac := placementClient(1)
	offers := askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit, clientOption(mac), associationOption(1))
	if len(offers) != 2 {
		t.Fatalf("%d offers, want 2", len(offers))
	}
	for _, offer := range offers {
		reply := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeRequest,
			clientOption(mac), serverOption(t, offer), associationOption(1)), layers.DHCPv6MsgTypeReply)
		if got, want := associationText(t, reply), associationText(t, offer); got != want {
			t.Errorf("requested %q and got %q", want, got)
		}
	}
}

func TestDHCPv6RefusesAPrefix(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")))
	mac := placementClient(1)
	reply := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit, clientOption(mac),
		layers.NewDHCPv6Option(layers.DHCPv6OptIAPD, append([]byte{0, 0, 0, 5}, make([]byte, 8)...)),
	), layers.DHCPv6MsgTypeAdvertise)
	want := []byte{0, 0, 0, 5, 0, 0, 0, 0, 0, 0, 0, 0, 0, 13, 0, 2, 0, 6}
	if got := dhcpv6OptionOf(reply, layers.DHCPv6OptIAPD); !bytes.Equal(got, want) {
		t.Errorf("prefix association %x, want %x", got, want)
	}
}

func TestDHCPv6HasNoTemporaryAddresses(t *testing.T) {
	stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")))
	mac := placementClient(1)
	reply := onlyReply(t, askDHCPv6(t, stack, mac, layers.DHCPv6MsgTypeSolicit, clientOption(mac),
		layers.NewDHCPv6Option(layers.DHCPv6OptIATA, []byte{0, 0, 0, 5})), layers.DHCPv6MsgTypeAdvertise)
	want := []byte{0, 0, 0, 5, 0, 13, 0, 2, 0, 2}
	if got := dhcpv6OptionOf(reply, layers.DHCPv6OptIATA); !bytes.Equal(got, want) {
		t.Errorf("temporary association %x, want %x", got, want)
	}
	if got := stack.GetStats().DHCPRequests; got != 1 {
		t.Errorf("%d requests counted, want 1", got)
	}
}

// Messages a server must not answer (RFC 8415 section 16).
func TestDHCPv6StaysSilent(t *testing.T) {
	mac := placementClient(1)
	client, other := clientOption(mac), layers.NewDHCPv6Option(layers.DHCPv6OptServerID, []byte{0, 3, 0, 1, 9})
	for name, test := range map[string]struct {
		kind    layers.DHCPv6MsgType
		options []layers.DHCPv6Option
	}{
		"solicit without a client":  {layers.DHCPv6MsgTypeSolicit, []layers.DHCPv6Option{associationOption(1)}},
		"solicit to a server":       {layers.DHCPv6MsgTypeSolicit, []layers.DHCPv6Option{client, other}},
		"request to another server": {layers.DHCPv6MsgTypeRequest, []layers.DHCPv6Option{client, other}},
		"request to no server":      {layers.DHCPv6MsgTypeRequest, []layers.DHCPv6Option{client}},
		"confirm without address":   {layers.DHCPv6MsgTypeConfirm, []layers.DHCPv6Option{client, associationOption(1)}},
		"information with address": {
			layers.DHCPv6MsgTypeInformationRequest, []layers.DHCPv6Option{associationOption(1)},
		},
		"another server's reply": {layers.DHCPv6MsgTypeReply, []layers.DHCPv6Option{client, other}},
		"identifier too long": {layers.DHCPv6MsgTypeSolicit, []layers.DHCPv6Option{
			layers.NewDHCPv6Option(layers.DHCPv6OptClientID, make([]byte, maxDUIDSize+1)),
		}},
		"two clients": {layers.DHCPv6MsgTypeSolicit, []layers.DHCPv6Option{
			client, clientOption(placementClient(2)), associationOption(1),
		}},
		"short association": {layers.DHCPv6MsgTypeSolicit, []layers.DHCPv6Option{
			client, layers.NewDHCPv6Option(layers.DHCPv6OptIANA, make([]byte, 5)),
		}},
	} {
		t.Run(name, func(t *testing.T) {
			stack := dhcpv6Stack(dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff")))
			if got := askDHCPv6(t, stack, mac, test.kind, test.options...); len(got) != 0 {
				t.Errorf("answered %v", got)
			}
		})
	}
}

// A block without `enabled: true` starts no server.
func TestDHCPv6NeedsToBeEnabled(t *testing.T) {
	const pools = `pools: [{range_start: "fd00:51:d2::100", range_end: "fd00:51:d2::1ff"}]`
	for block, answers := range map[string]int{"{}": 0, "{" + pools + "}": 0, "{enabled: true, " + pools + "}": 1} {
		cfg, err := config.LoadYAMLBytes([]byte(`devices:
  - name: srv
    type: server
    mac: "02:00:00:00:09:02"
    ips: ["fd00:51:d2::2"]
    dhcpv6: ` + block + "\n"))
		if err != nil {
			t.Errorf("%s: %v", block, err)
			continue
		}
		mac := placementClient(1)
		replies := askDHCPv6(t, dhcpv6Stack(cfg.Devices...), mac, layers.DHCPv6MsgTypeSolicit,
			clientOption(mac), associationOption(1))
		if len(replies) != answers {
			t.Errorf("%s: %d answers, want %d", block, len(replies), answers)
		}
	}
}

func busyDHCPv6Server(b *testing.B, leases int, expired bool) *dhcpv6Server {
	b.Helper()
	device := dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::ffff"))
	server, err := newDHCPv6Server(&device)
	if err != nil {
		b.Fatal(err)
	}
	address := server.pools[0].first
	for index := range leases {
		server.hold(dhcpv6Binding{duid: strconv.Itoa(index)}, address, time.Hour)
		address = address.Next()
	}
	if expired {
		later := time.Now().Add(2 * time.Hour)
		server.now = func() time.Time { return later }
	}
	return server
}

// BenchmarkDHCPv6BusyServer is the dearest message: eight new associations
// when all but eight leases are taken, or all of them have just run out.
func BenchmarkDHCPv6BusyServer(b *testing.B) {
	mac := placementClient(1)
	data := []byte{byte(layers.DHCPv6MsgTypeSolicit), 1, 2, 3}
	data = append(data, encodeDHCPv6Option(clientOption(mac))...)
	for index := range maxDHCPv6Associations {
		data = append(data, encodeDHCPv6Option(associationOption(byte(index)))...)
	}
	for name, leases := range map[string]int{
		"NearlyFull": maxDHCPv6Leases - maxDHCPv6Associations, "AllExpired": maxDHCPv6Leases,
	} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				server := busyDHCPv6Server(b, leases, name == "AllExpired")
				link := dhcpv6Link{contains: server.inNetwork, occupied: func(netip.Addr) bool { return false }}
				request, err := parseDHCPv6Request(data)
				if err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				if reply := server.answer(request, link); reply == nil {
					b.Fatal("no answer")
				}
			}
		})
	}
}

func FuzzDHCPv6Request(f *testing.F) {
	seed := func(kind byte, options ...layers.DHCPv6Option) {
		data := []byte{kind, 1, 2, 3}
		for _, option := range options {
			data = append(data, encodeDHCPv6Option(option)...)
		}
		f.Add(data)
	}
	mac := placementClient(1)
	seed(1, clientOption(mac), associationOption(1, "fd00:51:d2::100"))
	seed(5, clientOption(mac), layers.NewDHCPv6Option(layers.DHCPv6OptServerID,
		dhcpv6Identifier(net.HardwareAddr{2, 0, 0, 0, 9, 2})), associationOption(1, "fd00:99::5"))
	seed(11)
	device := dhcpv6Device("srv", 2, dhcpv6Pool("fd00:51:d2::100", "fd00:51:d2::1ff"))
	server, err := newDHCPv6Server(&device)
	if err != nil {
		f.Fatal(err)
	}
	link := dhcpv6Link{contains: server.inNetwork, occupied: func(netip.Addr) bool { return false }}
	f.Fuzz(func(t *testing.T, data []byte) {
		request, parseErr := parseDHCPv6Request(data)
		if parseErr != nil {
			return
		}
		reply := server.answer(request, link)
		if len(server.held) > maxDHCPv6Leases || len(server.addresses) > maxDHCPv6Leases {
			t.Fatalf("%d addresses held for %d clients", len(server.held), len(server.addresses))
		}
		if reply == nil {
			return
		}
		buffer := gopacket.NewSerializeBuffer()
		if serializeErr := reply.SerializeTo(buffer, gopacket.SerializeOptions{}); serializeErr != nil {
			t.Fatal(serializeErr)
		}
	})
}
