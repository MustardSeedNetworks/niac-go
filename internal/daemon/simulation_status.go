package daemon

import (
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// simulationStatusLocked builds one session's status with the health of its stack
// workers and shared trunk. A session whose workers or trunk capture died still
// "runs" but cannot exchange a frame, so its status has to carry that or an
// operator reads it as healthy. Caller holds d.mu.
func (d *Daemon) simulationStatusLocked(sim *Simulation, selected bool) api.SimulationStatus {
	status := simulationStatus(sim, selected)
	if failure := sim.stack.WorkerFailure(); failure != "" {
		status.Degraded = true
		status.DegradedReason = failure
	} else if transport := sim.stack.TransportFailure(); transport != "" {
		status.Degraded = true
		status.DegradedReason = transport
	} else if deaf := sim.radios.failure(); deaf != "" {
		status.Degraded = true
		status.DegradedReason = deaf
	}
	if warning := sim.hostAddresses.check(sim.fabric, time.Now()); warning != nil {
		status.Warnings = append(status.Warnings, *warning)
	}
	status.Warnings = append(status.Warnings, sim.radios.warnings...)
	status.Warnings = append(status.Warnings, silentServerWarnings(sim.stack.Config())...)
	if sim.Binding.Mode != fabric.ModeTrunk {
		return status
	}
	managed, ok := d.trunks[sim.Interface]
	if !ok {
		return status
	}
	health := managed.capture.health(sim.Interface)
	status.Capture = &health
	if !health.Healthy {
		status.Degraded = true
		status.DegradedReason = health.Error
	}
	return status
}

func simulationStatus(sim *Simulation, selected bool) api.SimulationStatus {
	status := api.SimulationStatus{
		SessionID:      sim.SessionID,
		Selected:       selected,
		Running:        true,
		Interface:      sim.Interface,
		AttachmentMode: sim.Binding.Mode,
		PhysicalVLAN:   sim.Binding.AccessVLAN,
		ConfigPath:     sim.ConfigPath,
		ConfigName:     sim.ConfigName,
		StartedAt:      sim.StartedAt,
		UptimeSeconds:  time.Since(sim.StartedAt).Seconds(),
	}
	// Prefer the running stack's config: it is replaced by ReloadConfig, whereas
	// sim.cfg is captured at session start and never reassigned, so it goes stale
	// the moment a device is added or removed (D13).
	if live := sim.stack.Config(); live != nil {
		status.DeviceCount = live.DeviceCount()
	} else if sim.cfg != nil {
		status.DeviceCount = sim.cfg.DeviceCount()
	}
	if sim.fabric != nil && sim.stack != nil {
		stats := sim.stack.GetStats()
		topology, ok := sim.stack.RuntimeFabricTopology()
		if !ok {
			topology = *sim.fabric
		}
		status.Fabric = &api.SimulationFabricStatus{
			Topology: topology, Forwarded: stats.FabricForwarded, Drops: stats.FabricDrops,
			DropReasons: stats.FabricDropReasons,
			Received:    stats.PacketsReceived, Transmitted: stats.PacketsSent,
		}
	}
	return status
}
