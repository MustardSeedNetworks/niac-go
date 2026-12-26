package daemon

import (
	"context"
	"fmt"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// Building and tearing down the resources one simulation session needs: the
// capture engine or trunk transport, the protocol stack, and the cancel that
// stops them. Split out of daemon.go, which owns the daemon's own lifecycle.

func (d *Daemon) startResourcesForRequest(
	req api.SimulationRequest,
	cfg *config.Config,
	compiled *fabric.Topology,
	dryRun bool,
	restore restoreRuntimeState,
) (simulationResources, error) {
	// Access-mode sessions join an existing shared capture in the native
	// slot; a competing direct capture would receive the same frames twice.
	if req.AttachmentMode == fabric.ModeTrunk {
		return d.startTrunkSimulationResources(
			req.Interface, req.AccessVLAN, cfg, compiled, dryRun, restore,
		)
	}
	if req.AttachmentMode == fabric.ModeAccess && !dryRun && d.trunks[req.Interface] != nil {
		return d.startTrunkSimulationResources(
			req.Interface, nativeVLANKey, cfg, compiled, dryRun, restore,
		)
	}
	return d.startSimulation(req.Interface, cfg, compiled, dryRun, d.cfg.DebugLevel, restore)
}

func startSimulationResources(
	iface string,
	cfg *config.Config,
	topology *fabric.Topology,
	dryRun bool,
	debugLevel int,
	restore restoreRuntimeState,
) (simulationResources, error) {
	if dryRun {
		return prepareDryRunSimulation(cfg, topology, debugLevel, restore)
	}

	engine, stack, cancel, err := startSimulationStack(iface, cfg, topology, debugLevel, restore)
	if err != nil {
		return simulationResources{}, err
	}
	return simulationResources{
		engine: engine,
		stack:  stack,
		replay: newReplayController(engine, stack.GetDebugLevel()),
		cancel: cancel,
	}, nil
}

func (d *Daemon) startTrunkSimulationResources(
	iface string,
	vlan uint16,
	cfg *config.Config,
	topology *fabric.Topology,
	dryRun bool,
	restore restoreRuntimeState,
) (simulationResources, error) {
	if dryRun {
		return prepareDryRunSimulation(cfg, topology, d.cfg.DebugLevel, restore)
	}

	if err := protocols.ValidateConfiguredBehaviorTargets(cfg, topology); err != nil {
		return simulationResources{}, fmt.Errorf("%w: %w", api.ErrSimulationConfigInvalid, err)
	}
	managed := d.trunks[iface]
	if managed == nil {
		engine, err := capture.New(iface, d.cfg.DebugLevel)
		if err != nil {
			return simulationResources{}, captureOpenRefusal(iface, err)
		}
		managed = startManagedTrunkCapture(iface, engine)
		d.mu.Lock()
		d.trunks[iface] = managed
		d.mu.Unlock()
	}

	transport, err := managed.capture.register(vlan)
	if err != nil {
		return simulationResources{}, err
	}
	stack := protocols.NewStackWithTransport(
		transport,
		cfg,
		logging.NewDebugConfig(d.cfg.DebugLevel),
	)
	releaseTransport := func() {
		managed.capture.unregister(vlan, transport)
		d.closeUnusedTrunk(iface)
	}
	stack.ConfigureFabric(topology)
	if err = applyRuntimeState(stack, restore); err != nil {
		releaseTransport()
		return simulationResources{}, err
	}
	if err = stack.Start(); err != nil {
		releaseTransport()
		return simulationResources{}, fmt.Errorf("start protocol stack: %w", err)
	}
	_, cancel := context.WithCancel(context.Background())
	return simulationResources{
		stack:  stack,
		replay: newReplayController(&trunkReplaySender{transport: transport, vlan: vlan}, stack.GetDebugLevel()),
		cancel: cancel,
		close:  releaseTransport,
	}, nil
}

func (d *Daemon) closeUnusedTrunk(iface string) {
	managed := d.trunks[iface]
	if managed == nil {
		return
	}
	managed.capture.mu.RLock()
	active := len(managed.capture.sessions)
	managed.capture.mu.RUnlock()
	if active != 0 {
		return
	}
	d.mu.Lock()
	delete(d.trunks, iface)
	d.mu.Unlock()
	managed.cancel()
	managed.capture.close()
	stopWorkers(managed.workers, "trunk capture on "+iface)
}

func (resources simulationResources) stop() {
	resources.radios.stop()
	if resources.replay != nil {
		_, _ = resources.replay.Stop()
	}
	if resources.cancel != nil {
		resources.cancel()
	}
	if resources.close != nil {
		resources.close()
	}
	if resources.stack != nil {
		resources.stack.Stop()
	}
	if resources.engine != nil {
		resources.engine.Close()
	}
}
