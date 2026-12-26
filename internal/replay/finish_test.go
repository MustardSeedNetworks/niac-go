package replay_test

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/replay"
)

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func start(t *testing.T, c *replay.Controller, req replay.Request) {
	t.Helper()
	state, err := c.Start(req)
	if err != nil {
		t.Fatalf("Start() = %v", err)
	}
	if !state.Running {
		t.Fatal("Start() returned a replay that is not running")
	}
}

func assertRemoved(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("uploaded capture is still there: %v", err)
	}
}

// TestStatusAfterReplayEndsByItself covers #3678: a replay with a last pass
// reported itself as running until somebody pressed Stop.
func TestStatusAfterReplayEndsByItself(t *testing.T) {
	const packets = 5
	for name, req := range map[string]replay.Request{
		"played once":    {},
		"counted passes": {LoopCount: 2},
		"with interval":  {LoopCount: 2, LoopMs: 1},
	} {
		t.Run(name, func(t *testing.T) {
			c := replay.New(&recordingSender{}, 0)
			req.File, req.RateMode, req.Uploaded = writeTestPCAP(t, packets), string(config.RateTopspeed), true
			start(t, c, req)
			waitUntil(t, "the replay to end", func() bool { return !c.Status().Running })

			state := c.Status()
			if state.PacketsSent != packets || state.PacketsTotal != packets || state.PercentComplete != 100 {
				t.Errorf("counters of the finished replay = %+v", state)
			}
			if want := uint64(max(1, req.LoopCount)); state.Passes != want || state.Error != "" {
				t.Errorf("passes = %d, error = %q, want %d and none", state.Passes, state.Error, want)
			}
			assertRemoved(t, req.File)

			req.File = writeTestPCAP(t, packets)
			start(t, c, req)
			if _, err := c.Stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestStatusAfterStop(t *testing.T) {
	sender := &recordingSender{}
	c := replay.New(sender, 0)
	file := writeTestPCAP(t, 5)
	// One frame at once, the next after a minute: Stop lands inside the pass.
	start(t, c, replay.Request{File: file, RateMode: string(config.RatePPS), Pps: 1.0 / 60, Uploaded: true})
	waitUntil(t, "the first frame", func() bool { return c.Status().PacketsSent == 1 })
	if !c.Status().Running {
		t.Fatal("not running in the middle of a pass")
	}

	state, err := c.Stop()
	if err != nil {
		t.Fatal(err)
	}
	if state.Running || state.Error != "" || state.PacketsSent != 1 {
		t.Errorf("state after Stop = %+v, want ended with the one frame counted", state)
	}
	if state.Passes != 0 || state.PercentComplete != 0 {
		t.Errorf("an interrupted pass is reported as complete: %+v", state)
	}
	assertRemoved(t, file)
}

func TestStatusAfterReplayFails(t *testing.T) {
	sender := &recordingSender{}
	c := replay.New(sender, 0)
	file := writeTestPCAP(t, 2)
	start(t, c, replay.Request{File: file, RateMode: string(config.RateTopspeed), LoopMs: 20})
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the replay to end", func() bool { return !c.Status().Running })

	if state := c.Status(); !strings.Contains(state.Error, file) {
		t.Errorf("error = %q, want the capture that went missing named", state.Error)
	}

	// The next replay starts with a clean slate.
	start(t, c, replay.Request{File: writeTestPCAP(t, 2), RateMode: string(config.RateTopspeed), LoopMs: 60_000})
	if state := c.Status(); state.Error != "" || !state.Running {
		t.Errorf("state of the next replay = %+v", state)
	}
	if _, err := c.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStatusNamesADamagedFile(t *testing.T) {
	path := writeTestPCAP(t, 3)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(path, info.Size()-1); err != nil {
		t.Fatal(err)
	}
	c := replay.New(&recordingSender{}, 0)
	start(t, c, replay.Request{File: path, RateMode: string(config.RateTopspeed)})
	waitUntil(t, "the replay to end", func() bool { return !c.Status().Running })
	state := c.Status()
	if state.DamagedAfter == nil || *state.DamagedAfter != 2 || state.PacketsSent != 2 {
		t.Errorf("damaged after = %v, sent = %d, want 2 and 2", state.DamagedAfter, state.PacketsSent)
	}
}
