package protocols

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/cryptotest"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// recordingWire is a cable on which the test speaks and notes what it hears.
type recordingWire struct {
	mu      sync.Mutex
	waiting [][]byte
	sent    [][]byte
}

func (w *recordingWire) ReadPacket(buffer []byte) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.waiting) == 0 {
		w.mu.Unlock()
		time.Sleep(time.Millisecond)
		w.mu.Lock()
		return nil, nil
	}
	frame := w.waiting[0]
	w.waiting = w.waiting[1:]
	return buffer[:copy(buffer, frame)], nil
}

func (w *recordingWire) SendPacket(frame []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, bytes.Clone(frame))
	return nil
}

func (w *recordingWire) SetFilter(string) error { return nil }
func (w *recordingWire) Filter() string         { return "" }

func (w *recordingWire) say(frame []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.waiting = append(w.waiting, frame)
}

func (w *recordingWire) heard() [][]byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	heard := w.sent
	w.sent = nil
	return heard
}

const (
	goldenRouter = "02:00:00:00:00:01"
	goldenClient = "02:00:00:00:00:55"
	goldenLease  = "192.0.2.100"
	goldenServer = "198.51.100.10"
)

func goldenMAC(address string) net.HardwareAddr {
	mac, err := net.ParseMAC(address)
	if err != nil {
		panic(err)
	}
	return mac
}

// goldenHost is a real client: the wired one, or another beside it.
type goldenHost struct{ mac, lease string }

func wiredHost() goldenHost { return goldenHost{mac: goldenClient, lease: goldenLease} }

func (h goldenHost) frame(to string, kind layers.EthernetType, parts ...gopacket.SerializableLayer) []byte {
	buffer := gopacket.NewSerializeBuffer()
	ethernet := &layers.Ethernet{SrcMAC: goldenMAC(h.mac), DstMAC: goldenMAC(to), EthernetType: kind}
	if err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		append([]gopacket.SerializableLayer{ethernet}, parts...)...); err != nil {
		panic(err)
	}
	return bytes.Clone(buffer.Bytes())
}

func (h goldenHost) udp(to, source, target string, ttl uint8, from, port uint16, payload []byte) []byte {
	ip := &layers.IPv4{
		Version: 4, TTL: ttl, Id: 7, Protocol: layers.IPProtocolUDP,
		SrcIP: net.ParseIP(source).To4(), DstIP: net.ParseIP(target).To4(),
	}
	udp := &layers.UDP{SrcPort: layers.UDPPort(from), DstPort: layers.UDPPort(port)}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		panic(err)
	}
	return h.frame(to, layers.EthernetTypeIPv4, ip, udp, gopacket.Payload(payload))
}

func (h goldenHost) dhcp(kind layers.DHCPMsgType, options ...layers.DHCPOption) []byte {
	message := &layers.DHCPv4{
		Operation:    layers.DHCPOpRequest,
		HardwareType: layers.LinkTypeEthernet,
		HardwareLen:  6,
		Xid:          0x1234,
		ClientIP:     net.IPv4zero,
		YourClientIP: net.IPv4zero,
		NextServerIP: net.IPv4zero,
		RelayAgentIP: net.IPv4zero,
		ClientHWAddr: goldenMAC(h.mac),
		Options: append(
			layers.DHCPOptions{layers.NewDHCPOption(layers.DHCPOptMessageType, []byte{byte(kind)})},
			options...),
	}
	buffer := gopacket.NewSerializeBuffer()
	if err := message.SerializeTo(buffer, gopacket.SerializeOptions{FixLengths: true}); err != nil {
		panic(err)
	}
	return h.udp("ff:ff:ff:ff:ff:ff", "0.0.0.0", "255.255.255.255", 64, 68, 67, buffer.Bytes())
}

func (h goldenHost) ping(to, target string) []byte {
	return h.frame(to, layers.EthernetTypeIPv4,
		&layers.IPv4{
			Version: 4, TTL: 64, Id: 7, Protocol: layers.IPProtocolICMPv4,
			SrcIP: net.ParseIP(h.lease).To4(), DstIP: net.ParseIP(target).To4(),
		},
		&layers.ICMPv4{TypeCode: layers.CreateICMPv4TypeCode(layers.ICMPv4TypeEchoRequest, 0), Id: 9, Seq: 1},
		gopacket.Payload("wired golden ping"))
}

func (h goldenHost) arp(target string) []byte {
	return h.frame("ff:ff:ff:ff:ff:ff", layers.EthernetTypeARP, &layers.ARP{
		AddrType: layers.LinkTypeEthernet, Protocol: layers.EthernetTypeIPv4, HwAddressSize: 6, ProtAddressSize: 4,
		Operation: layers.ARPRequest, SourceHwAddress: goldenMAC(h.mac),
		SourceProtAddress: net.ParseIP(h.lease).To4(), DstHwAddress: make([]byte, 6),
		DstProtAddress: net.ParseIP(target).To4(),
	})
}

func (h goldenHost) dns(name string) []byte {
	buffer := gopacket.NewSerializeBuffer()
	query := &layers.DNS{ID: 0x4321, RD: true, Questions: []layers.DNSQuestion{
		{Name: []byte(name), Type: layers.DNSTypeA, Class: layers.DNSClassIN},
	}}
	if err := query.SerializeTo(buffer, gopacket.SerializeOptions{FixLengths: true}); err != nil {
		panic(err)
	}
	return h.udp(goldenRouter, h.lease, goldenServer, 64, 40000, 53, buffer.Bytes())
}

func (h goldenHost) getNext(id uint32, oid string) []byte {
	packet := gosnmp.SnmpPacket{
		Version: gosnmp.Version2c, Community: "public", PDUType: gosnmp.GetNextRequest, RequestID: id,
		Variables: []gosnmp.SnmpPDU{{Name: oid, Type: gosnmp.Null}},
	}
	payload, err := packet.MarshalMsg()
	if err != nil {
		panic(err)
	}
	return h.udp(goldenRouter, h.lease, "192.0.2.1", 64, 40001, 161, payload)
}

type goldenStep struct {
	name  string
	frame []byte
	wait  time.Duration
}

// goldenConversation is a wired client from the plug to a minute of listening.
func (h goldenHost) conversation() []goldenStep {
	const answer = 200 * time.Millisecond
	lease := []layers.DHCPOption{
		layers.NewDHCPOption(layers.DHCPOptRequestIP, net.ParseIP(h.lease).To4()),
		layers.NewDHCPOption(layers.DHCPOptServerID, net.ParseIP("192.0.2.1").To4()),
	}
	steps := []goldenStep{
		{"plugged in", nil, answer},
		{"dhcp discover", h.dhcp(layers.DHCPMsgTypeDiscover), answer},
		{"dhcp request", h.dhcp(layers.DHCPMsgTypeRequest, lease...), answer},
		{"arp router", h.arp("192.0.2.1"), answer},
		{"arp access point", h.arp("192.0.2.3"), answer},
		{"arp nobody", h.arp("192.0.2.77"), answer},
		{"ping router", h.ping(goldenRouter, "192.0.2.1"), answer},
		{"ping server", h.ping(goldenRouter, goldenServer), answer},
		{"dns", h.dns("srv-01.ward.example"), answer},
		{"dns unknown", h.dns("nobody.ward.example"), answer},
		{
			"traceroute hop 1",
			h.udp(goldenRouter, h.lease, goldenServer, 1, 40002, 33434, []byte("hop")),
			answer,
		},
		{
			"traceroute hop 2",
			h.udp(goldenRouter, h.lease, goldenServer, 2, 40002, 33435, []byte("hop")),
			answer,
		},
	}
	for index, oid := range []string{
		".1.3.6.1.2.1.1", ".1.3.6.1.2.1.1.1.0", ".1.3.6.1.2.1.1.4.0", ".1.3.6.1.2.1.2.1", ".1.3.6.1.2.1.2.2.1.2.1",
		".1.3.6.1.2.1.4.22.1.2",
	} {
		steps = append(steps, goldenStep{"snmp getnext " + oid, h.getNext(uint32(index)+1, oid), answer})
	}
	return append(steps, goldenStep{"listen for a minute", nil, time.Minute})
}

func goldenStack(t *testing.T, transport PacketTransport, mode fabric.AttachmentMode) *Stack {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "wired", "scenario.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadYAMLBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	binding := fabric.Binding{Attachment: "tester", Interface: "wire-under-test", Mode: mode, PolicyApproved: true}
	if mode != fabric.ModeDirect {
		binding.AccessVLAN = 200
	}
	report := fabric.Compile(cfg, binding)
	if !report.Safe {
		t.Fatalf("Compile() diagnostics = %+v", report.Diagnostics)
	}
	stack := NewStackWithTransport(transport, cfg, logging.NewDebugConfig(0))
	stack.ConfigureFabric(&report.Topology)
	return stack
}

// playGolden has the conversation on the wire and writes down every frame the
// stack sends there, in order. Announcements that fall on the same instant
// have no order of their own, so those are sorted.
// Meanwhile is called right after the wired client spoke. Frames that ours says
// are somebody else's are left out.
func playGolden(
	wire *recordingWire, mode fabric.AttachmentMode, meanwhile func(step int), ours func(frame []byte) bool,
) string {
	var record strings.Builder
	// Off the grid of the stack's own timers, so none falls on a boundary.
	time.Sleep(7 * time.Millisecond)
	for index, step := range wiredHost().conversation() {
		fmt.Fprintf(&record, "> %s\n", step.name)
		if frame := step.frame; frame != nil {
			if mode == fabric.ModeTrunk {
				frame = insertDot1Q(frame, 200)
			}
			wire.say(frame)
		}
		meanwhile(index)
		for start := time.Now(); time.Since(start) < step.wait; {
			time.Sleep(answerSlice)
			synctest.Wait()
			record.WriteString(writtenDown(wire.heard(), ours, step.frame == nil))
		}
	}
	return record.String()
}

func writtenDown(heard [][]byte, ours func(frame []byte) bool, sorted bool) string {
	lines := make([]string, 0, len(heard))
	for _, frame := range heard {
		if ours(frame) {
			lines = append(lines, "< "+hex.EncodeToString(frame)+"\n")
		}
	}
	if sorted {
		slices.Sort(lines)
	}
	return strings.Join(lines, "")
}

const answerSlice = 50 * time.Millisecond

// TestWiredAnswersStayTheSame holds every frame a wired client is sent against
// a recording, in each way a session can be attached. A change that means to
// alter one of them records anew with NIAC_RECORD_WIRED=1 and shows the
// difference in its review.
func TestWiredAnswersStayTheSame(t *testing.T) {
	for _, mode := range []fabric.AttachmentMode{fabric.ModeDirect, fabric.ModeAccess, fabric.ModeTrunk} {
		t.Run(string(mode), func(t *testing.T) {
			cryptotest.SetGlobalRandom(t, 1)
			var got string
			synctest.Test(t, func(t *testing.T) {
				wire := &recordingWire{}
				stack := goldenStack(t, wire, mode)
				if err := stack.Start(); err != nil {
					t.Fatal(err)
				}
				defer stack.Stop()
				got = playGolden(wire, mode, func(int) {}, func([]byte) bool { return true })
			})
			compareGolden(t, string(mode), got)
		})
	}
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "wired", name+".txt")
	if os.Getenv("NIAC_RECORD_WIRED") != "" {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	recorded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	wanted, lines := strings.Split(string(recorded), "\n"), strings.Split(got, "\n")
	step := ""
	for index := range max(len(wanted), len(lines)) {
		var want, have string
		if index < len(wanted) {
			want = wanted[index]
		}
		if index < len(lines) {
			have = lines[index]
		}
		if want != have {
			t.Fatalf("line %d, after %q:\nrecorded %s\n    sent %s", index+1, step, want, have)
		}
		if strings.HasPrefix(want, ">") {
			step = want
		}
	}
}
