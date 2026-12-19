// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
)

func TestApplyUpdateFlags(t *testing.T) {
	tests := []struct {
		name    string
		start   update.Settings
		opts    updateOptions
		set     []string
		want    update.Settings
		wantErr string
	}{
		{
			name: "check on", opts: updateOptions{check: "on"}, set: []string{"check"},
			want: update.Settings{Check: true},
		},
		{
			name: "both on", opts: updateOptions{check: "on", automatic: "on"}, set: []string{"check", "automatic"},
			want: update.Settings{Check: true, Automatic: true},
		},
		{
			name: "check off turns automatic off", start: update.Settings{Check: true, Automatic: true},
			opts: updateOptions{check: "off"}, set: []string{"check"}, want: update.Settings{},
		},
		{
			name: "automatic needs check", opts: updateOptions{automatic: "on"}, set: []string{"automatic"},
			wantErr: "--check on",
		},
		{
			name: "automatic on with check saved", start: update.Settings{Check: true},
			opts: updateOptions{automatic: "on"}, set: []string{"automatic"},
			want: update.Settings{Check: true, Automatic: true},
		},
		{
			name: "source kept", start: update.Settings{Source: "/srv/niac"}, opts: updateOptions{check: "on"},
			set: []string{"check"}, want: update.Settings{Check: true, Source: "/srv/niac"},
		},
		{
			name: "source set", opts: updateOptions{check: "on", source: "/srv/niac"}, set: []string{"check", "source"},
			want: update.Settings{Check: true, Source: "/srv/niac"},
		},
		{name: "not on or off", opts: updateOptions{check: "yes"}, set: []string{"check"}, wantErr: `"on" or "off"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := map[string]bool{}
			for _, name := range tt.set {
				set[name] = true
			}
			got, err := applyUpdateFlags(tt.start, tt.opts, set)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %s", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, tt.want)
			}
		})
	}
}

func TestUpdateCommandFlags(t *testing.T) {
	root := &cobra.Command{Use: "niac"}
	addUpdateCommand(root, versionInfo{version: "1.2.3"})
	cmd, _, err := root.Find([]string{"update"})
	if err != nil || cmd.Name() != "update" {
		t.Fatalf("update not registered: %v", err)
	}
	for _, name := range []string{"check", "automatic", "source", "scheduled"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("update has no --%s", name)
		}
	}
	err = runUpdateCommand(context.Background(), new(bytes.Buffer), versionInfo{},
		updateOptions{scheduled: true, check: "on"}, map[string]bool{"scheduled": true, "check": true})
	if err == nil || !strings.Contains(err.Error(), "--scheduled takes no other flag") {
		t.Fatalf("--scheduled with --check: %v", err)
	}
}

// scheduledRun runs the scheduled verb over dataDir and reports whether it
// went as far as installing, which is the first step that touches the
// network. The install stands in for Updater.Run: it answers ErrRunActive
// while a simulation holds the run lock, and otherwise takes the request
// under the lock.
func scheduledRun(t *testing.T, dataDir string, installErr error) (bool, error) {
	t.Helper()
	installed := false
	err := scheduledUpdate(context.Background(), slog.New(slog.DiscardHandler), dataDir,
		func() (bool, error) { return true, nil },
		func(string) error {
			release, err := update.NewRunGuard(dataDir).Acquire()
			if errors.Is(err, update.ErrRunLockHeld) {
				return update.ErrRunActive
			}
			if err != nil {
				return err
			}
			defer release()
			installed = true
			_, _, err = update.TakeRequest(dataDir)
			return errors.Join(err, installErr)
		})
	return installed, err
}

func TestScheduledUpdate(t *testing.T) {
	asked := update.Request{RequestedAt: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC), By: "admin"}
	tests := []struct {
		name          string
		settings      update.Settings
		request       bool
		runActive     bool
		wantInstall   bool
		wantRequest   bool
		wantNoAttempt bool
	}{
		{name: "both off: nothing, no network", wantNoAttempt: true},
		{name: "a request with checking off is dropped", request: true, wantNoAttempt: true},
		{name: "checking alone installs nothing", settings: update.Settings{Check: true}, wantNoAttempt: true},
		{name: "Install pressed", settings: update.Settings{Check: true}, request: true, wantInstall: true},
		{name: "automatic", settings: update.Settings{Check: true, Automatic: true}, wantInstall: true},
		{
			name: "Install pressed during a simulation waits", settings: update.Settings{Check: true},
			request: true, runActive: true, wantRequest: true,
		},
		{
			name: "automatic during a simulation waits", settings: update.Settings{Check: true, Automatic: true},
			runActive: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			prepareScheduled(t, dataDir, tt.settings, tt.request, tt.runActive, asked)
			installed, err := scheduledRun(t, dataDir, nil)
			if err != nil {
				t.Fatal(err)
			}
			if installed != tt.wantInstall {
				t.Fatalf("installed = %v, want %v", installed, tt.wantInstall)
			}
			if _, pending, _ := update.PendingRequest(dataDir); pending != tt.wantRequest {
				t.Fatalf("request pending = %v, want %v", pending, tt.wantRequest)
			}
			assertNoAttempt(t, dataDir, tt.wantNoAttempt)
		})
	}
}

// assertNoAttempt checks that a scheduled run with nothing due recorded no
// attempt.
func assertNoAttempt(t *testing.T, dataDir string, wantNoAttempt bool) {
	t.Helper()
	status, attempted, err := update.LoadStatus(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if wantNoAttempt && attempted {
		t.Fatalf("nothing was due, yet the attempt %+v was recorded", status)
	}
}

// prepareScheduled lays out the data directory one scheduled run finds: the
// saved settings, a waiting Install request, and a simulation holding the run
// lock until the test ends.
func prepareScheduled(
	t *testing.T, dataDir string, settings update.Settings, request, runActive bool, asked update.Request,
) {
	t.Helper()
	if err := update.SaveSettings(dataDir, settings); err != nil {
		t.Fatal(err)
	}
	if request {
		if err := update.SaveRequest(dataDir, asked); err != nil {
			t.Fatal(err)
		}
	}
	if runActive {
		release, err := update.NewRunGuard(dataDir).Acquire()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
	}
}

// TestScheduledUpdateIsQuietAboutANothingNewerResult: a daily run that finds
// nothing newer is not a failure of the timer.
func TestScheduledUpdateIsQuietAboutANothingNewerResult(t *testing.T) {
	dataDir := t.TempDir()
	if err := update.SaveSettings(dataDir, update.Settings{Check: true, Automatic: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduledRun(t, dataDir, update.ErrNotNewer); err != nil {
		t.Fatalf("nothing newer: %v", err)
	}
	failed := errors.New("verify niac_1.3.0_amd64.deb: bad signature")
	if _, err := scheduledRun(t, dataDir, failed); !errors.Is(err, failed) {
		t.Fatalf("a failed install must fail the run: %v", err)
	}
}

func TestCheckBuild(t *testing.T) {
	if err := checkBuild("1.3.0", "v1.3.0", "abc"); err != nil {
		t.Fatal(err)
	}
	if err := checkBuild("1.3.0", "1.2.3", "abc"); err == nil {
		t.Fatal("the old version must not pass")
	}
	if err := checkBuild("1.3.0", "1.3.0", ""); err == nil {
		t.Fatal("a build without the UI must not pass")
	}
}

// TestRunUpdaterSetupFailureTakesTheRequest: the updater takes the request
// under the run lock; a failure before it gets there must take it too, or the
// request would outlive the attempt that answered it.
func TestRunUpdaterSetupFailureTakesTheRequest(t *testing.T) {
	dataDir := t.TempDir()
	if err := update.SaveRequest(dataDir, update.Request{By: "admin"}); err != nil {
		t.Fatal(err)
	}
	if _, err := runUpdater(t.Context(), slog.New(slog.DiscardHandler), dataDir, "1.2.3", "not a source"); err == nil {
		t.Fatal("runUpdater with an unusable source succeeded")
	}
	if _, pending, err := update.PendingRequest(dataDir); err != nil || pending {
		t.Fatalf("request pending = %v (err %v), want it taken", pending, err)
	}
}
