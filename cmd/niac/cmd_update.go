// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// updateCommandName is the verb the update triggers run.
const updateCommandName = "update"

// addUpdateCommand registers `niac update` (ADR 0012).
func addUpdateCommand(root *cobra.Command, info versionInfo) {
	var (
		args update.Args
		mode string
	)
	cmd := &cobra.Command{
		Use:   updateCommandName,
		Short: "Install the newest NIAC release in place, or set the update mode",
		Long: `Install the newest NIAC release in place, or set the update mode. Run it
as root (Administrator on Windows).

NIAC makes no update request before first-run setup is complete; setup asks
whether updates are on (check) or off. Afterwards --mode sets one of:
  off         no update request at all: the air-gapped choice
  check       the daemon looks for a newer release every 6 hours and
              Settings > About shows it, with an Install button (the default)
  automatic   as check, and the daily update timer also installs a newer
              release unattended

Every release is verified offline against its signature, checksum and build
provenance before anything is touched; no flag skips a check. The running
version's release is verified too, so a failed update rolls back without the
network: the data directory is copied first and restored with the previous
version if the new one does not report itself healthy within 60 seconds. Only
a newer version is ever installed. An installed niac-content package is
updated to the same release; if that fails, NIAC is still updated, the
content stays as it was, and the outcome says why.

An update never stops a running simulation. Run by hand, it says so and
installs nothing. An Install request or an automatic install waits, and runs
as soon as the last simulation is stopped.

The previous version comes back when an update fails or was cut off, or when an
administrator presses Roll back in Settings > About. The
data directory is then as it was before the update, except for the log, the
administrator's sign-in, the API token file and, on Windows, the approved
interfaces: a password changed or a token removed since the update stays that
way. The next update deletes the copy the last one kept.

--scheduled is what the update triggers run (the niac-update timer and path
units on Linux, com.niac.update on macOS, the scheduled task on Windows). It
acts only when an administrator pressed Install or Roll back or the mode is
automatic, and otherwise exits before any network call.

A power failure can cut an update off. --settle is what the boot trigger runs
after the next start: it finishes the update or puts the previous version back,
installs nothing else and uses no network. "niac update" does the same first, by
hand. --settle exits 0 when the host ends up on one whole version, the previous
one included, and 1 when it could not be settled.

Sources:
  github                  this product's GitHub releases (default)
  https://mirror/niac     a mirror laid out as <base>/vX.Y.Z/<asset>, naming
                          its newest tag in <base>/latest
  /srv/niac-releases      an air-gapped directory with the same layout`,
		Args: cobra.NoArgs,
		Example: `  # Look for new releases and show them in Settings
  sudo niac update --mode check

  # Also install them automatically, daily
  sudo niac update --mode automatic

  # Make no update request at all
  sudo niac update --mode off

  # Install the newest release now
  sudo niac update

  # Install from an air-gapped directory
  sudo niac update --source /srv/niac-releases`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			args.Mode, args.ModeSet = update.Mode(mode), cmd.Flags().Changed("mode")
			args.SourceSet = cmd.Flags().Changed("source")
			dataDir := adminDataDir()
			trust, err := dataDirTrust(dataDir)
			if err != nil && args.Unfinished {
				err = fmt.Errorf("%w: %w", update.ErrCannotTell, err)
			}
			if err != nil {
				return updateStatus(err)
			}
			return updateStatus(updateCLI(cmd.OutOrStdout(), info, dataDir, trust).Run(cmd.Context(), args))
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "",
		`Set the update mode: "off", "check" or "automatic"`)
	cmd.Flags().StringVar(&args.Source, "source", "",
		`Where releases come from: "github", an https:// mirror, or an absolute directory`)
	cmd.Flags().BoolVar(&args.Scheduled, "scheduled", false,
		"Run as the update triggers do: install only what is due, from the saved source")
	cmd.Flags().BoolVar(&args.Settle, "settle", false,
		"Run as the boot trigger does: finish an update that was cut off, and nothing else")
	cmd.Flags().BoolVar(&args.Unfinished, "unfinished", false,
		"Only say whether an update or a rollback was cut off: exit 3 when one has to be finished, 4 when that cannot be told, 0 when none has")
	root.AddCommand(cmd)
}

// updateStatus gives an unfinished update, and one that cannot be told, the exit
// statuses the package scripts refuse a removal on.
func updateStatus(err error) error {
	switch {
	case errors.Is(err, update.ErrUnfinished):
		return codedError{code: update.ExitUnfinished, err: err}
	case errors.Is(err, update.ErrCannotTell):
		return codedError{code: update.ExitCannotTell, err: err}
	default:
		return err
	}
}

// updateCLI is NIAC's half of the update verb; roots runs it.
func updateCLI(out io.Writer, info versionInfo, dataDir string, trust securedir.Options) update.CLI {
	dirs, blocked := serviceDirsOf(dataDir)
	return update.CLI{
		Product:       updatepolicy.Product(),
		Running:       info.version,
		DataDir:       dataDir,
		DataDirTrust:  trust,
		LockDir:       dataDir,
		Blocked:       blocked,
		ServiceDirs:   dirs.all(),
		SetupComplete: setupComplete(dataDir),
		DaemonHealth:  update.ServiceHealth(dataDir, servedPin(dataDir)),
		Extend:        updatepolicy.Extend,
		Log:           slog.Default(),
		Out:           out,
		Messages: update.Messages{
			RunActive: "a simulation is running; stop it (Stop on the Simulation page, " +
				"or `niac simulation stop`) and run the update again",
			ReplaceSettings: "run `niac update --mode` with off, check or automatic",
			Describe:        describeUpdateSettings,
		},
	}
}

func describeUpdateSettings(settings update.Settings) string {
	if settings.Automatic() {
		return "Updates are automatic: NIAC checks " + settings.ShownSource() + " and installs new releases daily."
	}
	if settings.CallsOut() {
		return "Updates are on: NIAC checks " + settings.ShownSource() + " and shows new releases in Settings."
	}
	return "Updates are off: NIAC makes no update request."
}

// dataDirTrust is the trust the update verb reads and creates dataDir under.
// The packaged Linux daemon owns its data directory as its own account, which
// is trusted as well.
func dataDirTrust(dataDir string) (securedir.Options, error) {
	trust, err := setupTrust(dataDir, libraryroot.WindowsServiceDir(), credstore.ProcessTrust)
	if err != nil {
		return securedir.Options{}, err
	}
	return readerTrust(dataDir, trust), nil
}

// readerTrust adds the packaged service account to trust when dataDir is that
// account's state directory, for a root verb that only reads it, such as the
// setup-complete check. It must not reach anything that writes there: a file
// root created would be one the daemon cannot read. Only the Linux package
// creates an account.
func readerTrust(dataDir string, trust securedir.Options) securedir.Options {
	if runtime.GOOS != "linux" || !withinDir(filepath.Clean(dataDir), packagedDataDir) {
		return trust
	}
	account, err := user.Lookup(api.ServiceAccount)
	if err != nil {
		return trust
	}
	if uid, parseErr := strconv.Atoi(account.Uid); parseErr == nil {
		trust.ExtraTrustedUIDs = append(slices.Clone(trust.ExtraTrustedUIDs), uid)
	}
	return trust
}

func withinDir(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// setupComplete is the update gate's setup predicate for the verb, which runs
// as root beside the daemon: it reads the credential store under dataDir on
// every call, so it sees a claim the daemon made after the verb started, and
// never creates the store.
func setupComplete(dataDir string) func() (bool, error) {
	return func() (bool, error) {
		trust, err := dataDirTrust(dataDir)
		if err != nil {
			return false, err
		}
		return credstore.ClaimedAt(account.DirsUnder(dataDir).Store, credstore.Options{Trust: trust})
	}
}

// servedPin is the fingerprint of the certificate that a release which does not
// record it beside its address serves on dataDir: the one it published with its
// local credential, or else, before setup, that of the certificate found on this
// host.
func servedPin(dataDir string) func() (string, error) {
	return func() (string, error) {
		if cred, err := api.ReadCLICredential(dataDir); err == nil && cred.TLSFingerprint != "" {
			return cred.TLSFingerprint, nil
		}
		cert, err := findDaemonCert()
		if err != nil {
			return "", err
		}
		return httpserver.FingerprintPEM(cert.pem)
	}
}
