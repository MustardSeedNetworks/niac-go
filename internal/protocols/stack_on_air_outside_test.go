package protocols

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// outsideScenario passes packets on to real computers in both ways there are.
const outsideScenario = `devices:
  - name: ap-01
    type: ap
    mac: "02:00:00:00:00:03"
    ips: [192.0.2.3]
    interfaces:
      - {name: Dot11Radio0, type: ieee80211}
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: ward, bssid: "00:0c:ce:88:23:c1", band: 2.4GHz, channel: 6, tx_power_dbm: 17}
  - name: site-dns
    mac: "02:00:00:00:00:01"
    ips: [192.0.2.1]
    dns:
      forwarders: [127.0.0.1]
      forward_records:
        - {name: inside.example, ip: 192.0.2.1}
  - name: inner-dns
    mac: "02:00:00:00:00:04"
    ips: [192.0.2.4]
    dns:
      forwarders: [192.0.2.1]
  - name: mapped
    mac: "02:00:00:00:00:05"
    ips: [192.0.2.5]
    map_to_ip: 203.0.113.9
`

const outsidePort = 9999

type outsideSession struct {
	airSession

	dialed atomic.Int32
}

func newOutsideSession(t *testing.T) *outsideSession {
	t.Helper()
	cfg, err := config.LoadYAMLBytes([]byte(outsideScenario))
	if err != nil {
		t.Fatal(err)
	}
	s := &outsideSession{wire: &recordingWire{}, air: &recordingWire{}}
	s.Stack = NewStackWithTransport(s.wire, cfg, logging.NewDebugConfig(0))
	s.udpHandler.dial = func(context.Context, string) (net.Conn, error) {
		s.dialed.Add(1)
		return nil, errors.New("nobody is there")
	}
	s.dnsHandler.upstreamPort = fakeUpstream(t, "203.0.113.80")
	if err = s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	s.RadioOnAir(airAP, airRadio0, s.air.SendPacket)
	s.join(t, airClient)
	return s
}

func asks(t *testing.T, h goldenHost, server, name string) []byte {
	t.Helper()
	buffer := gopacket.NewSerializeBuffer()
	if err := aQuery(name).SerializeTo(buffer, gopacket.SerializeOptions{FixLengths: true}); err != nil {
		t.Fatal(err)
	}
	mac := map[string]string{"192.0.2.1": "02:00:00:00:00:01", "192.0.2.4": "02:00:00:00:00:04"}[server]
	return h.udp(mac, h.lease, server, 64, 40000, 53, buffer.Bytes())
}

func answered(t *testing.T, side *recordingWire, mac string) *layers.DNS {
	t.Helper()
	for deadline := time.Now().Add(2 * dnsUpstreamTimeout); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		for _, frame := range side.heard() {
			packet := gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
			dns, ok := packet.Layer(layers.LayerTypeDNS).(*layers.DNS)
			if ok && net.HardwareAddr(frame[:6]).String() == mac {
				return dns
			}
		}
	}
	t.Fatal("no answer")
	return nil
}

// Whoever is in radio range must not reach a real computer through NIAC.
// Wired clients still do where the scenario says so.
func TestWiFiClientsAreNotPassedOutside(t *testing.T) {
	s := newOutsideSession(t)

	for _, server := range []string{"192.0.2.1", "192.0.2.4"} {
		s.says(asks(t, airHost(), server, "example.org"))
		if got := answered(t, s.air, airClient); got.ResponseCode != layers.DNSResponseCodeServFail || got.AA {
			t.Errorf("%s answered over the air: %v, authoritative %v", server, got.ResponseCode, got.AA)
		}
		s.wire.say(asks(t, wiredHost(), server, "example.org"))
		if got := answered(t, s.wire, goldenClient); len(got.Answers) != 1 {
			t.Errorf("%s answered on the wire: %v", server, got.ResponseCode)
		}
	}
	s.says(asks(t, airHost(), "192.0.2.4", "inside.example"))
	if got := answered(t, s.air, airClient); len(got.Answers) != 1 {
		t.Errorf("a name of the scenario over the air: %v", got.ResponseCode)
	}

	mapped := func(h goldenHost) []byte {
		return h.udp("02:00:00:00:00:05", h.lease, "192.0.2.5", 64, 40000, outsidePort, []byte("hello"))
	}
	s.says(mapped(airHost()))
	s.until(t, "refused", func() bool { return s.GetStats().AirOutsideRefused == 3 })
	s.wire.say(mapped(wiredHost()))
	s.until(t, "passed on for the wire", func() bool { return s.dialed.Load() > 0 })
	if got := s.dialed.Load(); got != 1 {
		t.Errorf("%d datagrams were passed on, want the wired one", got)
	}
}

func (s *outsideSession) until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never %s", what)
		}
	}
}

// A Wi-Fi client cannot finish a datagram that a wired one began, or have a
// wired one finish its own.
func TestFragmentsOfTheTwoSidesStayApart(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.join(t, airClient)
		whole := wiredHost().ping(goldenRouter, "192.0.2.1")
		first, second := fragments(t, whole)
		s.wire.say(first)
		s.heard(s.wire, "")
		s.says(from(airClient, second))
		if got := slices.Concat(s.heard(s.wire, goldenClient), s.heard(s.air, airClient)); len(got) != 0 {
			t.Errorf("a datagram of both was answered: %q", got)
		}
		s.wire.say(second)
		if got := s.heard(s.wire, goldenClient); len(got) != 1 {
			t.Errorf("the wired client's own datagram got %d answers", len(got))
		}
	})
}

func from(mac string, frame []byte) []byte {
	return slices.Concat(frame[:6], goldenMAC(mac), frame[12:])
}

func fragments(t *testing.T, frame []byte) ([]byte, []byte) {
	t.Helper()
	packet := gopacket.NewPacket(frame, layers.LayerTypeEthernet, gopacket.Default)
	ethernet, _ := packet.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	ip, _ := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	const cut = 16
	part := func(flags layers.IPv4Flag, offset uint16, body []byte) []byte {
		piece := *ip
		piece.Flags, piece.FragOffset = flags, offset
		buffer := gopacket.NewSerializeBuffer()
		if err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
			ethernet, &piece, gopacket.Payload(body)); err != nil {
			t.Fatal(err)
		}
		return slices.Clone(buffer.Bytes())
	}
	return part(layers.IPv4MoreFragments, 0, ip.Payload[:cut]), part(0, cut/8, ip.Payload[cut:])
}

func TestACopiedPacketStaysFromTheAir(t *testing.T) {
	if !(&Packet{onAir: true}).Clone().onAir {
		t.Error("the copy counts as from the wire")
	}
}

func TestPassedOutsideNamesTheDevices(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(outsideScenario))
	if err != nil {
		t.Fatal(err)
	}
	// inner-dns asks a server of the scenario, which is named itself.
	if got := strings.Join(PassedOutside(cfg), ", "); got != "site-dns (dns forwarders), mapped (map_to_ip)" {
		t.Errorf("named are %q", got)
	}
}

// Clients that come and go leave the list, so changing addresses do not fill
// it, and those that stay count against its limit.
func TestTheListOfClientsForgetsWhoLeftWiFi(t *testing.T) {
	s := newOutsideSession(t)
	hears := func(mac string) {
		pkt := s.parseReceivedPacket(goldenHost{mac: mac, lease: "192.0.2.101"}.arp("192.0.2.1"))
		pkt.onAir = true
		s.recordObservedClient(pkt)
	}
	address := func(n int) string { return strangerFrame(n).GetSourceMAC().String() }
	for n := range maxObservedClients + 10 {
		s.join(t, address(n))
		hears(address(n))
		if err := s.StationLeft(airAP, address(n), devicestate.EventStationLeft); err != nil {
			t.Fatal(err)
		}
		hears(address(n)) // still on its way when the client left
	}
	if got := len(s.GetObservedClients()); got != 0 {
		t.Errorf("%d clients that left are listed", got)
	}

	s.Stack.air.mu.Lock()
	for n := range maxObservedClients + 10 {
		s.Stack.air.stations[address(n)] = airStation{radio: airRadio{airAP, airRadio0}}
	}
	s.Stack.air.mu.Unlock()
	for n := range maxObservedClients + 10 {
		hears(address(n))
	}
	if got := len(s.GetObservedClients()); got != maxObservedClients {
		t.Errorf("%d clients are listed, want %d", got, maxObservedClients)
	}
	s.RadioOffAir(airAP, airRadio0)
	if got := len(s.GetObservedClients()); got != 0 {
		t.Errorf("%d clients of a radio that is gone are listed", got)
	}
}

func TestARoamingClientKeepsItsEntry(t *testing.T) {
	s := newOutsideSession(t)
	s.says(airHost().arp("192.0.2.1"))
	s.until(t, "listed", func() bool { return len(s.GetObservedClients()) == 1 })
	since := s.GetObservedClients()[0].FirstSeen
	if err := s.StationLeft(airAP, airClient, devicestate.EventStationRoamed); err != nil {
		t.Fatal(err)
	}
	s.join(t, airClient)
	if got := s.GetObservedClients(); len(got) != 1 || !got[0].FirstSeen.Equal(since) {
		t.Errorf("listed are %+v", got)
	}
}
