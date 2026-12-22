package devicestate

import "slices"

// SetCarrierLost records which interfaces have no carrier because of something
// beyond the port itself: the far end of the cable went dark, or every member
// of a bundle did. Each interface it takes down or brings back is a link
// change like any other, with its own event and last-change time.
func (s *Store) SetCarrierLost(names []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := importCarrierLost(names)
	if len(next) == len(s.carrierLost) &&
		!slices.ContainsFunc(names, func(name string) bool { return !s.carrierLost[name] }) {
		return
	}
	before := slices.Clone(s.running.network.Interfaces)
	applyCarrierFaults(before, s.faults)
	applyCarrierLoss(before, s.carrierLost)
	s.carrierLost = next
	s.recordCarrierChange(before)
}

func importCarrierLost(names []string) map[string]bool {
	lost := make(map[string]bool, len(names))
	for _, name := range names {
		lost[name] = true
	}
	return lost
}

func applyCarrierLoss(interfaces []Interface, lost map[string]bool) {
	for index := range interfaces {
		if lost[interfaces[index].Name] {
			interfaces[index].CarrierUp = false
			interfaces[index].OperUp = false
		}
	}
}

func darkPorts(interfaces []Interface) []string {
	var dark []string
	for _, iface := range interfaces {
		if !iface.AdminUp || !iface.OperUp {
			dark = append(dark, iface.Name)
		}
	}
	return dark
}
