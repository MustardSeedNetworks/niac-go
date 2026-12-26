package protocols

import (
	"container/list"
	"net/netip"
	"time"

	"github.com/gopacket/gopacket/ip4defrag"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	// maxHeldFragments is how many fragments of unfinished datagrams the wire
	// may have waiting, and the air as many again. That is some 10 MB at most,
	// and 90 datagrams of the largest size.
	maxHeldFragments = 4096
	// maxHeldOfOneSource is how many of them may be from one address. A sender
	// that leaves its datagrams unfinished loses its own ones, and three
	// quarters of the room stay for everybody else.
	maxHeldOfOneSource = maxHeldFragments / 4
	fragmentLifetime   = time.Minute
)

type fragmentKey struct {
	vlan           int
	device         *config.Device
	source, target netip.Addr
	id             uint16
	protocol       layers.IPProtocol
}

type unfinishedDatagram struct {
	key fragmentKey
	// parts holds this datagram only: a defragmenter for many does not say what
	// it holds, or give up a single one.
	parts *ip4defrag.IPv4Defragmenter
	held  int
	last  time.Time
}

// fragmentStore holds what the clients of one side, wire or air, have sent of
// datagrams that are not complete.
type fragmentStore struct {
	datagrams map[fragmentKey]*list.Element
	// order has the datagram that waits longest for its next fragment first.
	order    *list.List
	held     int
	bySource map[netip.Addr]int
}

func newFragmentStore() *fragmentStore {
	return &fragmentStore{
		datagrams: make(map[fragmentKey]*list.Element), order: list.New(), bySource: make(map[netip.Addr]int),
	}
}

// add takes a fragment and returns the datagram once that is complete. An error
// means that its fragments contradict each other. In both cases nothing of it
// is held any more. The devices are those of the datagrams given up for age or
// for room.
func (s *fragmentStore) add(
	key fragmentKey, fragment *layers.IPv4, now time.Time,
) (*layers.IPv4, []*config.Device, error) {
	givenUp := s.expire(now)
	if element := s.datagrams[key]; element != nil {
		s.order.MoveToBack(element) // or its last fragment could push it out
	}
	givenUp = append(givenUp, s.makeRoom(key.source)...)
	element := s.datagrams[key]
	if element == nil {
		element = s.order.PushBack(&unfinishedDatagram{key: key, parts: ip4defrag.NewIPv4Defragmenter()})
		s.datagrams[key] = element
	}
	datagram := unfinished(element)
	datagram.last = now
	datagram.held++
	s.held++
	s.bySource[key.source]++
	whole, err := datagram.parts.DefragIPv4WithTimestamp(fragment, now)
	if whole != nil || err != nil {
		s.drop(element)
	}
	return whole, givenUp, err
}

func (s *fragmentStore) expire(now time.Time) []*config.Device {
	var givenUp []*config.Device
	for s.held > 0 && now.Sub(unfinished(s.order.Front()).last) > fragmentLifetime {
		givenUp = append(givenUp, s.drop(s.order.Front()))
	}
	return givenUp
}

// makeRoom makes room for one more fragment of a source.
func (s *fragmentStore) makeRoom(source netip.Addr) []*config.Device {
	var givenUp []*config.Device
	for s.bySource[source] >= maxHeldOfOneSource {
		oldest := s.order.Front()
		for unfinished(oldest).key.source != source {
			oldest = oldest.Next()
		}
		givenUp = append(givenUp, s.drop(oldest))
	}
	for s.held >= maxHeldFragments {
		givenUp = append(givenUp, s.drop(s.order.Front()))
	}
	return givenUp
}

func (s *fragmentStore) drop(element *list.Element) *config.Device {
	datagram := unfinished(element)
	s.order.Remove(element)
	delete(s.datagrams, datagram.key)
	s.held -= datagram.held
	source := datagram.key.source
	if s.bySource[source] -= datagram.held; s.bySource[source] == 0 {
		delete(s.bySource, source)
	}
	return datagram.key.device
}

func unfinished(element *list.Element) *unfinishedDatagram {
	datagram, _ := element.Value.(*unfinishedDatagram)
	return datagram
}
