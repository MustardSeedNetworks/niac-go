package main

import (
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// setupPort is the daemon's default HTTPS port, the one the first-run link
// names.
const setupPort = 8445

// installerSetupCLI is roots' installer side of first run over the installed
// service's data directory: where its setup code is and whether it has its
// administrator.
func installerSetupCLI() setupcode.CLI {
	dataDir, service := adminDataDir(), installedServiceDirs()
	return setupcode.CLI{
		Program: "niac",
		Port:    setupPort,
		Dir:     func() (string, error) { return account.DirsUnder(dataDir).Setup, nil },
		Claimed: setupComplete(dataDir),
		// The service refuses files here that an administrator's own account can open.
		// NIAC run by hand while no service is installed leaves such a certificate,
		// and a backup moved here from another folder keeps the access it had there.
		Repairs: []func() ([]string, error){
			func() ([]string, error) { return securedir.RestoreArchives(service.data, securedir.Options{}) },
			func() ([]string, error) { return httpserver.RestoreCertAccess(service.cert, securedir.Options{}) },
		},
	}
}

// addSetupInstallerCommands registers `niac setup link` and `niac setup
// reset`, which the packages run as root or LocalSystem (FR-F3). The flags are
// roots' own, so cobra passes the arguments through unparsed.
func addSetupInstallerCommands(setup *cobra.Command) {
	setup.AddCommand(&cobra.Command{
		Use:   "link [--open] [--wait DURATION] [--host HOST] [--port PORT]",
		Short: "Print or open the first-run link for the installed service",
		Long: `Print the first-run link, https://localhost:8445/setup#code=<code>, for the
installed service, reading its one-time setup code so the operator never has
to. With --open it shows the page in the browser of the user at the console
instead and prints no code. --wait gives a service that has just started time
to write its code. Run it as the account that can read the code: root, or an
elevated prompt on Windows.

Exit status: 0 done, 2 bad command line, 3 the administrator account already
exists (nothing to open), 4 no current code (the service is not running or its
code expired), 5 nobody is signed in at the console.`,
		Example: `  sudo niac setup link --wait 30s
  niac setup link --open --wait 60s   # elevated prompt on Windows`,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := installerSetupCLI().Link(cmd.Context(), cmd.OutOrStdout(), args)
			return withExitCode(setupcode.ExitCode(err), err)
		},
	})
	setup.AddCommand(&cobra.Command{
		Use:   "reset",
		Short: "Remove the installed service's setup-code directory",
		Long: `Remove the installed service's setup-code directory, so the service creates it
afresh, under its own account, when it next starts. The packages run it before
starting the service, which repairs a directory an earlier manual run left with
the wrong owner. The directory holds only the one-time setup code, which the
service replaces when it starts. On Windows it also restores the access of
archives in the data directory and of the certificate, which could be
open to another account that wrote them, as by hand.`,
		Example:            `  sudo niac setup reset`,
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := installerSetupCLI().Reset(cmd.Context(), cmd.OutOrStdout(), args)
			return withExitCode(setupcode.ExitCode(err), err)
		},
	})
}
