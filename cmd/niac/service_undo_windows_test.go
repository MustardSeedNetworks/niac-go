//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// A service that failed during an update waits for the updater, but not for ever,
// and not knowing is no reason to end.
func TestTheWindowsServiceWaitsForTheUndo(t *testing.T) {
	unfinished, unknown := update.ErrUnfinished, errors.New("the file is locked")
	for name, tt := range map[string]struct {
		stopAfter time.Duration
		// looks are the first answers. The last one is repeated.
		looks []error
		ends  time.Duration
		want  undoResult
	}{
		"the updater stops it":      {90 * time.Second, []error{unfinished}, 90 * time.Second, undoStopped},
		"a stop between two looks":  {1500 * time.Millisecond, []error{unfinished}, 1500 * time.Millisecond, undoStopped},
		"the update is finished":    {0, []error{unfinished, unfinished, nil}, 11 * time.Second, undoSettled},
		"there was no update":       {0, []error{nil}, 9 * time.Second, undoSettled},
		"one look says finished":    {0, []error{unfinished, nil, unfinished}, undoPatience, undoNeverCame},
		"no updater ever comes":     {0, []error{unfinished}, undoPatience, undoNeverCame},
		"it can never tell":         {0, []error{unknown}, undoPatience, undoNeverCame},
		"it cannot tell for a time": {0, []error{unfinished, unknown, unknown, nil}, 12 * time.Second, undoSettled},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if tt.stopAfter > 0 {
					time.AfterFunc(tt.stopAfter, cancel)
				}
				begun, next := time.Now(), 0
				got := waitForUndo(ctx, tt.looks[0], func() error {
					next = min(next+1, len(tt.looks)-1)
					return tt.looks[next]
				})
				if took := time.Since(begun); got != tt.want || took != tt.ends {
					t.Errorf("result %d after %v; want %d after %v", got, took, tt.want, tt.ends)
				}
			})
		})
	}
}

// seenLate is a context whose end select does not see: with the failure ready as
// well it takes either, and this makes it the failure every time.
type seenLate struct{ context.Context }

func (seenLate) Done() <-chan struct{} { return nil }

// The updater can stop the service while it is stopping itself. Its own stop can
// fail then, and an error would have the SCM start it again during the undo.
func TestTheWindowsServiceEndsCleanlyWhenItsOwnStopFails(t *testing.T) {
	refused := errors.New("the service cannot accept control messages at this time")
	ctx, cancel := context.WithCancel(t.Context())
	err := stopOwnService(seenLate{ctx}, func() error {
		cancel()
		return refused
	})
	if err != nil {
		t.Errorf("stopped by the updater as well: %v; want no error", err)
	}
	if err = stopOwnService(t.Context(), func() error { return refused }); !errors.Is(err, refused) {
		t.Errorf("a stop that failed by itself: %v; want %v", err, refused)
	}
}

// stuckDaemon was asked to restart and cannot stop in time.
type stuckDaemon struct{ restart chan struct{} }

func (d stuckDaemon) RestartRequested() <-chan struct{} { return d.restart }
func (stuckDaemon) ServeFailed() <-chan error           { return nil }
func (stuckDaemon) Shutdown(context.Context) error {
	return fmt.Errorf("%w: %w", daemon.ErrStillStopping, context.DeadlineExceeded)
}

// A restart inside the service would open the data directory while the old
// daemon still writes there. A second start here would answer that the lock is
// held, not that the daemon is still stopping.
func TestTheWindowsServiceEndsWhenItCannotStopInTime(t *testing.T) {
	isolateDataDir(t)
	lock, err := acquireInstanceLock()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	stuck := stuckDaemon{restart: make(chan struct{}, 1)}
	stuck.restart <- struct{}{}

	err = serveUntilStopped(t.Context(), versionInfo{}, nil, serviceDaemon{daemon: stuck, lock: lock})
	if !errors.Is(err, daemon.ErrStillStopping) {
		t.Errorf("the service ended with %v, want ErrStillStopping", err)
	}
	if _, held, probeErr := instance.Probe(daemon.DefaultDataDir()); probeErr != nil || !held {
		t.Errorf("the data directory is held = %v, %v; want it held to the end of the process", held, probeErr)
	}
}

func TestTheWindowsServiceSaysWhyItEnds(t *testing.T) {
	const none, unknown = "No update was finished", "could not tell"
	for _, last := range []error{update.ErrUnfinished, update.ErrDataInUse, update.ErrStateMixed} {
		if got := whyUndoNeverCame(last); !strings.Contains(got, none) || strings.Contains(got, unknown) {
			t.Errorf("%v: %q", last, got)
		}
	}
	got := whyUndoNeverCame(errors.New("the file is locked"))
	if strings.Contains(got, none) || !strings.Contains(got, unknown) || !strings.Contains(got, "the file is locked") {
		t.Errorf("a state that cannot be read: %q", got)
	}
}

// Anyone may make a folder beside the data directory, and one that looks like an
// update must not keep the service from ending.
func TestTheWindowsServiceIgnoresAnotherAccountsUpdate(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "NiAC")
	staging := filepath.Join(filepath.Dir(dataDir), ".niac-update-planted")
	for _, dir := range []string{dataDir, staging} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	attempt := []byte(`{"from":"0.161.0","to":"0.162.0"}`)
	if err := os.WriteFile(filepath.Join(staging, "attempt.json"), attempt, 0o600); err != nil {
		t.Fatal(err)
	}
	icacls := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "icacls", append([]string{staging}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("icacls %v: %v: %s", args, err, out)
		}
	}
	const administrators, guests = "*S-1-5-32-544", "*S-1-5-32-546"
	look := func() bool { return update.Unfinished(updatepolicy.Product(), dataDir, testDirOptions(t)) }

	icacls("/inheritance:r", "/grant:r", administrators+":(OI)(CI)F")
	icacls("/setowner", administrators, "/T")
	if !look() {
		t.Fatal("an administrator's update is not found, so this test would show nothing")
	}
	icacls("/setowner", guests, "/T")
	if look() {
		t.Error("another account's folder counts as an unfinished update")
	}
}
