// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
)

// flagsSet is the set of flags a command line named, as RunE passes it.
func flagsSet(names []string) map[string]bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return set
}

func TestApplyUpdateFlags(t *testing.T) {
	tests := []struct {
		name    string
		start   update.Settings
		opts    updateOptions
		set     []string
		want    update.Settings
		wantErr error
	}{
		{
			name: "off", start: update.DefaultSettings(), opts: updateOptions{mode: "off"}, set: []string{"mode"},
			want: update.Settings{Mode: update.ModeOff},
		},
		{
			name: "check", start: update.Settings{Mode: update.ModeOff}, opts: updateOptions{mode: "check"},
			set: []string{"mode"}, want: update.Settings{Mode: update.ModeCheck},
		},
		{
			name: "automatic", start: update.DefaultSettings(), opts: updateOptions{mode: "automatic"},
			set: []string{"mode"}, want: update.Settings{Mode: update.ModeAutomatic},
		},
		{
			name: "source kept", start: update.Settings{Mode: update.ModeCheck, Source: "/srv/niac"},
			opts: updateOptions{mode: "off"}, set: []string{"mode"},
			want: update.Settings{Mode: update.ModeOff, Source: "/srv/niac"},
		},
		{
			name: "source set, mode kept", start: update.Settings{Mode: update.ModeAutomatic},
			opts: updateOptions{source: "/srv/niac"}, set: []string{"source"},
			want: update.Settings{Mode: update.ModeAutomatic, Source: "/srv/niac"},
		},
		{
			name: "on is not a mode", start: update.DefaultSettings(), opts: updateOptions{mode: "on"},
			set: []string{"mode"}, wantErr: update.ErrMode,
		},
		{
			name: "empty is not a mode", start: update.DefaultSettings(), opts: updateOptions{mode: ""},
			set: []string{"mode"}, wantErr: update.ErrMode,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := applyUpdateFlags(tt.start, tt.opts, flagsSet(tt.set))
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, tt.want)
			}
		})
	}
}

func TestDescribeUpdateSettings(t *testing.T) {
	tests := []struct {
		settings update.Settings
		want     string
	}{
		{update.Settings{Mode: update.ModeOff}, "Updates are off"},
		{update.Settings{Mode: update.ModeCheck}, "checks github and shows new releases"},
		{update.Settings{Mode: update.ModeAutomatic, Source: "/srv/niac"}, "checks /srv/niac and installs"},
	}
	for _, tt := range tests {
		t.Run(string(tt.settings.Mode), func(t *testing.T) {
			if got := describeUpdateSettings(tt.settings); !strings.Contains(got, tt.want) {
				t.Fatalf("describeUpdateSettings = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

// TestChangeUpdateSettingsOverAnUnreadableFile: an update.json saved before
// the update mode existed cannot be read. --mode replaces it; anything else
// says to give --mode rather than guessing one.
func TestChangeUpdateSettingsOverAnUnreadableFile(t *testing.T) {
	tests := []struct {
		name    string
		opts    updateOptions
		set     []string
		want    update.Settings
		wantErr string
	}{
		{
			name: "mode replaces it", opts: updateOptions{mode: "check"}, set: []string{"mode"},
			want: update.Settings{Mode: update.ModeCheck},
		},
		{
			name: "mode and source",
			opts: updateOptions{mode: "off", source: "/srv/niac"},
			set:  []string{"mode", "source"},
			want: update.Settings{Mode: update.ModeOff, Source: "/srv/niac"},
		},
		{
			name: "source alone needs a mode", opts: updateOptions{source: "/srv/niac"}, set: []string{"source"},
			wantErr: "--mode",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			old := []byte(`{"check":true,"automatic":true}`)
			if err := os.WriteFile(filepath.Join(dataDir, update.SettingsName), old, 0o600); err != nil {
				t.Fatal(err)
			}
			err := changeUpdateSettings(
				new(bytes.Buffer), slog.New(slog.DiscardHandler), dataDir, tt.opts, flagsSet(tt.set),
			)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, loadErr := update.LoadSettings(dataDir); loadErr != nil || got != tt.want {
				t.Fatalf("saved = %+v (%v), want %+v", got, loadErr, tt.want)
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
	for _, name := range []string{"mode", "source", "scheduled"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("update has no --%s", name)
		}
	}
	err = runUpdateCommand(context.Background(), new(bytes.Buffer), versionInfo{},
		updateOptions{scheduled: true, mode: "check"}, map[string]bool{"scheduled": true, "mode": true})
	if err == nil || !strings.Contains(err.Error(), "--scheduled takes no other flag") {
		t.Fatalf("--scheduled with --mode: %v", err)
	}
	for _, removed := range []string{"check", "automatic"} {
		if cmd.Flags().Lookup(removed) != nil {
			t.Errorf("update still has --%s; --mode replaced it", removed)
		}
	}
}

// scheduledRun runs the scheduled verb over dataDir and reports whether it
// went as far as running the updater, and which action it took: the request's,
// or "" for an automatic run with no request. The install stands in for
// Updater.Run: it answers ErrRunActive while a simulation holds the run lock,
// and otherwise takes the request under the lock.
func scheduledRun(t *testing.T, dataDir string, installErr error) (bool, update.Action, error) {
	t.Helper()
	ran := false
	var action update.Action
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
			ran = true
			req, _, err := update.TakeRequest(dataDir)
			action = req.Action
			return errors.Join(err, installErr)
		})
	return ran, action, err
}

func TestScheduledUpdate(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	off := update.Settings{Mode: update.ModeOff}
	check := update.Settings{Mode: update.ModeCheck}
	automatic := update.Settings{Mode: update.ModeAutomatic}
	tests := []struct {
		name          string
		settings      update.Settings
		request       update.Action
		runActive     bool
		wantRun       bool
		wantAction    update.Action
		wantRequest   bool
		wantNoAttempt bool
	}{
		{name: "off: nothing, no network", settings: off, wantNoAttempt: true},
		{
			name: "an install request with updates off is dropped", settings: off, request: update.ActionInstall,
			wantNoAttempt: true,
		},
		{name: "checking alone installs nothing", settings: check, wantNoAttempt: true},
		{
			name: "Install pressed", settings: check, request: update.ActionInstall, wantRun: true,
			wantAction: update.ActionInstall,
		},
		{name: "automatic", settings: automatic, wantRun: true},
		{
			name: "Install pressed during a simulation waits", settings: check,
			request: update.ActionInstall, runActive: true, wantRequest: true,
		},
		{name: "automatic during a simulation waits", settings: automatic, runActive: true},
		// A rollback makes no network request, so the update mode never holds it.
		{
			name: "rollback with updates off runs", settings: off, request: update.ActionRollback, wantRun: true,
			wantAction: update.ActionRollback,
		},
		{
			name: "rollback with checking runs", settings: check, request: update.ActionRollback, wantRun: true,
			wantAction: update.ActionRollback,
		},
		{
			name: "rollback during a simulation waits", settings: off,
			request: update.ActionRollback, runActive: true, wantRequest: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			var asked *update.Request
			if tt.request != "" {
				asked = &update.Request{
					Action:      tt.request,
					Trigger:     update.TriggerRequest,
					RequestedAt: at,
					By:          "admin",
				}
			}
			prepareScheduled(t, dataDir, tt.settings, asked, tt.runActive)
			ran, action, err := scheduledRun(t, dataDir, nil)
			if err != nil {
				t.Fatal(err)
			}
			if ran != tt.wantRun || action != tt.wantAction {
				t.Fatalf("ran = %v with %q, want %v with %q", ran, action, tt.wantRun, tt.wantAction)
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
// saved settings, a waiting request when asked is set, and a simulation
// holding the run lock until the test ends.
func prepareScheduled(
	t *testing.T, dataDir string, settings update.Settings, asked *update.Request, runActive bool,
) {
	t.Helper()
	if err := update.SaveSettings(dataDir, settings); err != nil {
		t.Fatal(err)
	}
	if asked != nil {
		if err := update.SaveRequest(dataDir, *asked); err != nil {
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

// TestScheduledUpdateIsQuietAboutNothingToInstall: a daily run that finds
// nothing newer, or only the release an administrator rolled back, is not a
// failure of the timer.
func TestScheduledUpdateIsQuietAboutNothingToInstall(t *testing.T) {
	dataDir := t.TempDir()
	if err := update.SaveSettings(dataDir, update.Settings{Mode: update.ModeAutomatic}); err != nil {
		t.Fatal(err)
	}
	for _, quiet := range []error{update.ErrNotNewer, update.ErrHeld} {
		if _, _, err := scheduledRun(t, dataDir, quiet); err != nil {
			t.Fatalf("%v: %v", quiet, err)
		}
	}
	failed := errors.New("verify niac_1.3.0_amd64.deb: bad signature")
	if _, _, err := scheduledRun(t, dataDir, failed); !errors.Is(err, failed) {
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
	if err := update.SaveRequest(
		dataDir,
		update.Request{Action: update.ActionInstall, Trigger: update.TriggerRequest, By: "admin"},
	); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runUpdater(
		t.Context(),
		slog.New(slog.DiscardHandler),
		dataDir,
		"1.2.3",
		"not a source",
	); err == nil {
		t.Fatal("runUpdater with an unusable source succeeded")
	}
	if _, pending, err := update.PendingRequest(dataDir); err != nil || pending {
		t.Fatalf("request pending = %v (err %v), want it taken", pending, err)
	}
}
