package protocols

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/cryptotest"
	"testing/synctest"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

const (
	airAP     = "ap-01"
	airRadio0 = "Dot11Radio0"
	airClient = "02:00:00:00:00:66"
)

func airHost() goldenHost { return goldenHost{mac: airClient, lease: "192.0.2.101"} }

// airSession is a running stack with one radio, and what each side heard.
type airSession struct {
	*Stack

	wire, air *recordingWire
}

func newAirSession(t *testing.T, mode fabric.AttachmentMode) *airSession {
	t.Helper()
	s := &airSession{wire: &recordingWire{}, air: &recordingWire{}}
	s.Stack = goldenStack(t, s.wire, mode)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	s.RadioOnAir(airAP, airRadio0, s.air.SendPacket)
	return s
}

func (s *airSession) join(t *testing.T, mac string) {
	t.Helper()
	if err := s.StationJoined(airAP, devicestate.Station{MAC: mac, Radio: airRadio0}); err != nil {
		t.Fatal(err)
	}
}

func (s *airSession) says(frame []byte) { s.ReceiveOnAir(airAP, airRadio0, frame) }

// heard waits for the answers and returns those to mac, or to everybody.
func (s *airSession) heard(side *recordingWire, mac string) []string {
	time.Sleep(20 * time.Millisecond)
	synctest.Wait()
	return framesTo(side.heard(), mac)
}

func framesTo(frames [][]byte, mac string) []string {
	var found []string
	for _, frame := range frames {
		if net.HardwareAddr(frame[:6]).String() == mac {
			found = append(found, hex.EncodeToString(frame))
		}
	}
	return found
}

func inBubble(t *testing.T, test func(t *testing.T)) {
	t.Helper()
	cryptotest.SetGlobalRandom(t, 1)
	synctest.Test(t, test)
}

// TestWiredAnswersStayTheSameBesideWiFi repeats the recorded conversation with
// a radio on the air and a client there that says the same a moment later. What
// the DHCP server answers it is for everybody, so that is on the wire too, as in
// any network; those frames carry its address and are left out.
func TestWiredAnswersStayTheSameBesideWiFi(t *testing.T) {
	for _, mode := range []fabric.AttachmentMode{fabric.ModeDirect, fabric.ModeAccess, fabric.ModeTrunk} {
		t.Run(string(mode), func(t *testing.T) {
			var got string
			answers := 0
			inBubble(t, func(t *testing.T) {
				s := newAirSession(t, mode)
				s.join(t, airClient)
				conversation := airHost().conversation()
				got = playGolden(s.wire, mode, func(step int) {
					time.Sleep(10 * time.Millisecond)
					if frame := conversation[step].frame; frame != nil {
						s.says(frame)
					}
				}, func(frame []byte) bool {
					theirs := bytes.Contains(frame, goldenMAC(airClient))
					if theirs && !bytes.Equal(frame[:6], layers.EthernetBroadcast) {
						t.Errorf("the wire got what is for the Wi-Fi client alone: %x", frame)
					}
					return !theirs
				})
				answers = len(framesTo(s.air.heard(), airClient))
			})
			if answers < 10 {
				t.Errorf("the Wi-Fi client got %d answers, so this proves little", answers)
			}
			compareGolden(t, string(mode), got)
		})
	}
}

func TestEachSideGetsItsOwnAnswers(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeTrunk)
		s.join(t, airClient)

		s.says(airHost().arp("192.0.2.1"))
		onAir := s.heard(s.air, airClient)
		if len(onAir) != 1 || strings.Contains(onAir[0], "810000c8") {
			t.Errorf("over the air came %q, want one answer without the wire's tag", onAir)
		}
		if got := s.heard(s.wire, airClient); len(got) != 0 {
			t.Errorf("the wire got the Wi-Fi client's answer: %q", got)
		}

		s.wire.say(insertDot1Q(wiredHost().arp("192.0.2.1"), 200))
		if got := s.heard(s.wire, goldenClient); len(got) != 1 {
			t.Errorf("on the wire came %q, want one answer", got)
		}
		if got := s.heard(s.air, goldenClient); len(got) != 0 {
			t.Errorf("the air got the wired client's answer: %q", got)
		}
	})
}

// Nothing a real client sends comes out again, on its own side or the other.
func TestRealClientsNeverReachEachOther(t *testing.T) {
	const second = "02:00:00:00:00:67"
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.join(t, airClient)
		s.join(t, second)
		s.wire.say(wiredHost().arp("192.0.2.1"))
		s.says(goldenHost{mac: second, lease: "192.0.2.102"}.arp("192.0.2.1"))
		s.heard(s.wire, "")
		s.heard(s.air, "")
		for _, to := range []string{goldenClient, second, "ff:ff:ff:ff:ff:ff", "01:00:5e:00:00:fb"} {
			for _, sender := range []goldenHost{wiredHost(), airHost()} {
				frame := sender.ping(to, "192.0.2.102")
				if sender.mac == goldenClient {
					s.wire.say(frame)
				} else {
					s.says(frame)
				}
				time.Sleep(20 * time.Millisecond)
				synctest.Wait()
				for _, out := range slices.Concat(s.wire.heard(), s.air.heard()) {
					if bytes.Contains(out, []byte("wired golden ping")) {
						t.Errorf("a frame from %s to %s came out again: %x", sender.mac, to, out)
					}
				}
			}
		}
	})
}

func TestAnnouncementsStayOnTheWire(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.join(t, airClient)
		time.Sleep(time.Minute)
		synctest.Wait()
		wired := s.wire.heard()
		for _, group := range []string{LLDPMulticastMAC, STPMulticastMAC} {
			if len(framesTo(wired, strings.ToLower(group))) == 0 {
				t.Errorf("nothing for %s on the wire, so this proves nothing", group)
			}
		}
		for _, frame := range s.air.heard() {
			if isLinkControlDestination(frame[:6]) {
				t.Errorf("an access point passed on %x", frame)
			}
		}
	})
}

func TestWhatTheAirMayNotSend(t *testing.T) {
	lldp := airHost().frame(LLDPMulticastMAC, layers.EthernetTypeLinkLayerDiscovery,
		gopacket.Payload("\x02\x07\x04\x02\x00\x00\x00\x00\x66\x04\x02\x05a\x06\x02\x00\x78\x00\x00"))
	for name, frame := range map[string][]byte{
		"from a stranger":        goldenHost{mac: "02:00:00:00:00:77", lease: "192.0.2.102"}.arp("192.0.2.1"),
		"with a tag":             insertDot1Q(airHost().arp("192.0.2.1"), 200),
		"a switch's own message": lldp,
		"cut short":              goldenMAC(airClient),
		"nothing":                nil,
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				s := newAirSession(t, fabric.ModeTrunk)
				s.join(t, airClient)
				s.says(frame)
				if got := s.heard(s.air, airClient); len(got) != 0 {
					t.Errorf("answered: %q", got)
				}
				if clients, neighbors := s.GetObservedClients(), s.GetNeighbors(); len(clients)+len(neighbors) != 0 {
					t.Errorf("listed: %+v %+v", clients, neighbors)
				}
			})
		})
	}
}

// at is where the session lists a client.
func (s *airSession) at(mac string) string {
	for _, client := range s.GetObservedClients() {
		if client.MAC == mac {
			return client.Device + " " + client.Interface
		}
	}
	return "nowhere"
}

// The side a client was last heard on is where it is answered, and it takes a
// switch port only while it is on a cable.
func TestAClientMovesBetweenCableAndWiFi(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.join(t, airClient)
		ask := airHost().arp("192.0.2.1")
		for _, step := range []struct {
			name, listed string
			side         *recordingWire
			ports        int
		}{
			{"on Wi-Fi", airAP + " " + airRadio0, s.air, 0},
			{"on the cable", "sw-01 Gi1/0/1", s.wire, 1},
			{"back on Wi-Fi", airAP + " " + airRadio0, s.air, 1},
		} {
			s.air.heard()
			if step.side == s.air {
				s.says(ask)
			} else {
				s.wire.say(ask)
			}
			if got, listed := s.heard(step.side, airClient), s.at(airClient); len(got) != 1 || listed != step.listed {
				t.Errorf("%s: %d answers, listed at %s", step.name, len(got), listed)
			}
			if ports := s.fabric.placement.assigned; len(ports) != step.ports {
				t.Errorf("%s: switch ports taken: %v", step.name, ports)
			}
		}

		if err := s.StationLeft(airAP, airClient, devicestate.EventStationLeft); err != nil {
			t.Fatal(err)
		}
		s.air.heard()
		s.says(ask) // one that was still on the way
		if got := s.heard(s.air, airClient); len(got) != 0 {
			t.Errorf("a client that left was answered: %q", got)
		}
	})
}

func TestARadioThatIsGone(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.join(t, airClient)
		s.RadioOffAir(airAP, airRadio0)
		s.says(airHost().arp("192.0.2.1"))
		if got := s.heard(s.air, airClient); len(got) != 0 {
			t.Errorf("answered over a radio that is gone: %q", got)
		}
		s.wire.say(wiredHost().arp("192.0.2.1"))
		if got := s.heard(s.wire, goldenClient); len(got) != 1 {
			t.Errorf("the wired side stopped answering: %q", got)
		}
	})
}

// A client can join in the moment its radio goes. A frame for it goes nowhere
// then, so it does not count as sent.
func TestAFrameForNoRadioIsNotSent(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.RadioOffAir(airAP, airRadio0)
		s.join(t, airClient)
		client, err := net.ParseMAC(airClient)
		if err != nil {
			t.Fatal(err)
		}
		frame := slices.Concat(client, make([]byte, 60))
		if s.transmit(&Packet{Buffer: frame, Length: len(frame)}) {
			t.Error("it counts as sent")
		}
	})
}

// A radio that fails to send says nothing about the wire.
func TestAFailingRadioLeavesTheWireHealthy(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		s.RadioOnAir(airAP, airRadio0, func([]byte) error { return errors.New("no room") })
		s.join(t, airClient)
		for range 50 {
			s.says(airHost().arp("192.0.2.1"))
		}
		s.wire.say(wiredHost().arp("192.0.2.1"))
		if got := s.heard(s.wire, goldenClient); len(got) != 1 {
			t.Errorf("the wired client got %q", got)
		}
		time.Sleep(time.Minute)
		if failure := s.TransportFailure(); failure != "" {
			t.Errorf("the wire is called failed: %s", failure)
		}
	})
}

// A wired frame waits for one frame from the air at most.
func TestTheWireGoesFirst(t *testing.T) {
	stack := goldenStack(t, &recordingWire{}, fabric.ModeDirect)
	stack.RadioOnAir(airAP, airRadio0, func([]byte) error { return nil })
	if err := stack.StationJoined(airAP, devicestate.Station{MAC: airClient, Radio: airRadio0}); err != nil {
		t.Fatal(err)
	}
	for range 2 * airQueueSize {
		stack.ReceiveOnAir(airAP, airRadio0, airHost().arp("192.0.2.1"))
	}
	stack.queuePacket(stack.recvQueue, stack.parseReceivedPacket(wiredHost().arp("192.0.2.1")))
	order := &decodeOrder{}
	stack.AddPacketObserver(order)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err := stack.decodeLoop(ctx); err != nil {
		t.Fatal(err)
	}
	if got := order.sources(); len(got) == 0 || got[0] != goldenClient {
		t.Errorf("first came %v", got[:min(len(got), 3)])
	}
}

func FuzzReceiveOnAir(f *testing.F) {
	for _, step := range airHost().conversation() {
		f.Add(step.frame)
	}
	f.Fuzz(func(t *testing.T, frame []byte) {
		stack := goldenStack(t, &recordingWire{}, fabric.ModeTrunk)
		if err := stack.StationJoined(airAP, devicestate.Station{MAC: airClient, Radio: airRadio0}); err != nil {
			t.Fatal(err)
		}
		if len(frame) >= 12 {
			copy(frame[6:], goldenMAC(airClient))
		}
		stack.ReceiveOnAir(airAP, airRadio0, frame)
		select {
		case pkt := <-stack.air.queue:
			if !pkt.VLANTagged || pkt.VLAN != 200 {
				t.Errorf("a client chose its network: VLAN %d", pkt.VLAN)
			}
			stack.decodePacket(pkt)
			if stack.stats.Errors != 0 {
				t.Errorf("decoding %x failed", frame)
			}
		default:
		}
	})
}

// decodeOrder notes who sent each frame that was decoded.
type decodeOrder struct {
	mu   sync.Mutex
	from []string
}

func (d *decodeOrder) OnPacket(_ string, pkt *Packet) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.from = append(d.from, pkt.GetSourceMAC().String())
}

func (d *decodeOrder) sources() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.from)
}
