package protocols

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	groupBroadcast = "10.51.210.255"
	groupLimited   = "255.255.255.255"
	groupMDNS      = "224.0.0.251"
	groupWSD       = "239.255.255.250"
	groupNone      = "239.1.2.3"
)

// giveGroupServices makes device answer all three discovery protocols.
func giveGroupServices(device *config.Device) {
	device.MDNSConfig = &config.MDNSConfig{
		Enabled: true, Hostname: device.Name, TTL: 120,
		Services: []config.MDNSService{{Type: "_ipp._tcp", Port: 631, TXT: []string{"rp=ipp/print"}}},
	}
	device.NetBIOSConfig = &config.NetBIOSConfig{Enabled: true, Name: device.Name, Services: []string{"workstation"}}
	device.ONVIFConfig = &config.ONVIFConfig{Enabled: true, Name: "AXIS P3265-LVE", Hardware: "P3265-LVE"}
}

func groupDevice(index int) config.Device {
	return config.Device{
		Name: fmt.Sprintf("dev-%d", index), Type: "printer",
		MACAddress:  net.HardwareAddr{2, 0, 0, 7, byte(index >> 8), byte(index)},
		IPAddresses: []net.IP{net.IPv4(10, 51, 210, byte(index))},
	}
}

func groupStack(devices ...config.Device) *Stack {
	return NewStackWithTransport(idleTransport{}, &config.Config{Devices: devices}, logging.NewDebugConfig(0))
}

// groupNetworkStack is a session with networks in which the core, on the
// tester's network as Vlan210, and the access switch, which is not on it,
// both serve everything.
func groupNetworkStack(t *testing.T) *Stack {
	t.Helper()
	cfg := placementConfig()
	for index := range cfg.Devices {
		if device := &cfg.Devices[index]; device.Name == placementCore || device.Name == placementAccess {
			giveGroupServices(device)
		}
	}
	stack := NewStackWithTransport(idleTransport{}, cfg, logging.NewDebugConfig(0))
	stack.ConfigureFabric(compilePlacement(t, cfg))
	return stack
}

func groupFrame(t testing.TB, target string, source, port uint16, payload []byte) *Packet {
	t.Helper()
	destination := net.ParseIP(target).To4()
	mac := net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	if destination.IsMulticast() {
		mac = net.HardwareAddr{1, 0, 0x5e, destination[1] & 0x7f, destination[2], destination[3]}
	}
	// WS-Discovery clients send with TTL 1.
	ip := &layers.IPv4{
		Version: 4, TTL: 1, Protocol: layers.IPProtocolUDP,
		SrcIP: net.IPv4(10, 51, 210, 200).To4(), DstIP: destination,
	}
	udp := &layers.UDP{SrcPort: layers.UDPPort(source), DstPort: layers.UDPPort(port)}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	buffer := gopacket.NewSerializeBuffer()
	err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		&layers.Ethernet{SrcMAC: placementClient(1), DstMAC: mac, EthernetType: layers.EthernetTypeIPv4},
		ip, udp, gopacket.Payload(payload))
	if err != nil {
		t.Fatal(err)
	}
	packet, err := ParsePacket(buffer.Bytes(), 1)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

// groupReply is an answer frame as the asking host sees it.
type groupReply struct {
	ethernet *layers.Ethernet
	ip       *layers.IPv4
	udp      *layers.UDP
}

// askGroup puts a query on the wire and returns the frames that come back
// within the longest delay an answer may have.
func askGroup(t *testing.T, stack *Stack, target string, source, port uint16, payload []byte) []groupReply {
	t.Helper()
	stack.decodePacket(groupFrame(t, target, source, port, payload))
	stack.udpHandler.proxyWG.Wait()
	var replies []groupReply
	for len(stack.sendQueue) > 0 {
		packet := <-stack.sendQueue
		frame := gopacket.NewPacket(packet.Buffer[:packet.Length], layers.LayerTypeEthernet, gopacket.Default)
		ethernet, _ := frame.LinkLayer().(*layers.Ethernet)
		ip, _ := frame.NetworkLayer().(*layers.IPv4)
		udp, _ := frame.TransportLayer().(*layers.UDP)
		if ethernet == nil || ip == nil || udp == nil {
			t.Fatalf("not a UDP answer: %v", frame)
		}
		replies = append(replies, groupReply{ethernet, ip, udp})
	}
	return replies
}

func mdnsQuery(kind layers.DNSType, class layers.DNSClass, names ...string) []byte {
	query := &layers.DNS{ID: 7}
	for _, name := range names {
		query.Questions = append(query.Questions, layers.DNSQuestion{Name: []byte(name), Type: kind, Class: class})
	}
	buffer := gopacket.NewSerializeBuffer()
	if err := query.SerializeTo(buffer, gopacket.SerializeOptions{FixLengths: true}); err != nil {
		panic(err)
	}
	return bytes.Clone(buffer.Bytes())
}

func nameQuery(name string) []byte {
	query := binary.BigEndian.AppendUint16(nil, 9)
	query = append(query, 0x01, 0x10, 0, 1, 0, 0, 0, 0, 0, 0)
	query = append(query, (&NetBIOSHandler{}).encodeNetBIOSName(name, 0)...)
	return append(query, 0, nbnsRecordTypeNB, 0, 1)
}

func answerers(replies []groupReply) []string {
	var addresses []string
	for _, reply := range replies {
		addresses = append(addresses, reply.ip.SrcIP.String())
	}
	slices.Sort(addresses)
	return addresses
}

// Every query a real discovery tool sends to everyone reaches the devices that
// serve it on the asking host's link, and no others.
func TestGroupQueriesReachTheDevicesThatServeThem(t *testing.T) {
	one, two, plain := groupDevice(1), groupDevice(2), groupDevice(3)
	giveGroupServices(&one)
	giveGroupServices(&two)
	browse := mdnsQuery(layers.DNSTypePTR, layers.DNSClassIN, "_ipp._tcp.local")
	for name, session := range map[string]struct {
		stack func() *Stack
		want  []string
	}{
		"without networks": {
			func() *Stack { return groupStack(one, two, plain) }, []string{"10.51.210.1", "10.51.210.2"},
		},
		"with networks": {func() *Stack { return groupNetworkStack(t) }, []string{"10.51.210.2"}},
	} {
		for query, test := range map[string]struct {
			target  string
			port    uint16
			payload []byte
			silent  bool
		}{
			"mDNS":                     {target: groupMDNS, port: MDNSPort, payload: browse},
			"WS-Discovery":             {target: groupWSD, port: UDPPortWSDiscovery, payload: []byte(wsdTestProbe("", ""))},
			"NetBIOS":                  {target: groupBroadcast, port: NetBIOSNameServicePort, payload: nameQuery("*")},
			"NetBIOS, all networks":    {target: groupLimited, port: NetBIOSNameServicePort, payload: nameQuery("*")},
			"mDNS to another group":    {target: groupNone, port: MDNSPort, payload: browse, silent: true},
			"mDNS to the broadcast":    {target: groupBroadcast, port: MDNSPort, payload: browse, silent: true},
			"another subnet":           {"10.51.209.255", NetBIOSNameServicePort, nameQuery("*"), true},
			"SNMP to the broadcast":    {target: groupBroadcast, port: UDPPortSNMP, payload: []byte{0x30}, silent: true},
			"unknown port, multicast":  {target: groupMDNS, port: 9, payload: []byte{1}, silent: true},
			"unknown port, broadcast":  {target: groupBroadcast, port: 9, payload: []byte{1}, silent: true},
			"unknown port, everywhere": {target: groupLimited, port: 9, payload: []byte{1}, silent: true},
		} {
			t.Run(name+"/"+query, func(t *testing.T) {
				want := session.want
				if test.silent {
					want = nil
				}
				if got := answerers(
					askGroup(t, session.stack(), test.target, 40000, test.port, test.payload),
				); !slices.Equal(
					got,
					want,
				) {
					t.Errorf("answers from %v, want %v", got, want)
				}
			})
		}
	}
}

// A device that is down on the asking host's link is not found there.
func TestGroupQueryPassesADeviceThatIsDown(t *testing.T) {
	device := groupDevice(1)
	giveGroupServices(&device)
	device.Interfaces = []config.Interface{{Name: "eth0", Address: "10.51.210.1/24", AdminStatus: "down"}}
	if got := askGroup(t, groupStack(device), groupMDNS, MDNSPort, MDNSPort,
		mdnsQuery(layers.DNSTypeA, layers.DNSClassIN, "dev-1.local")); len(got) != 0 {
		t.Errorf("answers from %v", answerers(got))
	}
}

func TestBroadcastAddressFollowsTheMask(t *testing.T) {
	for prefix, want := range map[string]string{
		"10.51.210.1/24": "10.51.210.255", "10.51.210.1/20": "10.51.223.255", "10.51.210.1/30": "10.51.210.3",
		"10.51.210.1/31": "invalid IP", "10.51.210.1/32": "10.51.210.255",
	} {
		if got := broadcastAddress(netip.MustParsePrefix(prefix)).String(); got != want {
			t.Errorf("%s: %s, want %s", prefix, got, want)
		}
	}
}

// Unique names have one owner and groups have many; each answers with the
// address it has on the asking host's link.
func TestNetBIOSBroadcastNameQuery(t *testing.T) {
	one, two := groupDevice(1), groupDevice(2)
	for _, device := range []*config.Device{&one, &two} {
		giveGroupServices(device)
		device.NetBIOSConfig.Names = []config.NetBIOSName{{Name: "WARD", Group: true}}
	}
	stack := groupStack(one, two)
	for name, want := range map[string][]string{
		"dev-2": {"10.51.210.2"}, "ward": {"10.51.210.1", "10.51.210.2"}, "nobody": nil,
	} {
		replies := askGroup(t, stack, groupBroadcast, 40000, NetBIOSNameServicePort, nameQuery(name))
		if got := answerers(replies); !slices.Equal(got, want) {
			t.Errorf("%s: answers from %v, want %v", name, got, want)
		}
		for _, reply := range replies {
			if !bytes.HasSuffix(reply.udp.Payload, reply.ip.SrcIP.To4()) || reply.udp.DstPort != 40000 {
				t.Errorf("%s: %s answered %x to port %d", name, reply.ip.SrcIP, reply.udp.Payload, reply.udp.DstPort)
			}
		}
	}
}

func mdnsMessage(t *testing.T, reply groupReply) *layers.DNS {
	t.Helper()
	var message layers.DNS
	if err := message.DecodeFromBytes(reply.udp.Payload, gopacket.NilDecodeFeedback); err != nil {
		t.Fatal(err)
	}
	return &message
}

func recordText(records []layers.DNSResourceRecord) string {
	var lines []string
	for _, record := range records {
		content := string(record.PTR)
		switch {
		case record.IP != nil:
			content = record.IP.String()
		case record.SRV.Port != 0:
			content = fmt.Sprintf("%s:%d", record.SRV.Name, record.SRV.Port)
		case len(record.TXTs) > 0:
			content = string(record.TXTs[0])
		}
		lines = append(
			lines,
			fmt.Sprintf("%s %s %d %x %s", record.Name, record.Type, record.TTL, uint16(record.Class), content),
		)
	}
	return strings.Join(lines, "\n")
}

// A full responder is answered through the group, any other resolver directly
// (RFC 6762 sections 5.4, 6 and 6.7).
func TestMDNSAnswersInTheFormTheAskerUnderstands(t *testing.T) {
	const (
		pointer = "_ipp._tcp.local PTR 120 1 dev-1._ipp._tcp.local"
		details = "dev-1._ipp._tcp.local SRV 120 8001 dev-1.local:631\n" +
			"dev-1._ipp._tcp.local TXT 120 8001 rp=ipp/print\ndev-1.local A 120 8001 10.51.210.1"
	)
	for name, test := range map[string]struct {
		source            uint16
		kind              layers.DNSType
		class             layers.DNSClass
		question          string
		target            string
		answers, supplies string
	}{
		"browse": {MDNSPort, layers.DNSTypePTR, 1, "_ipp._tcp.local", groupMDNS, pointer, details},
		"browse, answer to me": {
			MDNSPort, layers.DNSTypePTR, 0x8001, "_ipp._tcp.local", "10.51.210.200", pointer, details,
		},
		"browse, plain resolver": {
			40000, layers.DNSTypePTR, 1, "_ipp._tcp.local", "10.51.210.200",
			strings.ReplaceAll(pointer, "120", "10"),
			strings.ReplaceAll(strings.ReplaceAll(details, "120", "10"), "8001", "1"),
		},
		"service types": {
			MDNSPort, layers.DNSTypePTR, 1, serviceEnumerationName, groupMDNS,
			"_services._dns-sd._udp.local PTR 120 1 _ipp._tcp.local", "",
		},
		"host": {MDNSPort, layers.DNSTypeA, 1, "DEV-1.local", groupMDNS, "dev-1.local A 120 8001 10.51.210.1", ""},
		"instance": {
			MDNSPort, layers.DNSTypeSRV, 1, "dev-1._ipp._tcp.local", groupMDNS,
			"dev-1._ipp._tcp.local SRV 120 8001 dev-1.local:631", "dev-1.local A 120 8001 10.51.210.1",
		},
	} {
		t.Run(name, func(t *testing.T) {
			device := groupDevice(1)
			giveGroupServices(&device)
			replies := askGroup(t, groupStack(device), groupMDNS, test.source, MDNSPort,
				mdnsQuery(test.kind, test.class, test.question))
			if len(replies) != 1 {
				t.Fatalf("%d answers", len(replies))
			}
			reply, message := replies[0], mdnsMessage(t, replies[0])
			toGroup := bytes.Equal(reply.ethernet.DstMAC, []byte{1, 0, 0x5e, 0, 0, 0xfb})
			if reply.ip.DstIP.String() != test.target || toGroup != (test.target == groupMDNS) ||
				uint16(reply.udp.DstPort) != test.source || reply.udp.SrcPort != MDNSPort || reply.ip.TTL != 255 {
				t.Errorf(
					"sent to %s %s:%d with TTL %d",
					reply.ethernet.DstMAC,
					reply.ip.DstIP,
					reply.udp.DstPort,
					reply.ip.TTL,
				)
			}
			if legacy := test.source != MDNSPort; legacy != (message.ID == 7) ||
				legacy != (len(message.Questions) == 1) {
				t.Errorf("identifier %d with %d questions", message.ID, len(message.Questions))
			}
			if got := recordText(message.Answers); got != test.answers {
				t.Errorf("answers\n%s\nwant\n%s", got, test.answers)
			}
			if got := recordText(message.Additionals); got != test.supplies {
				t.Errorf("additional\n%s\nwant\n%s", got, test.supplies)
			}
		})
	}
}

// The group is not told what it heard within the last second, nor what the
// asking host says it knows (RFC 6762 sections 6 and 7.1).
func TestMDNSDoesNotRepeatItself(t *testing.T) {
	device := groupDevice(1)
	giveGroupServices(&device)
	query := mdnsQuery(layers.DNSTypePTR, layers.DNSClassIN, "_ipp._tcp.local")
	stack := groupStack(device)
	if first, second := askGroup(t, stack, groupMDNS, MDNSPort, MDNSPort, query),
		askGroup(t, stack, groupMDNS, MDNSPort, MDNSPort, query); len(first) != 1 || len(second) != 0 {
		t.Errorf("%d answers, then %d", len(first), len(second))
	}
	if direct := askGroup(t, stack, groupMDNS, 40000, MDNSPort, query); len(direct) != 1 {
		t.Errorf("%d answers for a host that did not hear the group", len(direct))
	}

	for ttl, want := range map[uint32]int{60: 0, 59: 1} {
		known := &layers.DNS{
			Questions: []layers.DNSQuestion{{Name: []byte("_ipp._tcp.local"), Type: layers.DNSTypePTR, Class: 1}},
			Answers:   []layers.DNSResourceRecord{mdnsPointer("_ipp._tcp.local", "dev-1._ipp._tcp.local", ttl)},
		}
		buffer := gopacket.NewSerializeBuffer()
		if err := known.SerializeTo(buffer, gopacket.SerializeOptions{FixLengths: true}); err != nil {
			t.Fatal(err)
		}
		if got := askGroup(t, groupStack(device), groupMDNS, MDNSPort, MDNSPort, buffer.Bytes()); len(got) != want {
			t.Errorf("known for %d s more: %d answers, want %d", ttl, len(got), want)
		}
	}
}

func TestMDNSIgnoresAnswersAndStrangers(t *testing.T) {
	device := groupDevice(1)
	giveGroupServices(&device)
	response := mdnsQuery(layers.DNSTypeA, layers.DNSClassIN, "dev-1.local")
	response[2] |= 0x80
	for name, payload := range map[string][]byte{
		"another responder's answer": response, "a name it does not own": mdnsQuery(layers.DNSTypeA, 1, "else.local"),
		"no message": {1, 2, 3},
	} {
		if got := askGroup(t, groupStack(device), groupMDNS, MDNSPort, MDNSPort, payload); len(got) != 0 {
			t.Errorf("%s got %d answers", name, len(got))
		}
	}
}

// Many devices that offer the same service do not answer in the same moment.
func TestSharedAnswersAreSpread(t *testing.T) {
	var devices []config.Device
	for index := range 50 {
		device := groupDevice(index + 1)
		giveGroupServices(&device)
		devices = append(devices, device)
	}
	stack := groupStack(devices...)
	// Marked as draining, the queue starts no release, so the answers stay in it.
	handler := stack.udpHandler
	handler.replies.draining = true
	started := time.Now()
	stack.decodePacket(groupFrame(t, groupMDNS, MDNSPort, MDNSPort,
		mdnsQuery(layers.DNSTypePTR, layers.DNSClassIN, "_ipp._tcp.local")))
	waiting := handler.replies.items
	if len(waiting) != 50 || len(stack.sendQueue) != 0 {
		t.Fatalf("%d answers wait and %d are sent, want 50 and 0", len(waiting), len(stack.sendQueue))
	}
	first, last := waiting[0].at.Sub(started), waiting[len(waiting)-1].at.Sub(started)
	if first < mdnsMinDelay || last < mdnsMinDelay*3 {
		t.Errorf("answers are due between %s and %s after the query", first, last)
	}
	handler.proxyWG.Add(1)
	handler.releaseReplies()
	if len(stack.sendQueue) != 50 {
		t.Errorf("%d answers sent, want 50", len(stack.sendQueue))
	}
}

// BenchmarkGroupTraffic is what a frame costs a session of 300 devices: one
// nobody serves, one 300 devices serve but cannot answer, and one for a single
// device as the measure.
func BenchmarkGroupTraffic(b *testing.B) {
	var devices []config.Device
	for index := range 300 {
		device := groupDevice(index)
		device.IPAddresses = []net.IP{net.IPv4(10, 51, byte(208+index>>8), byte(index))}
		giveGroupServices(&device)
		devices = append(devices, device)
	}
	stack := groupStack(devices...)
	stranger := mdnsQuery(layers.DNSTypeA, layers.DNSClassIN, "else.local")
	for name, frame := range map[string]*Packet{
		"UnknownGroup":     groupFrame(b, groupNone, 5000, 5000, make([]byte, 200)),
		"UnknownBroadcast": groupFrame(b, groupBroadcast, 5000, 5000, make([]byte, 200)),
		"ServedNoMatch":    groupFrame(b, groupMDNS, MDNSPort, MDNSPort, stranger),
		"OneDevice":        groupFrame(b, "10.51.208.9", 5000, MDNSPort, stranger),
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				packet := *frame
				stack.decodePacket(&packet)
			}
		})
	}
}
