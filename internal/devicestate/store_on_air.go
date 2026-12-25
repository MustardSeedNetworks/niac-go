package devicestate

import "maps"

// Real clients that joined an access point on the air are kept apart from the
// modelled ones. They are what the radio knows now: no saved state and no
// checkpoint holds them, because the client it would bring back may be gone.

// JoinOnAir lists a real client. It has no IP address until traffic shows one.
func (s *Store) JoinOnAir(station Station) error {
	mac, err := canonicalMAC(station.MAC)
	if err != nil || station.Radio == "" {
		return ErrStationInvalid
	}
	station.MAC = mac
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, modelled := s.stations[mac]; modelled {
		return ErrStationAssociated
	}
	if s.onAir == nil {
		s.onAir = make(map[string]Station)
	}
	s.onAir[mac] = station
	s.version++
	s.recordEvent(EventStationAssociated, mac)
	return nil
}

// LeaveOnAir removes a real client. EventStationRoamed says that it is on
// another access point now, EventStationLeft that it is on none.
func (s *Store) LeaveOnAir(address string, kind EventKind) error {
	mac, err := canonicalMAC(address)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, listed := s.onAir[mac]; !listed {
		return ErrStationNotFound
	}
	delete(s.onAir, mac)
	s.version++
	s.recordEvent(kind, mac)
	return nil
}

func (s *Store) presentStations() map[string]Station {
	if len(s.onAir) == 0 {
		return s.stations
	}
	present := make(map[string]Station, len(s.stations)+len(s.onAir))
	maps.Copy(present, s.onAir)
	maps.Copy(present, s.stations)
	return present
}
