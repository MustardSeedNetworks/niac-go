package main

import (
	"errors"
	"os"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// addOpenCommand wires `niac open`, which the app-menu entry, Start Menu
// shortcut and NiAC.app run.
func addOpenCommand(root *cobra.Command) {
	root.AddCommand(&cobra.Command{
		Use:   "open",
		Short: "Open the running NIAC in the default browser",
		Long: `Find the NIAC running on this computer and open its page in the default
browser, on whichever port it bound (8445, or the next free port up to 8454).
Before the administrator account exists the page is first-run setup.

NIAC's entry in the app menu, Start Menu or Applications folder runs this.

From a terminal it reports what it found. From a menu, where printed output
goes unseen, it always opens the browser: at the running NIAC, or at NIAC's
default address, where the browser shows that the page cannot be reached or
that its certificate is not trusted.

Exit codes:
  0 - Opened, or printed the address when there is no browser to open it in
  1 - NIAC is not running, or the browser did not start
  2 - Could not tell: a service answered with a certificate this computer does
      not trust`,
		Example: `  # Open the web UI
  niac open`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			interactive := term.IsTerminal(int(os.Stdout.Fd()))
			return openExit(fleet.Launch(cmd.Context(), fleet.NIAC, "localhost",
				cmd.OutOrStdout(), interactive, openHints(runtime.GOOS)))
		},
	})
}

// openExit gives a failed launch the exit code `niac status` would: stopped and
// could-not-tell stay apart.
func openExit(err error) error {
	if errors.Is(err, fleet.ErrUnverified) {
		return withExitCode(exitCodeError, err)
	}

	return err
}

// openHints say how to start NIAC and trust its certificate on goos.
func openHints(goos string) fleet.Hints {
	switch goos {
	case "windows":
		return fleet.Hints{
			Start:     "Start the service from an elevated prompt with `niac service start`, then run `niac open` again.",
			InstallCA: "Trust NIAC's certificate with `niac install-ca` in an elevated prompt, then run `niac open` again.",
		}
	case "darwin":
		return fleet.Hints{
			Start:     "Start the service with `sudo launchctl kickstart system/com.niac`, then run `niac open` again.",
			InstallCA: "Trust NIAC's certificate with `sudo niac install-ca`, then run `niac open` again.",
		}
	default:
		return fleet.Hints{
			Start:     "Start the service with `sudo systemctl start niac`, then run `niac open` again.",
			InstallCA: "Trust NIAC's certificate with `sudo niac install-ca`, then run `niac open` again.",
		}
	}
}
