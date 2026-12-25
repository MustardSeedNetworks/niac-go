package protocols

import (
	"errors"
	"net"
	"sync"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// airQueueSize bounds the frames from Wi-Fi clients that wait to be decoded.
const airQueueSize = 1024

// airSide is the second way into the attachment network: the session's radios
// that are on the air, and who is on them. It is empty in a session without.
//
// The two sides are never bridged. A frame of a real client on one side is only
// answered by the simulation, or anyone in radio range could reach the network
// the host is plugged into.
type airSide struct {
	mu     sync.RWMutex
	radios map[airRadio]func(frame []byte) error
	// stations holds the clients that are joined, by MAC address.
	stations map[string]airStation
	// queue is apart from the wired one, which is decoded first: whoever is in
	// range can send as much as the air carries.
	queue chan *Packet
	// refused holds the clients whose first packet to a real computer was
	// logged. It never shrinks, so its size is the most lines there can be.
	refused map[string]bool
}

type airRadio struct{ device, iface string }

type airStation struct {
	radio airRadio
	// onWire is set while the client was last heard on the wire instead, and
	// is answered there.
	onWire bool
}

func newAirSide() *airSide {
	return &airSide{
		radios:   make(map[airRadio]func([]byte) error),
		stations: make(map[string]airStation),
		queue:    make(chan *Packet, airQueueSize),
		refused:  make(map[string]bool),
	}
}

// heard notes a frame from mac and reports whether it is on that radio.
func (a *airSide) heard(mac net.HardwareAddr, radio airRadio) bool {
	key := mac.String()
	a.mu.RLock()
	station, joined := a.stations[key]
	a.mu.RUnlock()
	if !joined || station.radio != radio {
		return false
	}
	if station.onWire {
		a.moved(key, false)
	}
	return true
}

func (a *airSide) heardOnWire(mac net.HardwareAddr) {
	key := mac.String()
	a.mu.RLock()
	station, joined := a.stations[key]
	a.mu.RUnlock()
	if joined && !station.onWire {
		a.moved(key, true)
	}
}

func (a *airSide) moved(mac string, toWire bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if station, joined := a.stations[mac]; joined {
		station.onWire = toWire
		a.stations[mac] = station
	}
}

// at is the radio that reaches mac, if one does.
func (a *airSide) at(mac string) (airRadio, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	station, joined := a.stations[mac]
	return station.radio, joined && !station.onWire
}

// ways says where a frame goes. One for a single client goes where that was
// last heard, and to the wire when it never was. One for a group goes both
// ways, except what a switch port says to its neighbor: no access point passes
// that on.
func (a *airSide) ways(destination net.HardwareAddr) (bool, []func([]byte) error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.radios)+len(a.stations) == 0 || isLinkControlDestination(destination) {
		return true, nil
	}
	if isUnicastMAC(destination) {
		station, joined := a.stations[destination.String()]
		if !joined || station.onWire {
			return true, nil
		}
		if send := a.radios[station.radio]; send != nil {
			return false, []func([]byte) error{send}
		}
		return false, nil
	}
	all := make([]func([]byte) error, 0, len(a.radios))
	for _, send := range a.radios {
		all = append(all, send)
	}
	return true, all
}

// RadioOnAir opens the way to the clients of an access point's radio.
func (s *Stack) RadioOnAir(device, radio string, send func(frame []byte) error) {
	s.air.mu.Lock()
	defer s.air.mu.Unlock()
	s.air.radios[airRadio{device, radio}] = send
}

// RadioOffAir closes it. Nothing is sent there or heard from there any more.
func (s *Stack) RadioOffAir(device, radio string) {
	s.air.mu.Lock()
	defer s.air.mu.Unlock()
	gone := airRadio{device, radio}
	delete(s.air.radios, gone)
	for mac, station := range s.air.stations {
		if station.radio == gone {
			delete(s.air.stations, mac)
			s.observedClients.leftAir(mac)
		}
	}
}

// ReceiveOnAir takes an Ethernet frame in that a joined client sent. The access
// point puts it on its network as it would a cabled client's, with the tag the
// wire has there.
func (s *Stack) ReceiveOnAir(device, radio string, frame []byte) {
	if len(frame) < ethHeaderLen {
		return
	}
	destination, source := net.HardwareAddr(frame[:SizeOfMac]), net.HardwareAddr(frame[SizeOfMac:ethMACsLen])
	if isLinkControlDestination(destination) || !s.air.heard(source, airRadio{device, radio}) {
		return
	}
	untagged, err := stripDot1Q(frame)
	if err != nil || len(untagged) != len(frame) {
		return // a client has no say in the network it is on
	}
	if rt := s.rejectFabric.Load(); rt != nil && rt.binding.WireTagged {
		frame = insertDot1Q(frame, int(rt.binding.AccessVLAN))
	}
	pkt := s.parseReceivedPacket(frame)
	if pkt == nil {
		return
	}
	pkt.onAir = true
	s.queuePacket(s.air.queue, pkt)
}

// refuseOutside counts a packet that would have left the simulation from a
// socket of this computer. Wired clients may use what a scenario passes on to
// real computers; whoever is in radio range may not.
func (s *Stack) refuseOutside(pkt *Packet) {
	s.keptInside(pkt.GetSourceMAC().String())
}

// keptInside counts a packet that did not pass between a Wi-Fi client and a
// real computer, and logs the first of each client.
func (s *Stack) keptInside(mac string) {
	s.stats.mu.Lock()
	s.stats.AirOutsideRefused++
	s.stats.mu.Unlock()
	s.air.mu.Lock()
	first := !s.air.refused[mac] && len(s.air.refused) < maxObservedClients
	if first {
		s.air.refused[mac] = true
	}
	s.air.mu.Unlock()
	if first {
		logging.Warningf("Wi-Fi: nothing passes between %s and a real computer, only wired clients get that", mac)
	}
}

// StationJoined lists a real client on the access point it joined over the air.
func (s *Stack) StationJoined(device string, station devicestate.Station) error {
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	_, store, err := s.interfaceFaultTarget(device)
	if err != nil {
		return err
	}
	if err = store.JoinOnAir(station); err != nil {
		return err
	}
	if s.observedClients.onWire(station.MAC) {
		logging.Warningf("Wi-Fi: %s joined %s with the address of a wired client, which is answered over the air now",
			station.MAC, device)
	}
	s.air.mu.Lock()
	defer s.air.mu.Unlock()
	s.air.stations[station.MAC] = airStation{radio: airRadio{device, station.Radio}}
	return nil
}

// StationLeft takes a real client off the access point's list. The kind says
// whether it roamed to another one or is gone.
func (s *Stack) StationLeft(device, mac string, kind devicestate.EventKind) error {
	s.air.mu.Lock()
	if s.air.stations[mac].radio.device == device {
		delete(s.air.stations, mac)
		if kind != devicestate.EventStationRoamed {
			s.observedClients.leftAir(mac)
		}
	}
	s.air.mu.Unlock()
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	_, store, err := s.interfaceFaultTarget(device)
	if err != nil {
		return err
	}
	return store.LeaveOnAir(mac, kind)
}

// errWiredOnly means that a real computer's answer to a wired client would have
// gone over the air, because somebody there uses that client's address.
var errWiredOnly = errors.New("an answer from a real computer does not go over the air")

// errRadioOffAir means that a frame was for a client whose radio is gone.
var errRadioOffAir = errors.New("the radio of this Wi-Fi client is off the air")

// sendOut writes an untagged frame to where its destination is, and returns
// what went on the wire, or over the air when it went there only.
// One that is wiredOnly never goes over the air. Only here is that certain: the
// address of a packet may still be looked up after it was built.
func (s *Stack) sendOut(frame []byte, vlan int, wiredOnly bool) ([]byte, int, error) {
	destination := net.HardwareAddr(frame[:SizeOfMac])
	overWire, overAir := s.air.ways(destination)
	if wiredOnly && len(overAir) > 0 {
		s.keptInside(destination.String())
		if !overWire {
			return frame, -1, errWiredOnly
		}
		overAir = nil
	}
	if !overWire && len(overAir) == 0 {
		return frame, -1, errRadioOffAir
	}
	var airErrs []error
	for _, send := range overAir {
		airErrs = append(airErrs, send(frame))
	}
	airErr := errors.Join(airErrs...)
	if !overWire {
		return frame, -1, airErr
	}
	if airErr != nil && s.debugConfig.GetGlobal() >= DebugLevelInfo {
		logging.Debugf("Wi-Fi: a frame for everybody was not sent on every radio: %v", airErr)
	}
	if vlan > 0 {
		frame = insertDot1Q(frame, vlan)
	}
	if err := s.capture.SendPacket(frame); err != nil {
		s.sendHealth.fail(err)
		return frame, vlan, err
	}
	s.sendHealth.ok()
	return frame, vlan, nil
}
