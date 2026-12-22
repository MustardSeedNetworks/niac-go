package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/spf13/cobra"
)

// The shortcuts run `niac open` with no arguments; anything more is refused
// before a browser is opened.
func TestOpenCommandRefusesArguments(t *testing.T) {
	root := &cobra.Command{Use: "niac", SilenceErrors: true, SilenceUsage: true}
	addOpenCommand(root)
	root.SetOut(io.Discard)
	root.SetArgs([]string{"open", "now"})
	if err := root.Execute(); err == nil {
		t.Fatal("open now succeeded, want an error")
	}
}

func TestOpenExitCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"opened", nil, 0},
		{"not running", fmt.Errorf("probe: %w", fleet.ErrNotRunning), 1},
		{"untrusted certificate", fmt.Errorf("probe: %w", fleet.ErrUnverified), 2},
		{"browser failed", errors.New("xdg-open: exit status 3"), 1},
	} {
		if got := exitCodeForError(openExit(tc.err)); got != tc.want {
			t.Errorf("%s: exit %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Each platform's hints name its own way to start NIAC and trust its
// certificate, and send the operator back to `niac open`.
func TestOpenHintsNameThePlatformsCommands(t *testing.T) {
	for goos, want := range map[string]fleet.Hints{
		"linux":   {Start: "`sudo systemctl start niac`", InstallCA: "`sudo niac install-ca`"},
		"darwin":  {Start: "`sudo launchctl kickstart system/com.niac`", InstallCA: "`sudo niac install-ca`"},
		"windows": {Start: "`niac service start`", InstallCA: "`niac install-ca` in an elevated prompt"},
	} {
		hints := openHints(goos)
		for _, h := range []struct{ got, want string }{
			{hints.Start, want.Start},
			{hints.InstallCA, want.InstallCA},
		} {
			if !strings.Contains(h.got, h.want) || !strings.HasSuffix(h.got, "then run `niac open` again.") {
				t.Errorf("%s: hint %q, want %q and the way back to niac open", goos, h.got, h.want)
			}
		}
	}
}
