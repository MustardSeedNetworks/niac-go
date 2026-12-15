package behavior

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Target applies interface faults, device faults, and identified one-shot
// operations to authoritative device state.
type Target interface {
	SetInterfaceFault(string, string, devicestate.FaultType, int) error
	SetDeviceFault(string, devicestate.DeviceFaultType, int) error
	SetDeviceAddressFault(string, devicestate.DeviceFaultType, netip.Addr) error
	ClearDeviceFault(string, devicestate.DeviceFaultType) error
	SetInterfaceAddressFault(string, devicestate.InterfaceAddressFault) error
	ClearInterfaceAddressFault(string, string, devicestate.InterfaceAddressFaultType) error
	SetInterfacePrefixFault(string, devicestate.InterfacePrefixFault) error
	ClearInterfacePrefixFault(string, string, devicestate.InterfacePrefixFaultType) error
	ExecuteDeviceAction(string, devicestate.DeviceActionType, string) error
	RoamStation(RoamAction) error
}

// Clock is the single time seam for timeline replay: both the timestamps a run
// reports and the waiting between transitions. One seam covering both is what
// lets a replay be reproduced deterministically instead of depending on how
// long the wall clock happened to take.
type Clock interface {
	Now() time.Time
	// Wait blocks for d, or until ctx is done. It reports false when the wait
	// was cut short so a cancelled run stops, rather than racing through every
	// remaining transition whose offset has already passed.
	Wait(ctx context.Context, d time.Duration) bool
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func (systemClock) Wait(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// Status is an immutable timeline-run snapshot.
type Status struct {
	State              string    `json:"state"`
	StartedAt          time.Time `json:"startedAt,omitzero"`
	CompletedAt        time.Time `json:"completedAt,omitzero"`
	AppliedTransitions int       `json:"appliedTransitions"`
	TotalTransitions   int       `json:"totalTransitions"`
	ActivePhases       []string  `json:"activePhases,omitempty"`
	LastError          string    `json:"lastError,omitempty"`
}

// Runner replays one compiled transition list once per simulation start.
type Runner struct {
	// lifecycle serializes Start, Stop and Reset and guards worker. Start
	// applies the initial transitions without holding mu, which every status
	// update takes, so mu alone would let a Stop racing it miss the worker.
	lifecycle   sync.Mutex
	mu          sync.RWMutex
	target      Target
	transitions []Transition
	status      Status
	worker      *supervise.Group
	clock       Clock
}

// New creates an idle runner driven by the wall clock.
func New(target Target, transitions []Transition) *Runner {
	return NewWithClock(target, transitions, systemClock{})
}

// NewWithClock creates an idle runner whose replay is driven by clock, so a
// caller that needs the same timeline to produce the same result every time
// can supply one it controls.
func NewWithClock(target Target, transitions []Transition, clock Clock) *Runner {
	if clock == nil {
		clock = systemClock{}
	}
	return &Runner{
		target: target, transitions: append([]Transition(nil), transitions...),
		status: Status{State: "idle", TotalTransitions: len(transitions)}, clock: clock,
	}
}

// Start begins timeline replay. Transitions due at the start are applied
// before Start returns, so a caller that begins answering frames afterwards
// never serves the healthy state an offset-zero phase replaces; the rest are
// replayed in the background on the same time base. A runner replays once;
// call Reset to run the same timeline again.
func (r *Runner) Start() {
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	r.mu.Lock()
	if r.status.State != "idle" {
		r.mu.Unlock()
		return
	}
	if len(r.transitions) == 0 {
		r.status.State = "completed"
		r.status.CompletedAt = r.clock.Now().UTC()
		r.mu.Unlock()
		return
	}
	r.status.State = "running"
	started := r.clock.Now()
	r.status.StartedAt = started.UTC()
	r.mu.Unlock()

	activePhases := make(map[string]string)
	pending := r.transitions
	for len(pending) > 0 && pending[0].Offset <= 0 {
		if !r.applyInitial(pending[0], activePhases) {
			return
		}
		pending = pending[1:]
	}
	if len(pending) == 0 {
		r.finish("completed", "")
		return
	}
	// Fatal, not a restart: replaying from the first transition would apply
	// every fault a second time. A panic ends the run as failed instead.
	r.worker = supervise.New(nil)
	r.worker.Add("behavior-timeline", supervise.Fatal, func(ctx context.Context) error {
		return r.runSupervised(ctx, started, pending, activePhases)
	})
	r.worker.Start(context.Background())
}

// applyInitial applies one transition on the caller's goroutine, where no
// supervisor recovers a panic: a faulting target must still end the run as
// failed rather than take the simulation down with it.
// A recovered panic returns false, the zero value.
func (r *Runner) applyInitial(transition Transition, activePhases map[string]string) bool {
	defer func() {
		if recovered := recover(); recovered != nil {
			r.fail(transition, fmt.Errorf("timeline panicked: %v", recovered))
		}
	}()
	return r.step(context.Background(), transition, activePhases)
}

// Stop cancels an active replay and waits for its worker to exit.
func (r *Runner) Stop() {
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	r.stopWorker()
}

func (r *Runner) stopWorker() {
	if r.worker == nil {
		return
	}
	// Unbounded: the run only ends at a clock wait or a target call, and
	// returning earlier would let it keep applying faults after Stop.
	_ = r.worker.Stop(context.Background())
}

// Status returns a concurrency-safe snapshot.
func (r *Runner) Status() Status {
	r.mu.RLock()
	defer r.mu.RUnlock()
	status := r.status
	status.ActivePhases = append([]string(nil), status.ActivePhases...)
	return status
}

// runSupervised runs the replay under the supervisor, which recovers a panic
// and logs it. The run is recorded as failed here, because the supervisor's
// error never reaches the runner's status.
func (r *Runner) runSupervised(
	ctx context.Context, started time.Time, pending []Transition, activePhases map[string]string,
) error {
	finished := false
	defer func() {
		if !finished {
			r.finish("failed", "timeline worker panicked")
		}
	}()
	r.run(ctx, started, pending, activePhases)
	finished = true
	return nil
}

func (r *Runner) run(ctx context.Context, started time.Time, pending []Transition, activePhases map[string]string) {
	for _, transition := range pending {
		if !r.clock.Wait(ctx, transition.Offset-r.clock.Now().Sub(started)) {
			r.finish("stopped", "")
			return
		}
		if !r.step(ctx, transition, activePhases) {
			return
		}
	}
	r.finish("completed", "")
}

// step applies one transition and records the phases it leaves active. It
// reports false when the run ended at the transition.
func (r *Runner) step(ctx context.Context, transition Transition, activePhases map[string]string) bool {
	if !r.applyTransition(ctx, transition) {
		return false
	}
	for _, phase := range transition.EndPhases {
		delete(activePhases, phase.ID)
	}
	for _, phase := range transition.StartPhases {
		activePhases[phase.ID] = phase.Label
	}
	phases := make([]string, 0, len(activePhases))
	for _, label := range activePhases {
		phases = append(phases, label)
	}
	slices.Sort(phases)
	r.mu.Lock()
	r.status.AppliedTransitions++
	r.status.ActivePhases = phases
	r.mu.Unlock()
	return true
}

// fail ends the run at a transition the target refused. The status carries the
// error for the API, but `daemon --once` has no API, so the failure is logged
// as well: before niac-go#2482 a refused fault simply never happened.
func (r *Runner) fail(transition Transition, err error) {
	phases := make([]string, 0, len(transition.StartPhases)+len(transition.EndPhases))
	for _, phase := range slices.Concat(transition.StartPhases, transition.EndPhases) {
		phases = append(phases, phase.Label)
	}
	logging.ProtocolLogf(context.Background(), "BEHAVIOR", logging.LevelError,
		"timeline stopped at %s (offset %s): %v", strings.Join(phases, ", "), transition.Offset, err)
	r.finish("failed", err.Error())
}

func (r *Runner) finish(state, lastError string) {
	r.mu.Lock()
	r.status.State = state
	r.status.LastError = lastError
	r.status.ActivePhases = nil
	r.status.CompletedAt = r.clock.Now().UTC()
	r.mu.Unlock()
}

// Reset stops any active replay and returns the runner to idle so the same
// timeline can be run again. Without it a runner was single-use, which made
// "run this scenario again from the top" mean rebuilding it.
func (r *Runner) Reset() {
	r.lifecycle.Lock()
	defer r.lifecycle.Unlock()
	r.stopWorker()
	r.worker = nil
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status = Status{State: "idle", TotalTransitions: len(r.transitions)}
}
