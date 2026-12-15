// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/instance"
	"github.com/MustardSeedNetworks/foundation/pkg/release"
	"github.com/MustardSeedNetworks/foundation/pkg/update"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// updateCommandName is the verb the update triggers run.
const updateCommandName = "update"

type updateOptions struct {
	check     string
	automatic string
	source    string
	scheduled bool
}

// addUpdateCommand registers `niac update` (ADR 0012).
func addUpdateCommand(root *cobra.Command, info versionInfo) {
	var opts updateOptions
	cmd := &cobra.Command{
		Use:   updateCommandName,
		Short: "Install the newest NIAC release in place, or set the update opt-ins",
		Long: `Install the newest NIAC release in place, or turn update checking and
automatic installs on or off. Run it as root (Administrator on Windows).

Both opt-ins are off on a new install, and while both are off NIAC makes no
update request at all:
  --check on       the daemon looks for a newer release every 6 hours and
                   Settings > About shows it, with an Install button
  --automatic on   the daily update timer installs a newer release unattended;
                   it needs --check on

Every release is verified offline against its signature, checksum and build
provenance before anything is touched; no flag skips a check. The running
version's release is verified too, so a failed update rolls back without the
network: the data directory is copied first and restored with the previous
version if the new one does not report itself healthy within 60 seconds. Only
a newer version is ever installed. Only the niac package is updated; an
installed niac-content package keeps its version.

An update never stops a running simulation. It waits: an Install request
stays queued and runs as soon as the last simulation is stopped, and an
automatic install waits for the next daily run.

--scheduled is what the update triggers run (the niac-update timer and path
units on Linux, com.niac.update on macOS, the scheduled task on Windows). It
installs only when an administrator pressed Install or automatic installs are
on, and otherwise exits before any network call.

Sources:
  github                  this product's GitHub releases (default)
  https://mirror/niac     a mirror laid out as <base>/vX.Y.Z/<asset>, naming
                          its newest tag in <base>/latest
  /srv/niac-releases      an air-gapped directory with the same layout`,
		Args: cobra.NoArgs,
		Example: `  # Look for new releases and show them in Settings
  sudo niac update --check on

  # Also install them automatically, daily
  sudo niac update --check on --automatic on

  # Turn both off
  sudo niac update --check off

  # Install the newest release now
  sudo niac update

  # Install from an air-gapped directory
  sudo niac update --source /srv/niac-releases`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			set := map[string]bool{}
			cmd.Flags().Visit(func(f *pflag.Flag) { set[f.Name] = true })
			return runUpdateCommand(cmd.Context(), cmd.OutOrStdout(), info, opts, set)
		},
	}
	cmd.Flags().StringVar(&opts.check, "check", "",
		`Turn update checking "on" or "off"; off also turns automatic installs off`)
	cmd.Flags().StringVar(&opts.automatic, "automatic", "",
		`Turn automatic installs "on" or "off"; on needs checking on`)
	cmd.Flags().StringVar(&opts.source, "source", "",
		`Where releases come from: "github", an https:// mirror, or an absolute directory`)
	cmd.Flags().BoolVar(&opts.scheduled, "scheduled", false,
		"Run as the update triggers do: install only what is due, from the saved source")
	root.AddCommand(cmd)
}

func runUpdateCommand(
	ctx context.Context, out io.Writer, info versionInfo, opts updateOptions, set map[string]bool,
) error {
	settingsFlags := set["check"] || set["automatic"]
	switch {
	case opts.scheduled && (settingsFlags || set["source"]):
		return errors.New("--scheduled takes no other flag: it installs from the saved source")
	case !update.Privileged():
		return errors.New("run this as root (Administrator on Windows): " +
			"the update installs a package and restarts the service, and the triggers run as root")
	}
	dataDir := adminDataDir()
	if err := refuseLinkedDataDir(dataDir); err != nil {
		return err
	}
	log := slog.Default()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	switch {
	case settingsFlags:
		return changeUpdateSettings(out, log, dataDir, opts, set)
	case opts.scheduled:
		return scheduledUpdate(ctx, log, dataDir, info.version, func(source string) error {
			return installUpdate(ctx, log, dataDir, info.version, source)
		})
	default:
		source := opts.source
		if source == "" {
			settings, err := update.LoadSettings(dataDir)
			if err != nil {
				return err
			}
			source = settings.SourceSpec()
		}
		err := installUpdate(ctx, log, dataDir, info.version, source)
		switch {
		case errors.Is(err, update.ErrNotNewer):
			_, _ = fmt.Fprintf(out, "Already up to date: %v\n", err)
			return nil
		case errors.Is(err, update.ErrRunActive):
			return errors.New("a simulation is running; stop it (Stop on the Simulation page, " +
				"or `niac simulation stop`) and run the update again")
		}
		return err
	}
}

// changeUpdateSettings saves the opt-ins. Automatic installs need checking on;
// turning checking off turns them off too, so the saved pair is always one
// the daemon and the triggers agree on.
func changeUpdateSettings(
	out io.Writer, log *slog.Logger, dataDir string, opts updateOptions, set map[string]bool,
) error {
	if set["source"] {
		if _, err := release.ParseSource(
			opts.source,
			updatepolicy.Product().Repository,
			http.DefaultClient,
		); err != nil {
			return err
		}
	}
	if err := ensureUpdateDataDir(dataDir); err != nil {
		return err
	}
	previous, err := update.LoadSettings(dataDir)
	if err != nil {
		return err
	}
	settings, err := applyUpdateFlags(previous, opts, set)
	if err != nil {
		return err
	}
	if err = update.SaveSettings(dataDir, settings); err != nil {
		return err
	}
	log.Info("update settings changed", "event", "update.settings_changed", "user", "root",
		"check", settings.Check, "automatic", settings.Automatic,
		"previous_check", previous.Check, "previous_automatic", previous.Automatic,
		"source", settings.SourceSpec())
	_, _ = fmt.Fprintln(out, describeUpdateSettings(settings))
	return nil
}

func applyUpdateFlags(settings update.Settings, opts updateOptions, set map[string]bool) (update.Settings, error) {
	if set["check"] {
		on, err := parseOnOff("--check", opts.check)
		if err != nil {
			return settings, err
		}
		settings.Check = on
		if !on {
			settings.Automatic = false
		}
	}
	if set["automatic"] {
		on, err := parseOnOff("--automatic", opts.automatic)
		if err != nil {
			return settings, err
		}
		settings.Automatic = on
	}
	if settings.Automatic && !settings.Check {
		return settings, errors.New("automatic installs need checking on: add --check on")
	}
	if set["source"] {
		settings.Source = opts.source
	}
	return settings, nil
}

func parseOnOff(flag, value string) (bool, error) {
	switch value {
	case "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, fmt.Errorf(`%s takes "on" or "off", not %q`, flag, value)
}

func describeUpdateSettings(settings update.Settings) string {
	switch {
	case settings.Automatic:
		return "Update checking and automatic installs are on, from " + settings.SourceSpec() + "."
	case settings.Check:
		return "Update checking is on, from " + settings.SourceSpec() + "; automatic installs are off."
	}
	return "Update checking and automatic installs are off: NIAC makes no update request."
}

// refuseLinkedDataDir refuses a data directory that is a link or not a
// directory. The service account owns it and its parent, and could otherwise
// swap in a link to steer this root process's reads and writes.
func refuseLinkedDataDir(dataDir string) error {
	info, err := os.Lstat(dataDir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("refusing the data directory %s: it is a link or not a directory", dataDir)
	}
	return nil
}

// ensureUpdateDataDir creates a data directory the service has not created
// yet, as the install scripts can run before its first start. It is given
// its parent's owner, the service account's /var/lib/niac on Linux, so the
// daemon can still write it.
func ensureUpdateDataDir(dataDir string) error {
	if _, err := os.Lstat(dataDir); err == nil || !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Mkdir(dataDir, 0o700); err != nil {
		return fmt.Errorf("create the data directory %s: %w", dataDir, err)
	}
	return update.ShareWithDataDir(dataDir, filepath.Dir(dataDir))
}

// scheduledUpdate is what the triggers run. It decides from the data
// directory alone, before any network call, whether anything is due. A
// request made while a simulation runs is left in place: the daemon raises it
// again when the last simulation stops, so it installs then.
func scheduledUpdate(
	ctx context.Context, log *slog.Logger, dataDir, running string, install func(source string) error,
) error {
	settings, err := update.LoadSettings(dataDir)
	if err != nil {
		return err
	}
	pending, err := update.PendingRequest(dataDir)
	if err != nil {
		return err
	}
	if due := settings.Automatic || (pending && settings.CallsOut()); !due {
		// Nothing is due. Due drops a request left after checking was
		// turned off, so it cannot install later.
		_, _, dropped, dueErr := update.Due(dataDir)
		if dropped {
			log.InfoContext(ctx, "an install request was dropped: checking for updates is off",
				"event", "update.skipped", "reason", "off")
		}
		return dueErr
	}
	held, err := runLockHeld(dataDir)
	if err != nil {
		return err
	}
	if held {
		log.InfoContext(ctx, "a simulation is running; the update waits for it to stop",
			"event", "update.skipped", "reason", "run_active")
		return update.SaveStatus(dataDir, update.StatusFor(time.Now(), running, "", update.ErrRunActive))
	}
	trigger, settings, _, err := update.Due(dataDir)
	if err != nil || trigger == update.TriggerNone {
		return err
	}
	log.InfoContext(ctx, "update due", "event", "update.due", "trigger", string(trigger))
	err = install(settings.SourceSpec())
	switch {
	case errors.Is(err, update.ErrNotNewer):
		return nil
	case errors.Is(err, update.ErrRunActive):
		log.InfoContext(ctx, "a simulation started; the update waits for it to stop",
			"event", "update.skipped", "reason", "run_active")
		return nil
	}
	return err
}

// runLockHeld reports whether the daemon holds the run lock, without waiting
// and without keeping it. The probe can create the lock file as root, so it
// is given to the data directory's owner, whom the daemon runs as.
func runLockHeld(dataDir string) (bool, error) {
	release, err := update.NewRunGuard(dataDir).Acquire()
	if errors.Is(err, update.ErrRunLockHeld) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	release()
	return false, update.ShareWithDataDir(filepath.Join(dataDir, update.RunLockName), dataDir)
}

// installUpdate runs one verified in-place update from source and records
// its outcome for the Settings notice.
func installUpdate(ctx context.Context, log *slog.Logger, dataDir, running, source string) error {
	installed, err := runUpdater(ctx, log, dataDir, running, source)
	if statusErr := update.SaveStatus(
		dataDir,
		update.StatusFor(time.Now(), running, installed, err),
	); statusErr != nil {
		log.WarnContext(ctx, "could not record the update outcome", "error", statusErr)
	}
	return err
}

func runUpdater(ctx context.Context, log *slog.Logger, dataDir, running, source string) (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", fmt.Errorf("locate this binary: %w", err)
	}
	method, err := update.Detect(ctx, update.ExecRunner, updatepolicy.Product(), runtime.GOOS, exe)
	if err != nil {
		return "", err
	}
	src, err := release.ParseSource(source, updatepolicy.Product().Repository, http.DefaultClient)
	if err != nil {
		return "", err
	}
	verifier, err := release.NewVerifier(updatepolicy.Product().Policy())
	if err != nil {
		return "", err
	}
	health := daemonHealth(dataDir)
	if runtime.GOOS == "windows" && !update.HasService(method) {
		health = binaryHealth(exe)
	}
	updater := &update.Updater{
		Product:  updatepolicy.Product(),
		Verifier: verifier,
		Source:   src,
		Method:   method,
		DataDir:  dataDir,
		Running:  running,
		GOARCH:   runtime.GOARCH,
		Health:   health,
		Log:      log,
	}
	installed, err := updater.Run(ctx)
	if err == nil {
		log.InfoContext(ctx, "NIAC updated", "event", "update.installed", "to", installed)
	}
	return installed, err
}

// daemonHealth asks the restarted service, at the port it published in its
// instance lock and over the certificate the CLI pins, for /__version: it
// must report the target version with the web UI embedded.
func daemonHealth(dataDir string) func(context.Context, string) error {
	return func(ctx context.Context, want string) error {
		holder, running, err := instance.Probe(dataDir)
		switch {
		case err != nil:
			return err
		case !running || holder.Port == 0:
			return errors.New("the service is not serving its API yet")
		}
		client, err := newCLIClient(fmt.Sprintf("https://127.0.0.1:%d", holder.Port), "", false)
		if err != nil {
			return err
		}
		build, err := client.Version(ctx)
		if err != nil {
			return err
		}
		return checkBuild(want, build.Version, build.UIBuildHash)
	}
}

// binaryHealth reads the installed binary's own version: a Windows install
// with no service has no daemon to ask.
func binaryHealth(exe string) func(context.Context, string) error {
	return func(ctx context.Context, want string) error {
		out, err := update.ExecRunner(ctx, exe, "version", "--json")
		if err != nil {
			return err
		}
		var build struct {
			Version     string `json:"version"`
			UIBuildHash string `json:"uiBuildHash"`
		}
		if err = json.Unmarshal(out, &build); err != nil {
			return fmt.Errorf("read the installed binary's version: %w", err)
		}
		return checkBuild(want, build.Version, build.UIBuildHash)
	}
}

func checkBuild(want, version, uiBuildHash string) error {
	if got := strings.TrimPrefix(version, "v"); got != want {
		return fmt.Errorf("NIAC reports version %q, not %q", got, want)
	}
	if uiBuildHash == "" {
		return errors.New("NIAC reports no uiBuildHash: its web UI is not embedded")
	}
	return nil
}
