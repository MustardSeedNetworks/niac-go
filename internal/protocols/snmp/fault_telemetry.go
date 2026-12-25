package snmp

import (
	"math"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

const defaultFaultInterfaceSpeedMbps = 1000

// counterRefresh is how old the counters may be when a request reads them. A
// walk asks for thousands of objects in a row, and each would otherwise work
// out every interface again.
const counterRefresh = 10 * time.Millisecond

type counterAccumulator struct {
	last       time.Time
	remainders map[faultRateKey]uint64
}

type faultRateKey struct {
	interfaceName string
	faultType     devicestate.FaultType
}

func newCounterAccumulator(start time.Time) *counterAccumulator {
	return &counterAccumulator{last: start, remainders: make(map[faultRateKey]uint64)}
}

// refreshInterfaces advances the counters for a request that reads them.
func (t *ProtocolTelemetry) refreshInterfaces(now time.Time, device *config.Device, state *devicestate.Store) {
	if t == nil {
		return
	}
	t.countersMu.Lock()
	recent := now.Sub(t.counters.last) < counterRefresh
	t.countersMu.Unlock()
	if !recent {
		t.AdvanceInterfaces(now, device, state)
	}
}

// AdvanceInterfaces adds the time since the previous call to the counters of
// every interface: its simulated load and its active faults, while the link is
// up. Each call adds to what is there, so a load that changes in between
// moves the counters at a new rate and never back.
func (t *ProtocolTelemetry) AdvanceInterfaces(
	now time.Time,
	device *config.Device,
	state *devicestate.Store,
) {
	if t == nil {
		return
	}
	t.countersMu.Lock()
	defer t.countersMu.Unlock()
	last := t.counters.last
	if !now.After(last) {
		return
	}
	var snapshot devicestate.Snapshot
	if state != nil {
		snapshot = state.Snapshot()
	}
	links := newLinkTimes(state, snapshot, last, now)
	t.addLoads(device, snapshot.Faults, links)
	for name, delta := range t.counters.advance(now, snapshot.Faults, links.linked) {
		t.RecordInterfaceCounters(name, delta)
	}
}

// advance returns what the faults add since the last call. A port without a link
// receives nothing, so nothing can be wrong with it either.
func (a *counterAccumulator) advance(
	now time.Time,
	faults []devicestate.InterfaceFault,
	linked func(name string) time.Duration,
) map[string]InterfaceCounterDelta {
	if a == nil || !now.After(a.last) {
		return nil
	}
	a.last = now
	deltas := make(map[string]InterfaceCounterDelta)
	active := make(map[faultRateKey]struct{}, len(faults))
	for _, fault := range faults {
		key := faultRateKey{interfaceName: fault.Interface, faultType: fault.Type}
		active[key] = struct{}{}
		remainder := a.remainders[key]
		addFaultDelta(deltas, fault, count(faultRate(fault), linked(fault.Interface), &remainder))
		a.remainders[key] = remainder
	}
	for key := range a.remainders {
		if _, ok := active[key]; !ok {
			delete(a.remainders, key)
		}
	}
	return deltas
}

// linkTimes answers how long each interface had a link between two readings.
type linkTimes struct {
	state     *devicestate.Store
	up        map[string]bool
	last, now time.Time
}

func newLinkTimes(
	state *devicestate.Store,
	snapshot devicestate.Snapshot,
	last, now time.Time,
) linkTimes {
	up := make(map[string]bool, len(snapshot.Network.Interfaces))
	for _, iface := range snapshot.Network.Interfaces {
		up[iface.Name] = iface.OperUp
	}
	return linkTimes{state: state, up: up, last: last, now: now}
}

func (l linkTimes) linked(name string) time.Duration {
	up, known := l.up[name]
	if !known {
		return l.now.Sub(l.last)
	}
	return linkedTime(up, l.state.InterfaceLastChange(name), l.last, l.now)
}

// authored is linked for an interface the running state may not know, which is
// then as its configuration says.
func (l linkTimes) authored(iface *config.Interface) time.Duration {
	if _, known := l.up[iface.Name]; !known && !authoredUp(iface) {
		return 0
	}
	return l.linked(iface.Name)
}

// addLoads adds what each interface carried between the two readings.
func (t *ProtocolTelemetry) addLoads(
	device *config.Device,
	faults []devicestate.InterfaceFault,
	links linkTimes,
) {
	saturated := saturatedInterfaces(faults)
	if device != nil {
		for i := range device.Interfaces {
			iface := &device.Interfaces[i]
			if in, out := loadRates(iface, saturated[iface.Name]); in > 0 || out > 0 {
				t.addLoad(iface.Name, in, out, links.authored(iface))
			}
			delete(saturated, iface.Name)
		}
	}
	// The management interface an agent adds itself is in no configuration.
	for name, percent := range saturated {
		rate := octetRate(defaultFaultInterfaceSpeedMbps, float64(percent))
		t.addLoad(name, rate, rate, links.linked(name))
	}
}

func saturatedInterfaces(faults []devicestate.InterfaceFault) map[string]int {
	result := make(map[string]int)
	for _, fault := range faults {
		if fault.Type == devicestate.FaultUtilization && fault.Value > 0 {
			result[fault.Interface] = fault.Value
		}
	}
	return result
}

// loadRates is what an interface carries, in octets a second each way. A
// utilization fault replaces the authored baseline: it says how busy the
// interface is, not how much busier.
func loadRates(iface *config.Interface, faultPercent int) (uint64, uint64) {
	if faultPercent > 0 {
		speed := iface.Speed
		if speed <= 0 {
			speed = defaultFaultInterfaceSpeedMbps
		}
		rate := octetRate(speed, float64(faultPercent))
		return rate, rate
	}
	return octetRate(iface.Speed, iface.InUtilization), octetRate(iface.Speed, iface.OutUtilization)
}

// addLoad runs under countersMu, which guards the remainders.
func (t *ProtocolTelemetry) addLoad(name string, in, out uint64, linked time.Duration) {
	entry := t.interfaceEntry(name)
	if entry == nil {
		return
	}
	entry.loadIn.Add(count(in, linked, &entry.loadInRemainder))
	entry.loadOut.Add(count(out, linked, &entry.loadOutRemainder))
}

func authoredUp(iface *config.Interface) bool {
	return !strings.EqualFold(iface.AdminStatus, "down") && !strings.EqualFold(iface.OperStatus, "down")
}

// linkedTime is how much of the time from last to now an interface was up,
// given its state now and when that state began. Of a link that went and came
// back more than once in between, only the last change is known.
func linkedTime(up bool, changedAt, last, now time.Time) time.Duration {
	before := min(max(changedAt.Sub(last), 0), now.Sub(last))
	if up {
		return now.Sub(last) - before
	}
	return before
}

func octetRate(speedMbps int, utilization float64) uint64 {
	if speedMbps <= 0 || utilization <= 0 {
		return 0
	}
	return uint64(math.Round(float64(speedMbps) * MicrosPerSec / bitsPerOctet * utilization / ThresholdPercentage))
}

func faultRate(fault devicestate.InterfaceFault) uint64 {
	switch fault.Type {
	case devicestate.FaultFCS, devicestate.FaultDiscards, devicestate.FaultInterface:
		return uint64(max(fault.Value, 0))
	case devicestate.FaultUtilization, devicestate.FaultLinkDown, devicestate.FaultPoELoss:
		// These act through the interface's load: a new one, or none at all.
		return 0
	}
	return 0
}

func addFaultDelta(
	deltas map[string]InterfaceCounterDelta,
	fault devicestate.InterfaceFault,
	increment uint64,
) {
	if increment == 0 {
		return
	}
	delta := deltas[fault.Interface]
	switch fault.Type {
	case devicestate.FaultFCS:
		delta.FCSErrors += increment
		delta.InErrors += increment
	case devicestate.FaultDiscards:
		delta.InDiscards += increment
		delta.OutDiscards += increment
	case devicestate.FaultInterface:
		delta.InErrors += increment
		delta.OutErrors += increment
	case devicestate.FaultUtilization, devicestate.FaultLinkDown, devicestate.FaultPoELoss:
		return
	}
	deltas[fault.Interface] = delta
}

// count is how much a steady rate adds in elapsed. What is left of a whole unit
// stays in remainder for the next time.
func count(ratePerSecond uint64, elapsed time.Duration, remainder *uint64) uint64 {
	if elapsed <= 0 {
		return 0
	}
	const denominator = uint64(time.Second)
	nanoseconds := safeUint64(elapsed.Nanoseconds())
	seconds := nanoseconds / denominator
	fraction := nanoseconds % denominator
	quotient, rest := ratePerSecond/denominator, ratePerSecond%denominator
	numerator := rest*fraction + *remainder
	*remainder = numerator % denominator
	return ratePerSecond*seconds + quotient*fraction + numerator/denominator
}
