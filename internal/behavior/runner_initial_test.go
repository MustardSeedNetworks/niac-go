package behavior_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/behavior"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// parkedClock never lets a wait finish on its own, so anything the runner
// applies by the time Start returns was applied by Start itself, not by a
// worker that happened to be scheduled first.
type parkedClock struct{}

func (parkedClock) Now() time.Time { return time.Date(2026, time.December, 15, 12, 0, 0, 0, time.UTC) }

func (parkedClock) Wait(ctx context.Context, _ time.Duration) bool {
	<-ctx.Done()
	return false
}

func dhcpOutageTimeline() []behavior.Transition {
	return []behavior.Transition{
		{
			StartPhases: []behavior.PhaseRef{{ID: "no-offer", Label: "dhcp-outage: no-offer"}},
			DeviceActions: []behavior.DeviceAction{{
				Device: "LAB-FAULT-R1", Type: devicestate.FaultDHCPNoOffer, Value: 1,
			}},
		},
		{
			Offset:        time.Minute,
			EndPhases:     []behavior.PhaseRef{{ID: "no-offer", Label: "dhcp-outage: no-offer"}},
			DeviceActions: []behavior.DeviceAction{{Device: "LAB-FAULT-R1", Type: devicestate.FaultDHCPNoOffer}},
		},
	}
}

func TestStartAppliesInitialTransitionsBeforeReturning(t *testing.T) {
	target := &recordingTarget{}
	runner := behavior.NewWithClock(target, dhcpOutageTimeline(), parkedClock{})

	for run := 1; run <= 2; run++ {
		runner.Start()
		target.mu.Lock()
		applied := len(target.deviceActions)
		target.mu.Unlock()
		status := runner.Status()
		if applied != run || status.State != "running" || status.AppliedTransitions != 1 ||
			!slices.Equal(status.ActivePhases, []string{"dhcp-outage: no-offer"}) {
			t.Fatalf("run %d: after Start applied=%d status=%+v, want the offset-0 phase in force",
				run, applied, status)
		}
		// A restarted scenario gets the same guarantee as the first run.
		runner.Reset()
	}
}

type refusingDeviceTarget struct{ recordingTarget }

var errNoDHCPService = errors.New("device runs no DHCP server")

func (*refusingDeviceTarget) SetDeviceFault(string, devicestate.DeviceFaultType, int) error {
	return errNoDHCPService
}

func TestRefusedInitialTransitionFailsTheRunWithoutAWorker(t *testing.T) {
	runner := behavior.NewWithClock(&refusingDeviceTarget{}, dhcpOutageTimeline(), parkedClock{})
	runner.Start()
	status := runner.Status()
	if status.State != "failed" || status.LastError != errNoDHCPService.Error() ||
		status.AppliedTransitions != 0 || len(status.ActivePhases) != 0 {
		t.Fatalf("Status() = %+v, want failed at the first transition", status)
	}
	// No worker was left parked on the remaining transitions.
	runner.Stop()
	if state := runner.Status().State; state != "failed" {
		t.Fatalf("state after Stop = %q, want failed", state)
	}
}

type panickingDeviceTarget struct{ recordingTarget }

func (*panickingDeviceTarget) SetDeviceFault(string, devicestate.DeviceFaultType, int) error {
	panic("target fault")
}

func TestPanicInInitialTransitionFailsTheRun(t *testing.T) {
	runner := behavior.NewWithClock(&panickingDeviceTarget{}, dhcpOutageTimeline(), parkedClock{})
	runner.Start()
	if status := runner.Status(); status.State != "failed" || status.LastError != "timeline panicked: target fault" {
		t.Fatalf("Status() = %+v, want failed with the panic", status)
	}
}
