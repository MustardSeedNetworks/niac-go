package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
)

type setupOptions struct {
	username      string
	dataDir       string
	updates       string
	generate      bool
	passwordStdin bool
}

// addSetupCommand registers `niac setup`, the headless way to create the
// administrator account: for a host nobody will open a browser on, or a
// provisioning script. It writes the same credential store the setup page
// does, holding the single-instance lock so it cannot race a running daemon.
func addSetupCommand(root *cobra.Command) {
	opts := setupOptions{
		username:      setupcode.DefaultUsername,
		dataDir:       "",
		updates:       string(setupcode.UpdatesOn),
		generate:      false,
		passwordStdin: false,
	}

	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Create the administrator account without the web setup page",
		Long: `Create the administrator account for the web UI from the command line.

A new daemon has no account and no default password. It writes a one-time
setup code to a file only its service account can read and asks for it on the
setup page. This command is the headless alternative: run it on the daemon's
host with sudo, or as the account the daemon runs as, while the daemon is
stopped.

Exactly one password source is required:
  --generate-password  generate a strong password and print it once
  --password-stdin     read the password from the first line of standard input

--updates takes the choice the setup page asks for: "on" (the default) lets
NIAC look for new releases and show them in Settings; "off" makes no update
request at all, for an air-gapped network. Change it later in Settings or
with "niac update --mode".

The password must pass the same policy as the setup page (at least 12
characters, not easily guessed). It is never checked against an online breach
list. Once an account exists this command refuses; reset a forgotten password
with the recovery file described in docs/DEPLOYMENT.md.`,
		Args: cobra.NoArgs,
		Example: `  # Packaged Linux service (runs as niac; data in /var/lib/niac/.niac)
  sudo systemctl stop niac
  sudo niac setup --generate-password
  sudo systemctl start niac

  # macOS package (data in /usr/local/niac/.niac, runs as root)
  sudo launchctl unload /Library/LaunchDaemons/com.niac.plist
  sudo niac setup --generate-password
  sudo launchctl load -w /Library/LaunchDaemons/com.niac.plist

  # From a secret store, with a chosen username, on an air-gapped network
  printf '%s\n' "$NIAC_ADMIN_PASSWORD" | niac setup --username ops --password-stdin --updates off`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSetup(cmd, opts)
		},
	}
	cmd.Flags().StringVar(&opts.username, "username", opts.username, "Administrator username")
	cmd.Flags().StringVar(&opts.dataDir, "data-dir", "",
		"NIAC data directory (default: the installed service's, else the one `niac daemon` uses for this user)")
	cmd.Flags().StringVar(&opts.updates, "updates", opts.updates,
		`Look for new releases ("on") or make no update request ("off")`)
	cmd.Flags().BoolVar(&opts.generate, "generate-password", false, "Generate a strong password and print it once")
	cmd.Flags().BoolVar(&opts.passwordStdin, "password-stdin", false,
		"Read the password from the first line of standard input")
	cmd.MarkFlagsMutuallyExclusive("generate-password", "password-stdin")
	cmd.MarkFlagsOneRequired("generate-password", "password-stdin")
	addSetupInstallerCommands(cmd)
	root.AddCommand(cmd)
}

// setupDataDir is the data directory setup works in: the named one, or the
// daemon's.
func setupDataDir(named string) (string, error) {
	if named != "" {
		return named, nil
	}
	dataDir := adminDataDir()
	return dataDir, checkAccountPlace(dataDir)
}

func runSetup(cmd *cobra.Command, opts setupOptions) error {
	updates := setupcode.Updates(opts.updates)
	if err := updates.Validate(); err != nil {
		return fmt.Errorf("--updates: %w", err)
	}
	dataDir, err := setupDataDir(opts.dataDir)
	if err != nil {
		return err
	}
	if err = checkForChange(dataDir); err != nil {
		if _, held := errors.AsType[*instance.HeldError](err); held {
			return fmt.Errorf("%w: stop the daemon before running `niac setup`", err)
		}
		return err
	}
	if err = actAsOwner(dataDir); err != nil {
		return err
	}
	if err = os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create the data directory: %w", err)
	}
	trust, err := setupTrust(dataDir, libraryroot.WindowsServiceDir(), credstore.ProcessTrust)
	if err != nil {
		return fmt.Errorf("resolve the process identity: %w", err)
	}
	if dataDir, err = securedir.Canonical(dataDir, trust); err != nil {
		return fmt.Errorf("resolve the data directory: %w", err)
	}
	release, err := holdForChange(dataDir)
	if err != nil {
		return err
	}
	defer release()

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
	codes, err := setupcode.New(
		dirs.Setup,
		setupcode.DefaultTTL,
		setupcode.Options{Trust: trust, FileName: ""},
	)
	if err != nil {
		return fmt.Errorf("clear the setup code: %w", err)
	}
	if err = claimWithUpdateChoice(store, codes, dataDir, opts.username, hash, updates); err != nil {
		return err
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

// claimWithUpdateChoice removes the setup code an earlier daemon left, saves the
// update choice, then claims the store. The order matters: a failure to remove
// the code after the claim would leave an account whose generated password was
// never shown, and a missing update.json reads as updates on, so a claim before
// the save would let an Off install call out until the choice landed. A store
// already claimed is refused before all that, so a repeated setup never rewrites
// the choice of an install already set up.
func claimWithUpdateChoice(
	store *credstore.Store, codes *setupcode.Manager, dataDir, username, hash string, updates setupcode.Updates,
) error {
	_, err := store.Account()
	if err == nil {
		err = credstore.ErrClaimed
	} else if errors.Is(err, credstore.ErrUnclaimed) {
		if err = codes.Prepare(); err != nil {
			return fmt.Errorf("clear the setup code: %w", err)
		}
		if err = update.SaveSetupChoice(dataDir, updates); err != nil {
			return fmt.Errorf("save the update choice: %w", err)
		}
		err = store.Claim(username, hash)
	}
	if errors.Is(err, credstore.ErrClaimed) {
		return fmt.Errorf("the administrator account is already set up; "+
			"reset a forgotten password with the recovery file instead: %w", err)
	}
	return err
}

// setupTrust is the trust the daemon that reads dataDir checks it with, which
// is what the credential store has to be written under. The Windows service
// runs as SYSTEM and trusts SYSTEM and Administrators only, so a setup run from
// an elevated prompt must not add its own account to the files it writes: the
// service would refuse them and never start (#3489). An elevated administrator
// writes them owned by Administrators instead. Any other data directory belongs
// to a daemon running as this process's own identity. serviceDir is set only on
// Windows, whose paths compare without regard to case.
func setupTrust(
	dataDir, serviceDir string,
	processTrust func() (securedir.Options, error),
) (securedir.Options, error) {
	if serviceDir != "" && strings.EqualFold(filepath.Clean(dataDir), filepath.Clean(serviceDir)) {
		return securedir.Options{}, nil
	}
	return processTrust()
}
