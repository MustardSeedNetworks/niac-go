package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/instance"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

type setupOptions struct {
	username      string
	dataDir       string
	generate      bool
	passwordStdin bool
}

// addSetupCommand registers `niac setup`, the headless way to create the
// administrator account: for a host nobody will open a browser on, or a
// provisioning script. It writes the same credential store the setup page
// does, holding the single-instance lock so it cannot race a running daemon.
func addSetupCommand(root *cobra.Command) {
	opts := setupOptions{username: account.DefaultUsername, dataDir: "", generate: false, passwordStdin: false}

	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Create the administrator account without the web setup page",
		Long: `Create the administrator account for the web UI from the command line.

A new daemon has no account and no default password. It writes a one-time
setup code to a file only its service account can read and asks for it on the
setup page. This command is the headless alternative: run it on the daemon's
host, as the account the daemon runs as, while the daemon is stopped.

Exactly one password source is required:
  --generate-password  generate a strong password and print it once
  --password-stdin     read the password from the first line of standard input

The password must pass the same policy as the setup page (at least 12
characters, not easily guessed). It is never checked against an online breach
list. Once an account exists this command refuses; reset a forgotten password
with the recovery file described in docs/DEPLOYMENT.md.`,
		Args: cobra.NoArgs,
		Example: `  # Packaged Linux service (runs as niac; data in /var/lib/niac/.niac)
  sudo systemctl stop niac
  sudo -u niac niac setup --data-dir /var/lib/niac/.niac --generate-password
  sudo systemctl start niac

  # macOS package (data in /usr/local/niac/.niac, runs as root)
  sudo launchctl unload /Library/LaunchDaemons/com.niac.plist
  sudo /usr/local/niac/niac setup --data-dir /usr/local/niac/.niac --generate-password
  sudo launchctl load -w /Library/LaunchDaemons/com.niac.plist

  # From a secret store, with a chosen username
  printf '%s\n' "$NIAC_ADMIN_PASSWORD" | niac setup --username ops --password-stdin`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSetup(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.username, "username", opts.username, "Administrator username")
	cmd.Flags().StringVar(&opts.dataDir, "data-dir", "",
		"NIAC data directory (default: the one `niac daemon` uses when run by this user)")
	cmd.Flags().BoolVar(&opts.generate, "generate-password", false, "Generate a strong password and print it once")
	cmd.Flags().BoolVar(&opts.passwordStdin, "password-stdin", false,
		"Read the password from the first line of standard input")
	cmd.MarkFlagsMutuallyExclusive("generate-password", "password-stdin")
	cmd.MarkFlagsOneRequired("generate-password", "password-stdin")
	root.AddCommand(cmd)
}

func runSetup(cmd *cobra.Command, opts setupOptions) error {
	dataDir := opts.dataDir
	if dataDir == "" {
		dataDir = daemon.DefaultDataDir()
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create the data directory: %w", err)
	}
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return fmt.Errorf("resolve the process identity: %w", err)
	}
	if dataDir, err = securedir.Canonical(dataDir, trust); err != nil {
		return fmt.Errorf("resolve the data directory: %w", err)
	}
	lock, err := instance.Acquire(dataDir)
	if err != nil {
		if _, held := errors.AsType[*instance.HeldError](err); held {
			return fmt.Errorf("%w: stop the daemon before running `niac setup`", err)
		}
		return err
	}
	defer func() { _ = lock.Release() }()

	var plaintext string
	if opts.generate {
		plaintext, err = setupcode.GeneratePassword()
	} else {
		plaintext, err = setupcode.ReadPassword(cmd.InOrStdin())
	}
	if err != nil {
		return err
	}
	hash, err := account.HashPassword(cmd.Context(), opts.username, plaintext)
	if err != nil {
		return err
	}

	dirs := account.DirsUnder(dataDir)
	store, err := credstore.Open(dirs.Store, credstore.Options{Trust: trust})
	if err != nil {
		return fmt.Errorf("open the credential store: %w", err)
	}
	if err = account.Claim(store, opts.username, hash); err != nil {
		if errors.Is(err, account.ErrClaimed) {
			return fmt.Errorf("%w; reset a forgotten password with the recovery file instead", err)
		}
		return err
	}
	// Opening the setup code directory removes a code an earlier daemon left;
	// it can no longer claim anything.
	if _, err = setupcode.New(
		dirs.Setup,
		setupcode.DefaultTTL,
		setupcode.Options{Trust: trust, FileName: ""},
	); err != nil {
		return fmt.Errorf("clear the setup code: %w", err)
	}

	out := cmd.OutOrStdout()
	if _, err = fmt.Fprintf(out, "Administrator account %q created in %s.\n", opts.username, dataDir); err != nil {
		return err
	}
	if opts.generate {
		_, err = fmt.Fprintf(out, "Password (shown once, store it now): %s\n", plaintext)
	}
	return err
}
