package protocols

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// numbered gives an unfragmented frame another IP identification.
func numbered(t *testing.T, frame []byte, id int) []byte {
	t.Helper()
	packet := decoded(frame)
	ethernet, _ := packet.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	ip, _ := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	ip.Id = binary.BigEndian.Uint16([]byte{byte(id >> 8), byte(id)})
	return serialized(t, ethernet, ip, ip.Payload)
}

// hears handles a frame at once, without a queue that a flood could overflow.
func (s *airSession) hears(frame []byte, onAir bool) {
	pkt := s.parseReceivedPacket(slices.Clone(frame))
	pkt.onAir = onAir
	s.decodePacket(pkt)
}

// side has a client, what it hears, and where its fragments are held.
func (s *airSession) side(onAir bool) (goldenHost, *recordingWire, *fragmentStore) {
	if onAir {
		return airHost(), s.air, s.ipHandler.airFragments
	}
	return wiredHost(), s.wire, s.ipHandler.wireFragments
}

// A flood of datagrams that nobody finishes takes only the room of its side and,
// from one address, only its own. Another client's datagram, begun before, is
// still finished.
func TestAFloodOfFragmentsStaysLimited(t *testing.T) {
	for name, test := range map[string]struct {
		floodOnAir, victimOnAir bool
		sources, limit          int
		finished                bool
	}{
		"wire, one address":               {sources: 1, limit: maxHeldOfOneSender + 1, finished: true},
		"wire, many addresses":            {sources: 100, limit: maxHeldFragments},
		"air, one address":                {floodOnAir: true, victimOnAir: true, sources: 1, limit: maxHeldOfOneSender + 1, finished: true},
		"air, many addresses":             {floodOnAir: true, victimOnAir: true, sources: 100, limit: maxHeldOfOneSender + 1, finished: true},
		"air against the wire":            {floodOnAir: true, sources: 100, limit: maxHeldOfOneSender, finished: true},
		"the wire against a Wi-Fi client": {victimOnAir: true, sources: 100, limit: maxHeldFragments, finished: true},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				s := newAirSession(t, fabric.ModeDirect)
				s.join(t, airClient)
				victim, answers, _ := s.side(test.victimOnAir)
				flooder, _, store := s.side(test.floodOnAir)
				flooder.mac = "02:00:00:00:0f:0d"
				begin, end := fragments(t, victim.ping(goldenRouter, "192.0.2.1"))
				s.hears(begin, test.victimOnAir)
				for n := range 2 * maxHeldFragments {
					host := goldenHost{mac: flooder.mac, lease: fmt.Sprintf("192.0.2.%d", 110+n%test.sources)}
					flood, _ := fragments(t, numbered(t, host.ping(goldenRouter, "192.0.2.1"), n))
					s.hears(flood, test.floodOnAir)
				}
				if got := []int{store.held, store.order.Len(), len(store.datagrams)}; slices.Max(got) > test.limit ||
					slices.Min(got) != slices.Max(got) {
					t.Errorf("fragments, datagrams and keys held: %d, want the same and at most %d", got, test.limit)
				}
				s.hears(end, test.victimOnAir)
				if got := len(s.heard(answers, victim.mac)); (got == 1) != test.finished {
					t.Errorf("the other client's datagram got %d answers", got)
				}
			})
		})
	}
}

// The last fragment of a sender's oldest datagram does not push that one out.
func TestTheOldestDatagramIsFinishedAtTheLimit(t *testing.T) {
	store := newFragmentStore()
	begin := &layers.IPv4{
		Version: 4, IHL: 5, Length: 28, Flags: layers.IPv4MoreFragments,
		Payload: make([]byte, 8),
	}
	for id := range maxHeldOfOneSender {
		if _, _, err := store.add(fragmentKey{vlan: id}, begin, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	end := *begin
	end.Flags, end.FragOffset = 0, 1
	whole, givenUp, err := store.add(fragmentKey{vlan: 0}, &end, time.Now())
	if whole == nil || err != nil || len(givenUp) != 1 {
		t.Errorf("complete %v, %d given up, %v; want it and one other given up", whole != nil, len(givenUp), err)
	}
}

// A datagram may have as many pieces as a sender may have waiting, and no more.
func TestTheMostPiecesOfADatagram(t *testing.T) {
	for pieces, want := range map[int]bool{maxHeldOfOneSender: true, maxHeldOfOneSender + 1: false} {
		store, finished := newFragmentStore(), false
		for n := range pieces {
			fragment := &layers.IPv4{
				Version: 4, IHL: 5, Length: 28, FragOffset: uint16(n),
				Payload: make([]byte, 8),
			}
			if n < pieces-1 {
				fragment.Flags = layers.IPv4MoreFragments
			}
			whole, _, err := store.add(fragmentKey{}, fragment, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			finished = whole != nil
		}
		if finished != want {
			t.Errorf("a datagram in %d pieces: complete is %v, want %v", pieces, finished, want)
		}
	}
}

// On the wire many senders can be behind one router, so its hardware address
// does not make them one.
func TestWhoAFragmentCountsFor(t *testing.T) {
	for name, test := range map[string]struct {
		onAir bool
		want  int
	}{"wire": {want: 3}, "air": {onAir: true, want: 1}} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(t *testing.T) {
				s := newAirSession(t, fabric.ModeDirect)
				s.join(t, airClient)
				client, _, store := s.side(test.onAir)
				for n := range 3 {
					client.lease = fmt.Sprintf("192.0.2.%d", 110+n)
					begin, _ := fragments(t, client.ping(goldenRouter, "192.0.2.1"))
					s.hears(begin, test.onAir)
				}
				if len(store.senders) != test.want || store.held != 3 {
					t.Errorf("%d fragments of %d senders, want 3 of %d", store.held, len(store.senders), test.want)
				}
			})
		})
	}
}

// A sender at its limit gives up its own oldest datagram, whatever older ones
// of others are held. The time for that must not grow with those.
func BenchmarkASenderAtItsLimit(b *testing.B) {
	for _, others := range []int{0, maxHeldFragments - maxHeldOfOneSender - 1} {
		b.Run(fmt.Sprintf("others=%d", others), func(b *testing.B) {
			store := newFragmentStore()
			fragment := &layers.IPv4{
				Version: 4, IHL: 5, Length: 28, Flags: layers.IPv4MoreFragments,
				Payload: make([]byte, 8),
			}
			hold := func(sender byte, id int) {
				key := fragmentKey{sender: fragmentSender{hardware: [SizeOfMac]byte{sender}}, vlan: id}
				if _, _, err := store.add(key, fragment, time.Now()); err != nil {
					b.Fatal(err)
				}
			}
			for n := range others {
				hold(byte(1+n%4), n)
			}
			for n := range maxHeldOfOneSender {
				hold(0, n)
			}
			next := maxHeldOfOneSender
			for b.Loop() {
				hold(0, next)
				next++
			}
			if store.held != others+maxHeldOfOneSender {
				b.Errorf("%d fragments are held", store.held)
			}
		})
	}
}

// While strangers flood from ever new addresses, a client that sends its
// datagram without a pause still gets its answer.
func TestAClientFinishesDuringAFlood(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		hears := func(frame []byte) { s.hears(frame, false) }
		flood := func(from, count int) {
			for n := from; n < from+count; n++ {
				host := goldenHost{mac: goldenClient, lease: fmt.Sprintf("192.0.2.%d", 110+n%100)}
				first, _ := fragments(t, numbered(t, host.ping(goldenRouter, "192.0.2.1"), n))
				hears(first)
			}
		}
		flood(0, maxHeldFragments+10)
		begin, end := fragments(t, wiredHost().ping(goldenRouter, "192.0.2.1"))
		hears(begin)
		flood(maxHeldFragments+10, maxHeldFragments-1)
		hears(end)
		if got := len(s.heard(s.wire, goldenClient)); got != 1 {
			t.Errorf("got %d answers", got)
		}
	})
}

// Nothing is counted for a datagram that is complete, contradicts itself or is
// too old, however many a client sends.
func TestNothingIsHeldOfAFinishedDatagram(t *testing.T) {
	inBubble(t, func(t *testing.T) {
		s := newAirSession(t, fabric.ModeDirect)
		hears := func(frame []byte) { s.hears(frame, false) }
		store := s.ipHandler.wireFragments
		empty := func(when string) {
			t.Helper()
			if store.held != 0 || store.order.Len() != 0 || len(store.datagrams) != 0 || len(store.senders) != 0 {
				t.Fatalf("%s: %d fragments, %d datagrams and %d sources are held",
					when, store.held, store.order.Len(), len(store.senders))
			}
		}
		for n := range maxHeldOfOneSender + 1 {
			begin, end := fragments(t, numbered(t, wiredHost().ping(goldenRouter, "192.0.2.1"), n))
			hears(end)
			hears(begin)
			empty("complete")
		}
		if got := len(s.heard(s.wire, goldenClient)); got != maxHeldOfOneSender+1 {
			t.Errorf("got %d answers", got)
		}

		begin, _ := fragments(t, wiredHost().ping(goldenRouter, "192.0.2.1"))
		overlapping := decoded(begin)
		ethernet, _ := overlapping.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
		ip, _ := overlapping.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
		ip.FragOffset = 1
		hears(begin)
		hears(serialized(t, ethernet, ip, ip.Payload))
		empty("contradicting")

		begin, _ = fragments(t, wiredHost().ping(goldenRouter, "192.0.2.1"))
		hears(begin)
		time.Sleep(fragmentLifetime + time.Second)
		if got := len(store.expire(time.Now())); got != 1 {
			t.Errorf("%d datagrams were too old", got)
		}
		empty("too old")
	})
}
