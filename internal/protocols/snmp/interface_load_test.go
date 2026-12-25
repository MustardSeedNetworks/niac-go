package snmp

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

const (
	loadPort = "Gi0/1"
	// One percent of a 100 Mbps port, in octets a second.
	percentOfPort = 125_000
)

// loadFixture is one 100 Mbps port with a 40/20% baseline, on a clock the test
// sets, so every expected number is exact.
type loadFixture struct {
	t         *testing.T
	now       time.Time
	device    *config.Device
	state     *devicestate.Store
	telemetry *ProtocolTelemetry
}

func newLoadFixture(t *testing.T) *loadFixture {
	t.Helper()
	f := &loadFixture{t: t, telemetry: NewProtocolTelemetry(), device: &config.Device{
		Name: "edge-1",
		Interfaces: []config.Interface{{
			Name: loadPort, Speed: 100, InUtilization: 40, OutUtilization: 20,
		}},
	}}
	f.now = time.Now()
	f.telemetry.counters = newCounterAccumulator(f.now)
	f.state = devicestate.NewStore(devicestate.Identity{Hostname: f.device.Name})
	f.state.ReplaceNetwork(devicestate.Network{Interfaces: []devicestate.Interface{{
		Name: loadPort, AdminUp: true, OperUp: true,
	}}})
	return f
}

// run moves the clock on and returns what the port counted meanwhile. Every
// counter is checked against going back.
func (f *loadFixture) run(during time.Duration) interfaceSnapshot {
	f.t.Helper()
	before := f.telemetry.interfaceSnapshot(loadPort)
	f.now = f.now.Add(during)
	f.telemetry.AdvanceInterfaces(f.now, f.device, f.state)
	after := f.telemetry.interfaceSnapshot(loadPort)
	if after.inOctets < before.inOctets || after.outOctets < before.outOctets ||
		after.inUcast < before.inUcast || after.outUcast < before.outUcast ||
		after.inNUcast < before.inNUcast || after.outNUcast < before.outNUcast {
		f.t.Fatalf("a counter went back: %+v, then %+v", before, after)
	}
	return interfaceSnapshot{
		inOctets: after.inOctets - before.inOctets, outOctets: after.outOctets - before.outOctets,
		inUcast: after.inUcast - before.inUcast, inNUcast: after.inNUcast - before.inNUcast,
	}
}

func (f *loadFixture) fault(kind devicestate.FaultType, value int) {
	f.t.Helper()
	if err := f.state.SetInterfaceFault(loadPort, kind, value); err != nil {
		f.t.Fatal(err)
	}
}

func (f *loadFixture) saturate(percent int) {
	f.t.Helper()
	f.fault(devicestate.FaultUtilization, percent)
}

// readAt makes the previous reading happen at the given moment.
func (f *loadFixture) readAt(moment time.Time) {
	f.now = moment
	f.telemetry.counters.last = moment
}

func (f *loadFixture) wantOctets(got interfaceSnapshot, in, out uint64) {
	f.t.Helper()
	if got.inOctets != in || got.outOctets != out {
		f.t.Fatalf("counted %d in and %d out, want %d and %d", got.inOctets, got.outOctets, in, out)
	}
}

func TestALoadReplacesTheBaselineWhileItLasts(t *testing.T) {
	for _, percent := range []int{90, 10} {
		f := newLoadFixture(t)
		f.wantOctets(f.run(10*time.Second), 10*40*percentOfPort, 10*20*percentOfPort)
		f.saturate(percent)
		busy := uint64(10 * percent * percentOfPort)
		f.wantOctets(f.run(10*time.Second), busy, busy)
		f.saturate(0)
		f.wantOctets(f.run(10*time.Second), 10*40*percentOfPort, 10*20*percentOfPort)
	}
}

func TestALoadCountsItsPackets(t *testing.T) {
	f := newLoadFixture(t)
	f.saturate(90)
	got := f.run(10 * time.Second)
	if packets := got.inUcast + got.inNUcast; packets != got.inOctets/averageFrameOctets {
		t.Fatalf("%d octets came in %d packets, want %d", got.inOctets, packets, got.inOctets/averageFrameOctets)
	}
}

func TestADeadLinkCarriesNothing(t *testing.T) {
	takeDown := map[string]func(f *loadFixture) error{
		"cut": func(f *loadFixture) error {
			return f.state.SetInterfaceFault(loadPort, devicestate.FaultLinkDown, 1)
		},
		"shut": func(f *loadFixture) error {
			return f.state.UpdateInterface(loadPort, func(i devicestate.Interface) (devicestate.Interface, error) {
				i.AdminUp, i.OperUp = false, false
				return i, nil
			})
		},
	}
	for name, down := range takeDown {
		t.Run(name, func(t *testing.T) {
			f := newLoadFixture(t)
			f.saturate(90)
			f.run(10 * time.Second)
			if err := down(f); err != nil {
				t.Fatal(err)
			}
			f.readAt(time.Now())
			f.wantOctets(f.run(10*time.Second), 0, 0)
		})
	}
}

func TestErrorsStopWithTheLink(t *testing.T) {
	f := newLoadFixture(t)
	f.fault(devicestate.FaultFCS, 10)
	f.fault(devicestate.FaultDiscards, 10)
	f.fault(devicestate.FaultInterface, 10)
	type errorCounts struct{ fcs, inErrors, outErrors, inDiscards, outDiscards uint64 }
	read := func(during time.Duration) errorCounts {
		f.run(during)
		s := f.telemetry.interfaceSnapshot(loadPort)
		return errorCounts{s.fcsErrors, s.inErrors, s.outErrors, s.inDiscards, s.outDiscards}
	}
	if got, want := read(2*time.Second), (errorCounts{20, 40, 20, 20, 20}); got != want {
		t.Fatalf("on a link: %+v, want %+v", got, want)
	}

	f.fault(devicestate.FaultLinkDown, 1)
	f.readAt(time.Now())
	if got, want := read(time.Minute), (errorCounts{20, 40, 20, 20, 20}); got != want {
		t.Fatalf("without a link: %+v, want %+v", got, want)
	}

	f.fault(devicestate.FaultLinkDown, 0)
	f.readAt(time.Now())
	if got, want := read(2*time.Second), (errorCounts{40, 80, 40, 40, 40}); got != want {
		t.Fatalf("on the link again: %+v, want %+v", got, want)
	}
}

// The store dates a change by the real clock, so the previous reading is put
// four seconds before it. Only the moments between the two calls are extra.
func TestALinkThatWentBetweenTwoReadingsCountsUntilThen(t *testing.T) {
	f := newLoadFixture(t)
	f.fault(devicestate.FaultFCS, 10)
	f.readAt(time.Now().Add(-4 * time.Second))
	f.fault(devicestate.FaultLinkDown, 1)
	got := f.run(10 * time.Second)
	if fcs := f.telemetry.interfaceSnapshot(loadPort).fcsErrors; fcs < 40 || fcs > 45 {
		t.Errorf("counted %d FCS errors in 4 s, want 40", fcs)
	}
	if percent := got.inOctets / percentOfPort; percent < 4*40 || percent > 5*40 {
		t.Errorf("counted %d%% seconds of load, want 160", percent)
	}
}

// Nothing reads the counters at the moment a link goes, so the next reading has
// to share the time out by when it went.
func TestLinkedTimeCountsUpToTheChange(t *testing.T) {
	last := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	now := last.Add(10 * time.Second)
	for _, test := range []struct {
		name      string
		up        bool
		changedAt time.Time
		want      time.Duration
	}{
		{"always up", true, time.Time{}, 10 * time.Second},
		{"always down", false, time.Time{}, 0},
		{"went down after 4 s", false, last.Add(4 * time.Second), 4 * time.Second},
		{"came up after 4 s", true, last.Add(4 * time.Second), 6 * time.Second},
		{"up since before", true, last.Add(-time.Hour), 10 * time.Second},
		{"down since before", false, last.Add(-time.Hour), 0},
	} {
		if got := linkedTime(test.up, test.changedAt, last, now); got != test.want {
			t.Errorf("%s: %s, want %s", test.name, got, test.want)
		}
	}
}

func TestALoadOnAPortWithoutASpeedUsesTheDefault(t *testing.T) {
	f := newLoadFixture(t)
	f.device.Interfaces[0].Speed = 0
	f.wantOctets(f.run(time.Second), 0, 0)
	f.saturate(100)
	f.wantOctets(f.run(time.Second), 125_000_000, 125_000_000)
}
