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
	// maxHeldOfOneSender is how many of them may be from one sender. One that
	// leaves its datagrams unfinished and keeps to its address loses its own
	// ones, and three quarters of the room stay for everybody else. On the wire
	// a sender can write any address into its packets and so take all the room.
	maxHeldOfOneSender = maxHeldFragments / 4
	fragmentLifetime   = time.Minute
)

// fragmentSender is whom a fragment counts for: on the wire its IP address,
// since many senders can be behind one router, and on the air its hardware
// address, since only that one had to join.
type fragmentSender struct {
	address  netip.Addr
	hardware [SizeOfMac]byte
}

type fragmentKey struct {
	sender         fragmentSender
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
	// inAll and inOwn are its places in the two lists of a store.
	inAll, inOwn *list.Element
}

// senderFragments is what one sender has waiting.
type senderFragments struct {
	order *list.List
	held  int
}

// fragmentStore holds what the clients of one side, wire or air, have sent of
// datagrams that are not complete.
type fragmentStore struct {
	datagrams map[fragmentKey]*unfinishedDatagram
	// order, like each sender's own, has the datagram that waits longest for its
	// next fragment first.
	order   *list.List
	held    int
	senders map[fragmentSender]*senderFragments
}

func newFragmentStore() *fragmentStore {
	return &fragmentStore{
		datagrams: make(map[fragmentKey]*unfinishedDatagram), order: list.New(),
		senders: make(map[fragmentSender]*senderFragments),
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
	if datagram := s.datagrams[key]; datagram != nil {
		s.order.MoveToBack(datagram.inAll) // or its last fragment could push it out
		s.senders[key.sender].order.MoveToBack(datagram.inOwn)
	}
	givenUp = append(givenUp, s.makeRoom(key.sender)...)
	datagram := s.datagrams[key]
	if datagram == nil {
		datagram = s.begin(key)
	}
	datagram.last = now
	datagram.held++
	s.held++
	s.senders[key.sender].held++
	whole, err := datagram.parts.DefragIPv4WithTimestamp(fragment, now)
	if whole != nil || err != nil {
		s.drop(datagram)
	}
	return whole, givenUp, err
}

func (s *fragmentStore) begin(key fragmentKey) *unfinishedDatagram {
	own := s.senders[key.sender]
	if own == nil {
		own = &senderFragments{order: list.New()}
		s.senders[key.sender] = own
	}
	datagram := &unfinishedDatagram{key: key, parts: ip4defrag.NewIPv4Defragmenter()}
	datagram.inAll, datagram.inOwn = s.order.PushBack(datagram), own.order.PushBack(datagram)
	s.datagrams[key] = datagram
	return datagram
}

func (s *fragmentStore) expire(now time.Time) []*config.Device {
	var givenUp []*config.Device
	for s.held > 0 && now.Sub(longestWaiting(s.order).last) > fragmentLifetime {
		givenUp = append(givenUp, s.drop(longestWaiting(s.order)))
	}
	return givenUp
}

// makeRoom makes room for one more fragment of a sender.
func (s *fragmentStore) makeRoom(sender fragmentSender) []*config.Device {
	var givenUp []*config.Device
	for own := s.senders[sender]; own != nil && own.held >= maxHeldOfOneSender; {
		givenUp = append(givenUp, s.drop(longestWaiting(own.order)))
	}
	for s.held >= maxHeldFragments {
		givenUp = append(givenUp, s.drop(longestWaiting(s.order)))
	}
	return givenUp
}

func (s *fragmentStore) drop(datagram *unfinishedDatagram) *config.Device {
	s.order.Remove(datagram.inAll)
	delete(s.datagrams, datagram.key)
	s.held -= datagram.held
	own := s.senders[datagram.key.sender]
	own.order.Remove(datagram.inOwn)
	if own.held -= datagram.held; own.held == 0 {
		delete(s.senders, datagram.key.sender)
	}
	return datagram.key.device
}

func longestWaiting(order *list.List) *unfinishedDatagram {
	datagram, _ := order.Front().Value.(*unfinishedDatagram)
	return datagram
}
