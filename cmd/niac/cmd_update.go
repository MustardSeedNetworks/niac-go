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

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// updateCommandName is the verb the update triggers run.
const updateCommandName = "update"

type updateOptions struct {
	mode      string
	source    string
	scheduled bool
}

// addUpdateCommand registers `niac update` (ADR 0012).
func addUpdateCommand(root *cobra.Command, info versionInfo) {
	var opts updateOptions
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
updated to the same release; if that fails, niac is still updated, the
content stays as it was, and the outcome says why.

An update never stops a running simulation. It waits: an Install request
stays queued and runs as soon as the last simulation is stopped, and an
automatic install waits for the next daily run.

--scheduled is what the update triggers run (the niac-update timer and path
units on Linux, com.niac.update on macOS, the scheduled task on Windows). It
installs only when an administrator pressed Install or the mode is automatic,
and otherwise exits before any network call.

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
			set := map[string]bool{}
			cmd.Flags().Visit(func(f *pflag.Flag) { set[f.Name] = true })
			return runUpdateCommand(cmd.Context(), cmd.OutOrStdout(), info, opts, set)
		},
	}
	cmd.Flags().StringVar(&opts.mode, "mode", "",
		`Set the update mode: "off", "check" or "automatic"`)
	cmd.Flags().StringVar(&opts.source, "source", "",
		`Where releases come from: "github", an https:// mirror, or an absolute directory`)
	cmd.Flags().BoolVar(&opts.scheduled, "scheduled", false,
		"Run as the update triggers do: install only what is due, from the saved source")
	root.AddCommand(cmd)
}

func runUpdateCommand(
	ctx context.Context, out io.Writer, info versionInfo, opts updateOptions, set map[string]bool,
) error {
	settingsFlags := set["mode"]
	switch {
	case opts.scheduled && (settingsFlags || set["source"]):
		return errors.New("--scheduled takes no other flag: it installs from the saved source")
	case !update.Privileged():
		return errors.New("run this as root (Administrator on Windows): " +
			"the update installs a package and restarts the service, and the triggers run as root")
	}
	dataDir := adminDataDir()
	log := slog.Default()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()

	switch {
	case settingsFlags:
		return changeUpdateSettings(out, log, dataDir, opts, set)
	case opts.scheduled:
		return scheduledUpdate(ctx, log, dataDir, setupComplete(dataDir), func(source string) error {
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
		case errors.Is(err, update.ErrHeld):
			return fmt.Errorf("%w: an administrator rolled it back; press Install in Settings > About "+
				"to install it again", err)
		}
		return err
	}
}

// changeUpdateSettings saves the update mode, and the source when --source is
// given with it.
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
	if err != nil && !set["mode"] {
		return fmt.Errorf("%w; run it again with --mode to replace the file", err)
	}
	if err != nil {
		// A file this release cannot read (saved before the update mode
		// existed, or damaged) is replaced by the mode given; a source it named
		// is lost unless --source is given too.
		log.Warn("replacing an unreadable update.json", "event", "update.settings_replaced", "error", err)
		previous = update.Settings{}
	}
	settings, err := applyUpdateFlags(previous, opts, set)
	if err != nil {
		return err
	}
	if err = update.SaveSettings(dataDir, settings); err != nil {
		return err
	}
	log.Info("update settings changed", "event", "update.settings_changed", "user", "root",
		"mode", string(settings.Mode), "previous_mode", string(previous.Mode),
		"source", settings.SourceSpec())
	_, _ = fmt.Fprintln(out, describeUpdateSettings(settings))
	return nil
}

func applyUpdateFlags(settings update.Settings, opts updateOptions, set map[string]bool) (update.Settings, error) {
	if set["mode"] {
		mode := update.Mode(opts.mode)
		if err := (update.Settings{Mode: mode}).Validate(); err != nil {
			return settings, fmt.Errorf("--mode: %w", err)
		}
		settings.Mode = mode
	}
	if set["source"] {
		settings.Source = opts.source
	}
	return settings, nil
}

func describeUpdateSettings(settings update.Settings) string {
	if settings.Automatic() {
		return "Updates are automatic: NIAC checks " + settings.SourceSpec() + " and installs new releases daily."
	}
	if settings.CallsOut() {
		return "Updates are on: NIAC checks " + settings.SourceSpec() + " and shows new releases in Settings."
	}
	return "Updates are off: NIAC makes no update request."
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

// setupComplete is the update gate's setup predicate for the verb, which runs
// as root beside the daemon: it reads the credential store under dataDir on
// every call, so it sees a claim the daemon made after the verb started, and
// never creates the store. The packaged Linux daemon owns its data directory
// as its own account, which the read trusts as well.
func setupComplete(dataDir string) func() (bool, error) {
	return func() (bool, error) {
		trust, err := setupTrust(dataDir, windowsDataDir(), credstore.ProcessTrust)
		if err != nil {
			return false, err
		}
		trust = readerTrust(dataDir, trust)
		return credstore.ClaimedAt(account.DirsUnder(dataDir).Store, credstore.Options{Trust: trust})
	}
}

// scheduledUpdate is what the triggers run. It decides from the data
// directory alone, before any network call, whether anything is due. A
// rollback request is due whatever the update mode, because it makes no
// network request; the updater dispatches on the request's action. The
// updater takes a due request only once it holds the run lock, so a request
// made while a simulation runs is left in place: the daemon raises it again
// when the last simulation stops, so it installs then.
func scheduledUpdate(
	ctx context.Context, log *slog.Logger, dataDir string,
	setupComplete func() (bool, error), install func(source string) error,
) error {
	trigger, settings, dropped, err := update.Due(dataDir, setupComplete)
	if dropped {
		log.InfoContext(ctx, "an install request was dropped: updates are off",
			"event", "update.skipped", "reason", "off")
	}
	if err != nil || trigger == update.TriggerNone {
		return err
	}
	log.InfoContext(ctx, "update due", "event", "update.due", "trigger", string(trigger))
	err = install(settings.SourceSpec())
	switch {
	case errors.Is(err, update.ErrNotNewer):
		return nil
	case errors.Is(err, update.ErrHeld):
		log.InfoContext(ctx, "the newest release was rolled back; it installs again only on request",
			"event", "update.skipped", "reason", "held")
		return nil
	case errors.Is(err, update.ErrRunActive):
		log.InfoContext(ctx, "a simulation is running; the update waits for it to stop",
			"event", "update.skipped", "reason", "run_active")
		return nil
	}
	return err
}

// installUpdate runs one verified in-place update from source and records
// its outcome for the Settings notice.
func installUpdate(ctx context.Context, log *slog.Logger, dataDir, running, source string) error {
	installed, contentErr, err := runUpdater(ctx, log, dataDir, running, source)
	status := update.StatusFor(time.Now(), running, installed, err)
	if contentErr != nil {
		log.ErrorContext(ctx, "the content package was not updated",
			"event", "update.content_failed", "error", contentErr)
		if err == nil {
			status.Error = contentErr.Error()
		}
	}
	if statusErr := update.SaveStatus(dataDir, status); statusErr != nil {
		log.WarnContext(ctx, "could not record the update outcome", "error", statusErr)
	}
	return err
}

// runUpdater runs the updater, which takes the request once it holds the run
// lock and installs or rolls back as it asks. A failure before that point
// takes the request too, so a request still causes at most one attempt.
// newUpdater makes no network request, so a rollback never needs the saved
// source to be reachable. The first error is what kept the content package
// from following an attempt; the second is the attempt's own.
func runUpdater(
	ctx context.Context, log *slog.Logger, dataDir, running, source string,
) (string, error, error) {
	updater, content, err := newUpdater(ctx, log, dataDir, running, source)
	if err != nil {
		_, _, takeErr := update.TakeRequest(dataDir)
		return "", nil, errors.Join(err, takeErr)
	}
	installed, err := updater.Run(ctx)
	switch {
	case err != nil:
	case update.Newer(running, installed):
		log.InfoContext(ctx, "NIAC rolled back", "event", "update.reverted", "to", installed)
	default:
		log.InfoContext(ctx, "NIAC updated", "event", "update.installed", "to", installed)
	}
	return installed, content.Err(), err
}

func newUpdater(
	ctx context.Context, log *slog.Logger, dataDir, running, source string,
) (*update.Updater, *updatepolicy.ContentUpdate, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("locate this binary: %w", err)
	}
	method, err := update.Detect(ctx, update.ExecRunner, updatepolicy.Product(), runtime.GOOS, exe)
	if err != nil {
		return nil, nil, err
	}
	gate, err := update.CalloutGate(dataDir, setupComplete(dataDir))
	if err != nil {
		return nil, nil, err
	}
	src, err := release.ParseSource(
		source, updatepolicy.Product().Repository, &http.Client{Transport: gate.Transport(nil)},
	)
	if err != nil {
		return nil, nil, err
	}
	verifier, err := release.NewVerifier(updatepolicy.Product().Policy())
	if err != nil {
		return nil, nil, err
	}
	health := daemonHealth(dataDir)
	if runtime.GOOS == "windows" && !update.HasService(method) {
		health = binaryHealth(exe)
	}
	content := updatepolicy.NewContentUpdate(ctx, method, update.ExecRunner)
	return &update.Updater{
		Product:  updatepolicy.Product(),
		Verifier: content.Fetcher(verifier),
		Source:   src,
		Method:   content.Method(method),
		DataDir:  dataDir,
		Running:  running,
		GOARCH:   runtime.GOARCH,
		Health:   health,
		Log:      log,
	}, content, nil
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
		client, err := newCLIClient(fmt.Sprintf("https://127.0.0.1:%d", holder.Port), "")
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
