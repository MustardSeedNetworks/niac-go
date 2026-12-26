package daemon

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

var (
	errCaptureLoopExited   = errors.New("capture loop exited unexpectedly")
	errCaptureLoopPanicked = errors.New("capture loop panicked")
)

// captureStopTimeout bounds the wait for a capture loop to return once its
// engine is closed, so a wedged packet source cannot hang StopCapture or
// daemon shutdown.
const captureStopTimeout = 5 * time.Second

// stopWorkers stops a capture worker group within captureStopTimeout.
func stopWorkers(workers *supervise.Group, what string) {
	ctx, cancel := context.WithTimeout(context.Background(), captureStopTimeout)
	defer cancel()
	if err := workers.Stop(ctx); err != nil {
		logging.Warningf("%s did not stop: %v", what, err)
	}
}

type captureEngine interface {
	SetFilter(string) error
	StartCaptureContext(context.Context, func(gopacket.Packet)) error
	Stats() (capture.Stats, error)
	LinkType() layers.LinkType
	Close()
}

// standaloneCapture is the runtime state for a /api/v1/capture session.
// Distinct from the Simulation type because no protocols.Stack is
// involved — the engine runs in promiscuous-read mode and ships each
// packet straight to the SSE hub. The atomic packet counter lets the
// status endpoint report progress without contending on a mutex on the
// hot path.
type standaloneCapture struct {
	iface     string
	filter    string
	startedAt time.Time
	engine    captureEngine
	cancel    context.CancelFunc
	packets   atomic.Uint64
	stopOnce  sync.Once
	workers   *supervise.Group
}

// StartCapture spins up a capture session on req.Interface, optionally
// applies a BPF filter, and broadcasts every observed packet on the
// SSE packets stream. Returns one of the api.ErrCapture* sentinels for
// the typed-rejection paths (already running, sim active, no such
// interface) so the API handler can map to a precise HTTP status.
func (d *Daemon) StartCapture(req api.CaptureRequest) error {
	d.changes.Lock()
	defer d.changes.Unlock()
	if d.stopping.Load() {
		return errStopping
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.simulation != nil {
		return api.ErrCaptureConflictsWithSim
	}
	if d.capture != nil {
		return api.ErrCaptureAlreadyRunning
	}

	if !d.captureInterfaceExists(req.Interface) {
		return fmt.Errorf("%w: %s", api.ErrCaptureInterfaceNotFound, req.Interface)
	}

	engine, err := d.newCaptureEngine(req.Interface, DefaultDebugLevel)
	if err != nil {
		return fmt.Errorf("create capture engine: %w", err)
	}

	if req.Filter != "" {
		if filterErr := engine.SetFilter(req.Filter); filterErr != nil {
			engine.Close()
			return fmt.Errorf("apply BPF filter %q: %w", req.Filter, filterErr)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	session := &standaloneCapture{
		iface:     req.Interface,
		filter:    req.Filter,
		startedAt: time.Now(),
		engine:    engine,
		cancel:    cancel,
	}

	d.capture = session
	d.captureLastError = ""

	// Drive the capture on a supervised worker so the API call returns
	// promptly. StartCaptureContext blocks until ctx is cancelled or
	// the engine errors out, and invokes our handler synchronously
	// for every packet — which is fine because the handler is just a
	// counter bump + non-blocking SSE broadcast. Fatal, not a restart: a
	// loop that returned has lost its packet source, and restarting it
	// would spin on a closed handle. The loop follows the session context
	// rather than the worker's, because only closing the engine ends it.
	session.workers = supervise.New(nil)
	session.workers.Add("standalone-capture", supervise.Fatal, func(context.Context) error {
		d.runStandaloneCapture(ctx, session)
		return nil
	})
	session.workers.Start(context.Background())

	logging.Successf("✓ Standalone capture started on %s", req.Interface)
	return nil
}

// runStandaloneCapture is the engine.StartCaptureContext driver loop.
// Runs as a supervised worker; exits when ctx is cancelled (StopCapture
// or daemon shutdown) or when the engine surfaces an unrecoverable
// error. A panic in the engine or handler ends the session as a failure
// before the supervisor logs it, so status stops claiming it is running.
func (d *Daemon) runStandaloneCapture(ctx context.Context, c *standaloneCapture) {
	link := c.engine.LinkType()
	handler := func(pkt gopacket.Packet) {
		c.packets.Add(1)
		// Broadcast non-blocking: the SSE hub drops on overflow.
		if d.apiServer != nil {
			d.apiServer.BroadcastCapturePacket(pkt, link)
		}
	}

	panicked := true
	defer func() {
		if panicked {
			d.completeStandaloneCapture(c, errCaptureLoopPanicked)
		}
	}()
	err := d.captureRunner(ctx, c.engine, handler)
	panicked = false
	if ctx.Err() != nil {
		d.completeStandaloneCapture(c, nil)
		return
	}
	if err == nil {
		err = errCaptureLoopExited
	}
	d.completeStandaloneCapture(c, err)
}

func (d *Daemon) completeStandaloneCapture(session *standaloneCapture, terminalErr error) {
	d.mu.Lock()
	current := d.capture == session
	if current {
		session.stop()
		d.capture = nil
		if terminalErr != nil {
			d.captureLastError = terminalErr.Error()
		}
	}
	d.mu.Unlock()

	if !current {
		session.stop()
		return
	}
	if terminalErr != nil {
		logging.Errorf("standalone capture loop exited with error: %v", terminalErr)
	}
}

// StopCapture cancels the active standalone capture (if any) and closes
// its engine. Idempotent — calling with no active capture returns nil.
func (d *Daemon) StopCapture() error {
	d.mu.Lock()
	session := d.capture
	if session == nil {
		d.mu.Unlock()
		return nil
	}

	session.stop()
	d.capture = nil
	d.mu.Unlock()
	// Outside d.mu: the loop's completion takes it.
	stopWorkers(session.workers, "standalone capture")
	logging.Successf("✓ Standalone capture stopped on %s", session.iface)
	return nil
}

func (c *standaloneCapture) stop() {
	c.stopOnce.Do(func() {
		c.cancel()
		c.engine.Close()
	})
}

// GetCaptureStatus returns a snapshot of the capture session. Safe to
// call concurrently with the capture loop — the packet counter is
// atomic and the snapshot fields are read under the daemon mutex.
func (d *Daemon) GetCaptureStatus() api.CaptureStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if d.capture == nil {
		return api.CaptureStatus{Running: false, LastError: d.captureLastError}
	}
	// A failed Stats read leaves the loss counters at zero rather than
	// failing the status: the engine warns on its own, and a status that
	// errors is worse than one missing two counters.
	stats, _ := d.capture.engine.Stats()

	return api.CaptureStatus{
		Running:          true,
		Interface:        d.capture.iface,
		Filter:           d.capture.filter,
		StartedAt:        d.capture.startedAt.Format(time.RFC3339),
		Packets:          d.capture.packets.Load(),
		PacketsDropped:   stats.PacketsDropped,
		PacketsIfDropped: stats.PacketsIfDropped,
	}
}
