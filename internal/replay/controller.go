// Package replay provides a single implementation of the PCAP playback
// controller used by both the daemon (internal/daemon) and the legacy CLI's
// runtime services (cmd/niac). Before this package existed, both call sites
// kept their own copy of the same logic — the daemon's was a stub returning
// ErrReplayNotImplemented, which was the bug fixed in PR #491. Consolidating
// here means future fixes (cleanup-on-error semantics, scale-time bounds,
// etc.) can't drift between the two consumers.
package replay

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// Sentinel errors callers can match against with errors.Is.
var (
	// ErrEngineUnavailable means Start was called before a capture engine
	// was attached to the controller.
	ErrEngineUnavailable = errors.New("capture engine unavailable for replay")
	// ErrFileRequired means the request was missing a non-empty file path.
	ErrFileRequired = errors.New("pcap file path is required")
)

// Request describes one replay run.
type Request struct {
	File   string
	LoopMs int
	Scale  float64
	// RateMode paces the replay: "" / "timing" honors original inter-packet
	// timing (× Scale); "topspeed" sends back-to-back; "pps" holds Pps
	// packets/sec; "mbps" caps average throughput at MbpsCap. Pps/MbpsCap are
	// only read in their matching mode.
	RateMode string
	Pps      float64
	MbpsCap  float64
	// LoopCount bounds the number of replay passes (0 = unbounded when
	// LoopMs>0, single-shot otherwise; N>0 stops after N passes,
	// back-to-back when LoopMs==0).
	LoopCount int
	// BPFFilter replays only packets matching this tcpdump-style filter
	// (e.g. "udp port 53"); empty replays every packet.
	BPFFilter string
	// RootDir is the validated allow-listed directory File was resolved
	// under; playback opens File through an os.Root anchored here so no path
	// component can escape it.
	RootDir string
	// Uploaded marks File as a temp copy of uploaded data, deleted when the
	// replay is replaced or stopped.
	Uploaded bool
}

// State reports the current replay status.
type State struct {
	Running   bool
	File      string
	LoopMs    int
	Scale     float64
	RateMode  string
	Pps       float64
	MbpsCap   float64
	LoopCount int
	BPFFilter string
	StartedAt time.Time

	// Progress counters for the current (or most recent) replay iteration.
	// PacketsTotal/BytesTotal are 0 until the PCAP has been read;
	// PercentComplete is 0 whenever PacketsTotal is unknown.
	PacketsSent     uint64
	BytesSent       uint64
	PacketsTotal    uint64
	BytesTotal      uint64
	PercentComplete float64
	// Passes counts completed replay iterations across the run.
	Passes uint64
	// PacketsFiltered counts packets skipped by BPFFilter in the current pass.
	PacketsFiltered uint64
	// PacketsNotEthernet counts packets of the current pass that cannot go out
	// on an Ethernet wire and are left out.
	PacketsNotEthernet uint64
	// NextPacketMs is what is left of a long pause in the capture, else 0.
	NextPacketMs int64
	// DamagedAfter is how many packets could be read of a damaged file, else nil.
	DamagedAfter *int

	// Error is why the last replay ended before its last pass. Empty while one
	// runs, and after one that finished or was stopped.
	Error string
}

// Controller drives capture.PlaybackEngine for the API's ReplayManager
// interface. Concurrent-safe; methods serialise on a single internal mutex.
type Controller struct {
	engine     capture.PacketSender
	debugLevel int

	mu      sync.Mutex
	current *capture.PlaybackEngine // nil unless a replay is running
	state   State
	cleanup string // path to delete when the replay ends (uploaded files only)
}

// New returns a Controller bound to the given capture engine. debugLevel is
// passed through to each new PlaybackEngine instance.
func New(engine capture.PacketSender, debugLevel int) *Controller {
	return &Controller{engine: engine, debugLevel: debugLevel}
}

// Status returns the current replay state, including live progress counters
// read from the running capture.PlaybackEngine (if any).
func (c *Controller) Status() State {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.current != nil {
		c.readProgress()
	}
	return c.state
}

// readProgress copies the current engine's counters into the state.
func (c *Controller) readProgress() {
	progress := c.current.Progress()
	c.state.PacketsSent = progress.PacketsSent
	c.state.BytesSent = progress.BytesSent
	c.state.PacketsTotal = progress.TotalPackets
	c.state.BytesTotal = progress.TotalBytes
	c.state.PercentComplete = percentComplete(progress.PacketsSent, progress.TotalPackets)
	c.state.Passes = progress.Passes
	c.state.PacketsFiltered = progress.PacketsFiltered
	c.state.PacketsNotEthernet = progress.PacketsNotEthernet
	c.state.NextPacketMs = progress.NextPacketIn.Milliseconds()
	c.state.DamagedAfter = progress.DamagedAfter
}

// watch ends the replay in the state once player has ended by itself. A
// replay ended by Start or Stop is no longer current by the time watch sees it.
func (c *Controller) watch(player *capture.PlaybackEngine) {
	err := player.Wait()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.current == player {
		c.end(err)
	}
}

// end retires the current replay, keeping its last counters readable. The
// caller holds mu and has seen the engine finish.
func (c *Controller) end(err error) {
	c.readProgress()
	c.state.Running = false
	if err != nil {
		c.state.Error = err.Error()
	}
	c.current = nil
	c.cleanupTempFile()
}

// percentScale converts a fraction to a percentage; percentRoundingFactor
// rounds percentComplete's result to two decimal places.
const (
	percentScale           = 100
	percentRoundingFactor  = 100
	percentCompleteMaximum = 100
)

// percentComplete returns sent/total as a percentage in [0, 100], rounded to
// two decimal places. It returns 0 (which the API omits from its JSON) when
// total is unknown rather than fabricating a value.
func percentComplete(sent, total uint64) float64 {
	if total == 0 {
		return 0
	}
	pct := float64(sent) / float64(total) * percentScale
	if pct > percentCompleteMaximum {
		pct = percentCompleteMaximum
	}
	return math.Round(pct*percentRoundingFactor) / percentRoundingFactor
}

// Start begins PCAP replay with the given request. If a replay is already
// running it is stopped first. On error from the underlying engine, an
// uploaded temp file (req.Uploaded == true) is removed before returning.
func (c *Controller) Start(req Request) (State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.engine == nil {
		return c.state, ErrEngineUnavailable
	}
	if strings.TrimSpace(req.File) == "" {
		return c.state, ErrFileRequired
	}

	c.stopCurrent()

	cfg := &config.CapturePlayback{
		FileName:      req.File,
		RootDir:       req.RootDir,
		LoopTime:      req.LoopMs,
		ScaleTime:     req.Scale,
		RateMode:      config.RateMode(req.RateMode),
		PacketsPerSec: req.Pps,
		MbpsCap:       req.MbpsCap,
		LoopCount:     req.LoopCount,
		BPFFilter:     req.BPFFilter,
	}
	player := capture.NewPlaybackEngine(c.engine, cfg, c.debugLevel)
	if err := player.Start(); err != nil {
		if req.Uploaded {
			// Inline traversal guard so the file deletion is bounded for
			// static analysers; the upload handler placed req.File under a
			// vetted temp dir but the inline check keeps the sink explicit.
			cleaned := filepath.Clean(req.File)
			if !strings.Contains(cleaned, "..") {
				_ = os.Remove(cleaned)
			}
		}
		return c.state, fmt.Errorf("failed to start playback: %w", err)
	}

	c.current = player
	c.state = State{
		Running:   true,
		File:      req.File,
		LoopMs:    req.LoopMs,
		Scale:     req.Scale,
		RateMode:  req.RateMode,
		Pps:       req.Pps,
		MbpsCap:   req.MbpsCap,
		LoopCount: req.LoopCount,
		BPFFilter: req.BPFFilter,
		StartedAt: time.Now().UTC(),
	}
	if req.Uploaded {
		c.cleanup = req.File
	} else {
		c.cleanup = ""
	}
	go c.watch(player)

	return c.state, nil
}

// Stop halts the current PCAP replay (if any) and cleans up any uploaded
// temp file. Idempotent.
func (c *Controller) Stop() (State, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.stopCurrent()

	return c.state, nil
}

// stopCurrent stops the replay in progress, if there is one. The caller holds
// mu.
func (c *Controller) stopCurrent() {
	if c.current == nil {
		return
	}
	c.current.Stop()
	c.end(c.current.Wait())
}

func (c *Controller) cleanupTempFile() {
	if c.cleanup == "" {
		return
	}
	cleaned := filepath.Clean(c.cleanup)
	if !strings.Contains(cleaned, "..") {
		_ = os.Remove(cleaned)
	}
	c.cleanup = ""
}
