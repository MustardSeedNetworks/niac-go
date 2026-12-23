// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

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

// The verb hands every flag it was given to roots, which refuses a bad command
// line before it looks at the privilege: an empty value counts as given.
func TestUpdateCommandFlags(t *testing.T) {
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(t.TempDir(), "library"))
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"scheduled with a mode", []string{"--scheduled", "--mode", "check"}, "--scheduled takes no other flag"},
		{"scheduled with a source", []string{"--scheduled", "--source", "github"}, "--scheduled takes no other flag"},
		{"not a mode", []string{"--mode", "on"}, "--mode"},
		{"empty mode", []string{"--mode", ""}, "--mode"},
		{"not a source", []string{"--source", "releases"}, "--source"},
		{"the mode's old flags", []string{"--automatic"}, "unknown flag"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := runUpdateVerb(t, tt.args...); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("niac update %q = %v, want it to mention %q", tt.args, err, tt.want)
			}
		})
	}
}

func TestUpdateCommandNeedsPrivilege(t *testing.T) {
	if update.Privileged() {
		t.Skip("running privileged: the verb would change this host")
	}
	dataDir := filepath.Join(t.TempDir(), "data")
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(dataDir, "library"))
	if err := runUpdateVerb(t, "--mode", "off"); err == nil || !strings.Contains(err.Error(), "run this as root") {
		t.Fatalf("niac update --mode off = %v, want the privilege refusal", err)
	}
	if _, err := os.Lstat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("a refused run touched the data directory: %v", err)
	}
}

func runUpdateVerb(t *testing.T, args ...string) error {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(io.Discard)
	addUpdateCommand(root, versionInfo{version: "1.2.3"})
	root.SetArgs(append([]string{updateCommandName}, args...))
	return root.ExecuteContext(t.Context())
}

// The update lives beside the packages that own these directories and names them
// itself. One that is renamed must not go back with a rollback unnoticed.
func TestRollbackKeepsTheAccountDirectories(t *testing.T) {
	kept := updatepolicy.Product().KeepOnRollback
	dirs := account.DirsUnder("data")
	for _, dir := range []string{dirs.Store, dirs.Setup, dirs.Recovery} {
		if !slices.Contains(kept, filepath.Base(dir)) {
			t.Errorf("a rollback replaces %s; kept are %v", dir, kept)
		}
	}
}

// The package scripts refuse a removal on statuses 3 and 4 alone, so nothing else
// `update` ends with may be either. `setup` has a 3 and a 4 of its own, which must
// not come out here.
func TestUpdateStatusTellsAnUnfinishedUpdate(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: finish it", update.ErrUnfinished), 3},
		{fmt.Errorf("%w: damaged", update.ErrCannotTell), 4},
		{errors.New("no space left"), 1},
		{errors.New("unknown flag: --unfinished"), exitUsage},
		{setupcode.ErrAlreadySetUp, 1},
		{setupcode.ErrNoFreshCode, 1},
		{nil, 0},
	} {
		if got := exitCodeForError(updateStatus(tc.err)); got != tc.want {
			t.Errorf("%v ends with status %d, want %d", tc.err, got, tc.want)
		}
	}
	for _, code := range []int{exitCodeNotRunning, exitCodeError, exitUsage, exitNeedsOperator} {
		if code == update.ExitUnfinished || code == update.ExitCannotTell {
			t.Errorf("status %d is taken by --unfinished", code)
		}
	}
}
