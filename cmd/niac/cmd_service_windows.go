//go:build windows

package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/eventlog"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/profilecopy"
)

const (
	// windowsServiceName is the service's key in the SCM. The MSI registers the
	// same name (release.yml service-name), and `niac update` restarts it.
	windowsServiceName = "NiACSimulator"
	windowsDisplayName = "NiAC Network Simulator Service"
	windowsDescription = "Network device simulation service by Mustard Seed Networks"

	// installDirName is the folder under %ProgramFiles% the MSI installs
	// niac.exe in. roots refuses to register a binary anywhere else: the
	// service runs as LocalSystem, so one a user can replace would hand them
	// SYSTEM.
	installDirName = "NiAC"

	// The recovery the MSI's ServiceConfig sets: restart the first two
	// failures ten seconds apart, then leave it stopped, and forget failures
	// after a day.
	serviceRestartDelay = 10 * time.Second
	serviceMaxRestarts  = 2
	serviceFailureReset = 24 * time.Hour

	// serviceShutdownTimeout is under winservice.StateTimeout, so the daemon's
	// shutdown finishes before roots' control loop stops waiting for it.
	serviceShutdownTimeout = winservice.StateTimeout - 5*time.Second
)

// niacService is the service as the SCM registers it: LocalSystem, so it can
// capture through Npcap and roots' ifpolicy trusts the attachment policy it
// writes, and started at boot. roots delays automatic starts; the MSI's own
// registration is not delayed.
func niacService() (winservice.Service, error) {
	programFiles, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return winservice.Service{}, fmt.Errorf("locate Program Files: %w", err)
	}
	return winservice.Service{
		Name:        windowsServiceName,
		DisplayName: windowsDisplayName,
		Description: windowsDescription,
		Args:        []string{"service", "run"},
		InstallDir:  filepath.Join(programFiles, installDirName),
		StartType:   winservice.StartAutomatic,
		Recovery: winservice.Recovery{
			RestartDelay: serviceRestartDelay,
			MaxRestarts:  serviceMaxRestarts,
			ResetPeriod:  serviceFailureReset,
		},
	}, nil
}

// serviceStartPatience is how long the service stays in "starting". Windows
// Installer and `niac service start` give up on one after 30 seconds, which a
// large library's copy (copyFromProfile) can take. After it the service reports
// Running and goes on.
const serviceStartPatience = 20 * time.Second

// runWindowsService is what the SCM executes. The first start runs before the
// service reports Running, so a refusal within serviceStartPatience fails the
// `niac service start` that asked for it. A later one stops the service.
func runWindowsService(info versionInfo, log *logging.ProcessLog) error {
	service, err := niacService()
	if err != nil {
		return err
	}
	logging.InitColors(false)
	err = service.Run(func() (func(context.Context) error, error) {
		if logErr := openServiceLog(log); logErr != nil {
			return nil, logErr // roots records a refused start in the event log.
		}
		start := beginServiceStart(info, log)
		select {
		case <-start.done:
			if start.err != nil {
				return nil, start.err
			}
		case <-time.After(serviceStartPatience):
			logging.Infof("Still starting")
		}
		return start.serve, nil
	})
	if errors.Is(err, winservice.ErrNotService) {
		return errors.New("only the Service Control Manager runs this; use `niac service start`")
	}
	return err
}

// serviceStart is the first start, which goes on by itself. running and err are
// set once done is closed.
type serviceStart struct {
	info    versionInfo
	log     *logging.ProcessLog
	cancel  context.CancelFunc
	done    chan struct{}
	running serviceDaemon
	err     error
}

func beginServiceStart(info versionInfo, log *logging.ProcessLog) *serviceStart {
	ctx, cancel := context.WithCancel(context.Background())
	start := &serviceStart{info: info, log: log, cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(start.done)
		if start.running, start.err = startServiceDaemon(ctx, info, log); start.err != nil {
			logging.Errorf("Refusing to start: %v", start.err)
		}
	}()
	return start
}

// serve waits for the start and serves until the SCM asks the service to stop.
func (s *serviceStart) serve(ctx context.Context) error {
	select {
	case <-ctx.Done():
	case <-s.done:
	}
	if ctx.Err() != nil {
		s.cancel()
		<-s.done
		if errors.Is(s.err, context.Canceled) {
			return nil // stopped during the copy, which the next start goes on with
		}
	}
	if s.err != nil {
		return s.endLate(ctx)
	}
	return serveUntilStopped(ctx, s.info, s.log, s.running)
}

// endLate ends a service that was reported as running and then failed to start.
func (s *serviceStart) endLate(ctx context.Context) error {
	unfinished := func() error { return checkUpdateFinished(daemon.DefaultDataDir()) }
	first := unfinished()
	if first == nil {
		reportLatef("stopped while starting: %v", s.err)
	} else {
		reportLatef("does not serve, and waits for the update to be undone: %v", s.err)
	}
	last := first
	switch waitForUndo(ctx, first, func() error { last = unfinished(); return last }) {
	case undoStopped:
		return nil
	case undoNeverCame:
		reportLatef("ends. %s. Start the service again when it is", whyUndoNeverCame(last))
		service, err := niacService()
		if err != nil {
			return err
		}
		return stopOwnService(ctx, service.Stop)
	case undoSettled:
	}
	return s.err
}

// whyUndoNeverCame says what last, the last answer before undoPatience was over,
// lets the service say.
func whyUndoNeverCame(last error) string {
	if last == nil || errors.Is(last, errUpdateUnfinished) || errors.Is(last, update.ErrStateMixed) {
		return "No update was finished in ten minutes"
	}
	return fmt.Sprintf("In ten minutes it could not tell whether an update is finished (%v)", last)
}

// undoPatience is far more than an updater takes to see that this release does
// not answer, and to stop it.
const undoPatience = 10 * time.Minute

type undoResult int

const (
	undoStopped   undoResult = iota // the service was asked to stop
	undoSettled                     // no update is unfinished any more
	undoNeverCame                   // undoPatience is over
)

// waitForUndo keeps the service up without a web server while an update is
// unfinished, for the updater to stop. If the service ended with an error, the
// SCM would start it again while the updater puts the older release back, and it
// would copy into the restored data. unfinished returns nil when no update is,
// and first is its first answer. A file that a virus scan holds can look like
// that as well, so it has to say so ten times running.
func waitForUndo(ctx context.Context, first error, unfinished func() error) undoResult {
	const enough = 10
	deadline := time.NewTimer(undoPatience)
	defer deadline.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for settled, err := 0, first; ; err = unfinished() {
		if settled++; err != nil {
			settled = 0
		}
		if settled == enough {
			return undoSettled
		}
		select {
		case <-ctx.Done():
			return undoStopped
		case <-deadline.C:
			return undoNeverCame
		case <-tick.C:
		}
	}
}

// stopOwnService asks the SCM to stop this service, the one end that it does not
// take for a failure: after any other it would start the service again. An
// updater can stop it at the same moment, and then stop's own error means nothing.
func stopOwnService(ctx context.Context, stop func() error) error {
	failed := make(chan error, 1)
	go func() {
		if stopErr := stop(); stopErr != nil {
			failed <- stopErr
		}
	}()
	select {
	case <-ctx.Done():
	case err := <-failed:
		if ctx.Err() == nil {
			return fmt.Errorf("stop the service: %w", err)
		}
	}
	return nil
}

// reportLatef writes to both logs what became of a service that was reported as
// running. roots writes to the event log only what fails before that.
func reportLatef(format string, args ...any) {
	what := fmt.Sprintf(format, args...)
	logging.Errorf("The service %s", what)
	events, err := eventlog.Open(windowsServiceName)
	if err != nil {
		logging.Warningf("Could not write to the event log: %v", err)
		return
	}
	defer func() { _ = events.Close() }()
	if err = events.Error(1, windowsServiceName+" "+what); err != nil {
		logging.Warningf("Could not write to the event log: %v", err)
	}
}

// openServiceLog gives the service a log file: the SCM discards what it writes
// to standard output and standard error. The process holds it open to its end.
func openServiceLog(log *logging.ProcessLog) error {
	dirs, err := prepareServiceDirs(libraryroot.WindowsServiceDir(), securedir.Options{})
	if err != nil {
		return err
	}
	file, err := logging.OpenServiceFile(dirs.data, securedir.Options{})
	if err != nil {
		return err
	}
	log.Redirect(file)
	logging.UseSlog()

	return nil
}

// serviceDaemon is a started daemon and the instance lock it holds.
type serviceDaemon struct {
	daemon *daemon.Daemon
	lock   *instance.Lock
}

// serveUntilStopped serves until the SCM asks the service to stop. Windows
// cannot replace a running process image, so an administrator's restart runs
// the daemon again inside the service: the service stays RUNNING, every
// session ends and saved simulations come back, as on macOS and Linux. A
// restart that fails returns its error, which the SCM's recovery acts on, and
// so does an API listener that fails.
func serveUntilStopped(
	ctx context.Context, info versionInfo, log *logging.ProcessLog, running serviceDaemon,
) error {
	for {
		restart := false
		select {
		case <-ctx.Done():
		case <-running.daemon.RestartRequested():
			restart = true
		case serveErr := <-running.daemon.ServeFailed():
			logging.Errorf("The web server stopped: %v", serveErr)
			running.stop()
			return fmt.Errorf("the web server stopped: %w", serveErr)
		}
		running.stop()
		if !restart {
			return nil
		}
		logging.Infof("Restarting NiAC daemon")
		var err error
		if running, err = startServiceDaemon(ctx, info, log); err != nil {
			logging.Errorf("Refusing to start: %v", err)
			return err
		}
	}
}

// startServiceDaemon checks the data directory and configuration and starts
// the daemon on them.
func startServiceDaemon(
	ctx context.Context, info versionInfo, log *logging.ProcessLog,
) (serviceDaemon, error) {
	listen := os.Getenv("NIAC_LISTEN_ADDR")
	if listen == "" {
		listen = "127.0.0.1:8445"
	}

	storagePath := cmp.Or(os.Getenv("NIAC_STORAGE_PATH"), filepath.Join(libraryroot.Own(), "niac.db"))

	// The service is a third way to start a runtime on this data directory,
	// and `niac daemon` on the same machine must not start underneath it.
	lock, err := acquireInstanceLock()
	if err != nil {
		return serviceDaemon{}, err
	}
	profile, err := profileCopy()
	if err == nil {
		err = copyFromProfile(ctx, profile)
	}
	var d *daemon.Daemon
	if err == nil {
		d, err = newServiceDaemon(info, log, listen, storagePath)
	}
	if err == nil {
		err = d.Start()
	}
	if err != nil {
		_ = lock.Release()
		return serviceDaemon{}, err
	}
	// The run history and the listener are open now. If this cannot be noted, the
	// next start would put the old files over what is saved from here on.
	if err = profile.Served(context.WithoutCancel(ctx)); err != nil {
		serviceDaemon{daemon: d, lock: lock}.stop()
		return serviceDaemon{}, fmt.Errorf("end the copy of an earlier release's files: %w", err)
	}
	publishBoundAddr(lock, d.BoundAddr())
	logging.Infof("NiAC daemon started as Windows service")
	return serviceDaemon{daemon: d, lock: lock}, nil
}

// copyFromProfile brings over what a release up to 0.161.0 left in the system
// account's profile (niac-go#3798). The service does not start without it: on an
// empty library and run history it would look as if everything was gone, and an
// update that fails here is undone. Remove it once every install has been through
// this release, at the latest at v1.0.0.
func copyFromProfile(ctx context.Context, profile profilecopy.Copy) error {
	result, err := profile.Run(ctx)
	old := filepath.Dir(profile.Folders[0].From)
	if result.Aside != "" {
		logging.Warningf("Files that were in the way of the ones from %s are in %s now: somebody had changed them "+
			"since an earlier start, or the earlier release no longer has them", old, result.Aside)
	}
	if len(result.Gone) > 0 {
		logging.Warningf("Files that an earlier start found in %s are no longer there. If it had copied them, they "+
			"are still in %s: %s", old, daemon.DefaultDataDir(), strings.Join(result.Gone, ", "))
	}
	if err != nil {
		return fmt.Errorf("bring over the files of an earlier release: %w", err)
	}
	if result.Copied > 0 {
		logging.Infof("Copied %d files of an earlier release from %s to %s. The old ones are still there.",
			result.Copied, old, daemon.DefaultDataDir())
	}
	if len(result.Kept) > 0 {
		logging.Warningf("Did not copy %d files of an earlier release, because %s has other ones of the same "+
			"name: %s", len(result.Kept), daemon.DefaultDataDir(), strings.Join(result.Kept, ", "))
	}
	if result.Unread != nil {
		logging.Warningf("Could not see whether an earlier release has saved anything in %s since its files were "+
			"copied: %v", old, result.Unread)
	}
	if len(result.Unchanged) > 0 {
		logging.Warningf("Copied files that are too large to look for old paths in. If they name files in %s, "+
			"change that to %s: %s", old, daemon.DefaultDataDir(), strings.Join(result.Unchanged, ", "))
	}
	if len(result.Elsewhere) > 0 {
		logging.Infof("Did not copy %s of an earlier release, because NIAC_LIBRARY_ROOT or NIAC_STORAGE_PATH "+
			"names another place", strings.Join(result.Elsewhere, " and "))
	}
	return nil
}

// profileCopy is the copy that copyFromProfile makes.
func profileCopy() (profilecopy.Copy, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return profilecopy.Copy{}, err
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return profilecopy.Copy{}, err
	}
	var elsewhere []string
	if os.Getenv("NIAC_LIBRARY_ROOT") != "" {
		elsewhere = append(elsewhere, profilecopy.Library)
	}
	if os.Getenv("NIAC_STORAGE_PATH") != "" {
		elsewhere = append(elsewhere, profilecopy.History)
	}
	return profilecopy.Copy{
		DataDir: daemon.DefaultDataDir(), Folders: profilecopy.Folders(home, configDir),
		Elsewhere: elsewhere, Free: diskFree,
	}, nil
}

func diskFree(dir string) (int64, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	err = windows.GetDiskFreeSpaceEx(path, &free, nil, nil)
	if free > math.MaxInt64 {
		return math.MaxInt64, err
	}
	return int64(free), err
}

func newServiceDaemon(
	info versionInfo, log *logging.ProcessLog, listen, storagePath string,
) (*daemon.Daemon, error) {
	if err := checkAccountPlace(daemon.DefaultDataDir()); err != nil {
		return nil, err
	}
	dirs, err := prepareServiceDirs(daemon.DefaultDataDir(), securedir.Options{})
	if err != nil {
		return nil, err
	}
	policyFile := attachpolicy.DefaultPath()
	policies, err := mergeAttachmentPolicies(policyFile, ifpolicy.OperatorTrust(), nil)
	if err != nil {
		return nil, err
	}
	publicOrigin, err := api.ResolvePublicOrigin("")
	if err != nil {
		return nil, err
	}
	d, err := daemon.NewDaemon(daemon.Config{
		PublicOrigin: publicOrigin,
		ListenAddr:   listen,
		Token:        resolveAPIToken(""),
		TokenFile:    os.Getenv("NIAC_API_TOKEN_FILE"),
		StoragePath:  storagePath,
		RecoveryPath: daemon.DefaultRecoveryPath(),
		Version:      info.version,
		Commit:       info.commit,
		BuildTime:    info.date,
		ReleaseTrain: info.releaseTrain,
		UIBuildHash:  info.uiBuildHash,
		CertDir:      dirs.cert,
		CertFile:     os.Getenv("NIAC_TLS_CERT"),
		KeyFile:      os.Getenv("NIAC_TLS_KEY"),
		DataDir:      dirs.data,
		DebugLevel:   daemon.DefaultDebugLevel,
		RecentLog:    log.Bytes,

		AttachmentPolicies:    policies,
		AttachmentPolicyFile:  policyFile,
		AttachmentPolicyTrust: ifpolicy.OperatorTrust(),
	})
	if err != nil {
		return nil, fmt.Errorf("create daemon: %w", err)
	}
	return d, nil
}

func (s serviceDaemon) stop() {
	logging.Infof("Shutting down NiAC daemon...")
	ctx, cancel := context.WithTimeout(context.Background(), serviceShutdownTimeout)
	defer cancel()
	if err := s.daemon.Shutdown(ctx); err != nil {
		logging.Errorf("Error during shutdown: %v", err)
	}
	_ = s.lock.Release()
	logging.Infof("NiAC daemon stopped")
}

func addServiceCommand(root *cobra.Command, services *serviceOptions) {
	info := readVersionInfo()

	serviceCmd := &cobra.Command{
		Use:   "service",
		Short: "Windows service management commands",
		Long:  `Manage the NiAC Windows service (install, uninstall, start, stop, run).`,
	}

	// Run command - runs as Windows service (internal use)
	runCmd := &cobra.Command{
		Use:   "run",
		Short: "Run as Windows service (internal use)",
		Long:  `This command is called by the Windows Service Manager. Do not run directly.`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runWindowsService(info, &services.log)
		},
	}

	// Install command
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install as Windows service",
		Long:  `Install NiAC as a Windows service that starts automatically on boot.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return installWindowsService(cmd.OutOrStdout())
		},
	}

	// Uninstall command
	uninstallCmd := &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall Windows service",
		Long:  `Remove the NiAC Windows service.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return controlWindowsService(cmd.OutOrStdout(), "uninstall")
		},
	}

	// Start command
	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start Windows service",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return controlWindowsService(cmd.OutOrStdout(), "start")
		},
	}

	// Stop command
	stopCmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop Windows service",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return controlWindowsService(cmd.OutOrStdout(), "stop")
		},
	}

	// Status command
	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Show Windows service status",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return showWindowsServiceStatus(cmd.OutOrStdout())
		},
	}

	serviceCmd.AddCommand(runCmd, installCmd, uninstallCmd, startCmd, stopCmd, statusCmd)
	root.AddCommand(serviceCmd)
}

func installWindowsService(out io.Writer) error {
	service, err := niacService()
	if err != nil {
		return err
	}
	// Install refuses a binary outside the install directory before anything
	// is written, the data directory included.
	created, err := service.Install()
	if errors.Is(err, winservice.ErrOutsideInstallDir) {
		return fmt.Errorf("%w: install NIAC with the MSI", err)
	}
	if err != nil {
		return err
	}
	dirs, err := resolveServiceDirs(libraryroot.WindowsServiceDir(), securedir.Options{})
	if err != nil {
		return err
	}
	if ensureErr := dirs.ensure(securedir.Options{}); ensureErr != nil {
		return ensureErr
	}
	verb := "installed"
	if !created {
		verb = "updated"
	}
	_, err = fmt.Fprintf(out, `Service %s %s. It starts automatically on boot.

To start it now:
  niac service start
`, windowsServiceName, verb)
	return err
}

// controlWindowsService runs start, stop and uninstall.
func controlWindowsService(out io.Writer, action string) error {
	service, err := niacService()
	if err != nil {
		return err
	}
	var done string
	switch action {
	case "start":
		err, done = service.Start(), "Service started."
	case "stop":
		err, done = service.Stop(), "Service stopped."
	case "uninstall":
		err, done = service.Uninstall(), "Service uninstalled. Its data directory was left in place."
	default:
		return fmt.Errorf("unknown service action %q", action)
	}
	if errors.Is(err, winservice.ErrNotInstalled) {
		return fmt.Errorf("service %s is not installed: %w", windowsServiceName, err)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, done)
	return err
}

func showWindowsServiceStatus(out io.Writer) error {
	service, err := niacService()
	if err != nil {
		return err
	}
	var status string
	switch state, statusErr := service.Status(); {
	case errors.Is(statusErr, winservice.ErrNotInstalled):
		status = "Not installed"
	case statusErr != nil:
		return statusErr
	default:
		status = state.String()
	}
	_, err = fmt.Fprintf(out, "Service: %s\nStatus:  %s\n", windowsDisplayName, status)
	return err
}
