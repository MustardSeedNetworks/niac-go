package protocols

import "github.com/MustardSeedNetworks/niac-go/internal/devicestate"

// StationJoined lists a real client on the access point it joined over the air.
func (s *Stack) StationJoined(device string, station devicestate.Station) error {
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	_, store, err := s.interfaceFaultTarget(device)
	if err != nil {
		return err
	}
	return store.JoinOnAir(station)
}

// StationLeft takes a real client off the access point's list. The kind says
// whether it roamed to another one or is gone.
func (s *Stack) StationLeft(device, mac string, kind devicestate.EventKind) error {
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	_, store, err := s.interfaceFaultTarget(device)
	if err != nil {
		return err
	}
	return store.LeaveOnAir(mac, kind)
}
