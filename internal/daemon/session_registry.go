package daemon

import (
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// Session registry errors, re-exported from internal/api so callers that
// only import daemon don't need an api import for errors.Is comparisons.
var (
	// ErrSessionIDRequired means a session operation was called with an empty session ID.
	ErrSessionIDRequired = api.ErrSimulationSessionIDRequired
	// ErrPhysicalVLANInUse means the requested VLAN is already bound to another active session.
	ErrPhysicalVLANInUse = api.ErrSimulationSessionConflict
	// ErrInterfaceInUse means the requested physical interface is already bound to another active session.
	ErrInterfaceInUse = api.ErrSimulationSessionConflict
)

type sessionRegistry struct {
	sessions map[string]*Simulation
}

func newSessionRegistry() *sessionRegistry {
	return &sessionRegistry{sessions: make(map[string]*Simulation)}
}

func (r *sessionRegistry) validateBinding(sessionID string, binding fabric.Binding) error {
	if sessionID == "" {
		return ErrSessionIDRequired
	}
	if err := r.radioHeld(binding.Interface); err != nil {
		return err
	}
	// One interface carries N tagged (trunk) sessions plus at most one native
	// session, exactly like a trunk port with a native VLAN. This used to
	// require *both* sessions to be trunk, so a native scenario and a tagged one
	// could never run together (D19).
	//
	// ModeAccess is the native case: an access port delivers frames untagged, so
	// the session takes the demux's native slot. ModeDirect is not — it means
	// unisolated ownership of the whole interface, so it still excludes
	// everything else.
	for id, active := range r.sessions {
		if active.Binding.Interface != binding.Interface {
			continue
		}
		if active.Binding.Mode == fabric.ModeDirect || binding.Mode == fabric.ModeDirect {
			return sessionConflict(id, "Interface "+binding.Interface)
		}
		activeNative := active.Binding.Mode == fabric.ModeAccess
		incomingNative := binding.Mode == fabric.ModeAccess

		if activeNative && incomingNative {
			return sessionConflict(id, "The untagged (access) slot on "+binding.Interface)
		}
		if activeNative != incomingNative {
			// One native, one tagged — different demux slots, no conflict.
			continue
		}
		if active.Binding.AccessVLAN == binding.AccessVLAN {
			return sessionConflict(id, fmt.Sprintf("VLAN %d on %s", binding.AccessVLAN, binding.Interface))
		}
	}
	return nil
}

// radioHeld refuses an interface whose radio carries a running scenario's
// access point.
func (r *sessionRegistry) radioHeld(host string) error {
	for id, active := range r.sessions {
		if slices.ContainsFunc(active.Request.Radios, func(held api.RadioBinding) bool {
			return held.HostInterface == host
		}) {
			return sessionConflict(id, "The radio of "+host)
		}
	}
	return nil
}

func (r *sessionRegistry) add(sessionID string, simulation *Simulation) {
	r.sessions[sessionID] = simulation
}

func (r *sessionRegistry) remove(sessionID string) *Simulation {
	active := r.sessions[sessionID]
	delete(r.sessions, sessionID)
	return active
}

func (r *sessionRegistry) get(sessionID string) *Simulation {
	return r.sessions[sessionID]
}

func (r *sessionRegistry) len() int {
	return len(r.sessions)
}

func (r *sessionRegistry) first() *Simulation {
	for _, simulation := range r.sessions {
		return simulation
	}
	return nil
}

// Publishing a second session must not redirect unscoped readers from the first.
func (d *Daemon) publishSimulation(sim *Simulation) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions.add(sim.SessionID, sim)
	adopt := d.simulation == nil || d.simulation.SessionID == sim.SessionID
	if adopt {
		d.simulation = sim
	}
	if d.apiServer == nil {
		return
	}
	d.apiServer.UpdateSimulationSession(
		sim.SessionID,
		sim.stack,
		sim.cfg,
		sim.ConfigPath,
		sim.Interface,
		sim.replay,
	)
	if adopt {
		d.apiServer.SelectSimulation(sim.SessionID)
	}
}

// withdrawSimulation takes sim off the status and the API before it is torn
// down.
func (d *Daemon) withdrawSimulation(sim *Simulation) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sessions.remove(sim.SessionID)
	if d.apiServer != nil {
		d.apiServer.RemoveSimulation(sim.SessionID)
	}
	d.simulation = d.sessions.first()
	if d.apiServer != nil {
		if d.simulation == nil {
			d.apiServer.ClearSimulation()
		} else {
			d.apiServer.SelectSimulation(d.simulation.SessionID)
		}
	}
}
