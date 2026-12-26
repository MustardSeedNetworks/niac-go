package daemon

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// slowDisk makes every later write of d wait until the test lets it go on.
type slowDisk struct {
	writing chan struct{}
	resume  func()
}

func slowDown(t *testing.T, d *Daemon) *slowDisk {
	t.Helper()
	resumed := make(chan struct{})
	disk := &slowDisk{writing: make(chan struct{}, 1), resume: sync.OnceFunc(func() { close(resumed) })}
	t.Cleanup(disk.resume) // before the daemon's own cleanup, which would wait
	d.changes.Lock()
	defer d.changes.Unlock()
	d.writeState = func(directory, name string, data []byte) error {
		select {
		case disk.writing <- struct{}{}:
		default:
		}
		<-resumed
		return writeStateFile(directory, name, data)
	}
	return disk
}

func (s *slowDisk) waitForWrite(t *testing.T) {
	t.Helper()
	select {
	case <-s.writing:
	case <-time.After(10 * time.Second):
		t.Fatal("nothing was written")
	}
}

// answers returns the status, which must come while the disk is stuck.
func answers(t *testing.T, d *Daemon) api.SimulationStatus {
	t.Helper()
	status := make(chan api.SimulationStatus, 1)
	go func() { status <- d.GetStatus() }()
	select {
	case got := <-status:
		return got
	case <-time.After(10 * time.Second):
		t.Fatal("the status waits for the disk")
		return api.SimulationStatus{}
	}
}

func slowDiskDaemon(t *testing.T) *Daemon {
	t.Helper()
	t.Setenv(e2eDryRunEnv, "true")
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	return recoveryTestDaemon(t, filepath.Join(t.TempDir(), activeSimulationFileName))
}

func TestTheStatusAnswersWhileTheDiskIsSlow(t *testing.T) {
	d := slowDiskDaemon(t)
	for id, iface := range map[string]string{"one": "recovery0", "two": "recovery1"} {
		request := api.SimulationRequest{SessionID: id, Interface: iface, ConfigData: validRecoveryConfig}
		if err := d.StartSimulation(request); err != nil {
			t.Fatal(err)
		}
	}
	changes := []struct {
		name          string
		change        func() error
		during, after int
	}{
		// The last session's record is removed, not written, so one stays.
		{"stop", func() error { return d.StopSimulation("two") }, 2, 1},
		{"start", func() error {
			return d.StartSimulation(api.SimulationRequest{
				SessionID: "two", Interface: "recovery1", ConfigData: validRecoveryConfig,
			})
		}, 1, 2},
	}
	for _, test := range changes {
		disk := slowDown(t, d)
		done := make(chan error, 1)
		go func() { done <- test.change() }()
		disk.waitForWrite(t)

		if got := len(answers(t, d).Sessions); got != test.during {
			t.Errorf("%s: %d sessions while it is saved, want %d", test.name, got, test.during)
		}
		disk.resume()
		if err := <-done; err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if got := len(answers(t, d).Sessions); got != test.after {
			t.Errorf("%s: %d sessions afterwards, want %d", test.name, got, test.after)
		}
	}
}

// A shutdown must return in time, whether the slow write is its own or that of
// a start that came before, and close the run history once the write is through.
func TestAShutdownKeepsItsLimitWhileTheDiskIsSlow(t *testing.T) {
	request := api.SimulationRequest{Interface: "recovery0", ConfigData: validRecoveryConfig}
	for name, running := range map[string]bool{"a start is being saved": false, "a session is being saved": true} {
		t.Run(name, func(t *testing.T) {
			d := slowDiskDaemon(t)
			history := filepath.Join(t.TempDir(), "niac.db")
			var err error
			if d.storage, err = storage.Open(history, 0); err != nil {
				t.Fatal(err)
			}
			started := make(chan error, 1)
			var disk *slowDisk
			if running {
				started <- d.StartSimulation(request)
				disk = slowDown(t, d)
			} else {
				disk = slowDown(t, d)
				go func() { started <- d.StartSimulation(request) }()
				disk.waitForWrite(t)
			}

			if err = shutdownIn(t, d, 100*time.Millisecond); !errors.Is(err, ErrStillStopping) ||
				!errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Shutdown = %v, want ErrStillStopping at the deadline", err)
			}

			disk.resume()
			if err = <-started; err != nil {
				t.Fatal(err)
			}
			waitUntilClosed(t, history)
			if state, readErr := readRecoveryState(d.cfg.RecoveryPath); readErr != nil || len(state.Sessions) != 1 {
				t.Errorf("saved sessions = %+v, %v; want the one that ran", state.Sessions, readErr)
			}
		})
	}
}

// What waits behind a slow change when the shutdown begins must not start, and
// save, a session in a daemon that is ending.
func TestNothingStartsOnceAShutdownHasBegun(t *testing.T) {
	d := slowDiskDaemon(t)
	disk := slowDown(t, d)
	start := func(id, iface string) <-chan error {
		done := make(chan error, 1)
		go func() {
			done <- d.StartSimulation(api.SimulationRequest{
				SessionID: id, Interface: iface, ConfigData: validRecoveryConfig,
			})
		}()
		return done
	}
	first := start("first", "recovery0")
	disk.waitForWrite(t)
	waiting := start("waiting", "recovery1")
	capturing := make(chan error, 1)
	go func() { capturing <- d.StartCapture(api.CaptureRequest{Interface: "recovery1"}) }()

	if err := shutdownIn(t, d, 100*time.Millisecond); !errors.Is(err, ErrStillStopping) {
		t.Errorf("Shutdown = %v, want ErrStillStopping", err)
	}
	disk.resume()
	if err := <-first; err != nil {
		t.Errorf("the start that was being saved: %v", err)
	}
	for name, done := range map[string]<-chan error{"start": waiting, "capture": capturing} {
		if refusal, ok := apierr.As(<-done); !ok || refusal.Message != errStopping.Message {
			t.Errorf("the waiting %s: %v, want %v", name, refusal, errStopping)
		}
	}
	d.changes.Lock()
	defer d.changes.Unlock()
	state, err := readRecoveryState(d.cfg.RecoveryPath)
	if err != nil || len(state.Sessions) != 1 || state.Sessions[0].Request.SessionID != "first" {
		t.Errorf("saved sessions = %+v, %v; want only the first", state.Sessions, err)
	}
}

func shutdownIn(t *testing.T, d *Daemon, limit time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- d.Shutdown(ctx) }()
	select {
	case err := <-stopped:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the shutdown waits for the disk past its limit")
		return nil
	}
}

func waitUntilClosed(t *testing.T, history string) {
	t.Helper()
	var err error
	for range 10 { // each waits a second for whoever has the file
		var reopened *storage.Storage
		if reopened, err = storage.Open(history, 0); err == nil {
			_ = reopened.Close()
			return
		}
	}
	t.Fatalf("the run history was not closed: %v", err)
}
