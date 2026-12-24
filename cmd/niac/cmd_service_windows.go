//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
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

// runWindowsService is what the SCM executes. The first start runs before the
// service reports Running, so a refusal fails the `niac service start` that
// asked for it.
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
		running, startErr := startServiceDaemon(info, log)
		if startErr != nil {
			logging.Errorf("Refusing to start: %v", startErr)
			return nil, startErr
		}
		return func(ctx context.Context) error { return serveUntilStopped(ctx, info, log, running) }, nil
	})
	if errors.Is(err, winservice.ErrNotService) {
		return errors.New("only the Service Control Manager runs this; use `niac service start`")
	}
	return err
}

// openServiceLog gives the service a log file: the SCM discards what it writes
// to standard output and standard error. The process holds it open to its end.
func openServiceLog(log *logging.ProcessLog) error {
	dirs, err := prepareServiceDirs(windowsDataDir(), securedir.Options{})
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
		if running, err = startServiceDaemon(info, log); err != nil {
			logging.Errorf("Refusing to start: %v", err)
			return err
		}
	}
}

// startServiceDaemon checks the data directory and configuration and starts
// the daemon on them.
func startServiceDaemon(info versionInfo, log *logging.ProcessLog) (serviceDaemon, error) {
	listen := os.Getenv("NIAC_LISTEN_ADDR")
	if listen == "" {
		listen = "127.0.0.1:8445"
	}

	storagePath := os.Getenv("NIAC_STORAGE_PATH")
	if storagePath == "" {
		storagePath = "~/.niac/niac.db"
	}
	if expanded, err := expandUserHome(storagePath); err == nil {
		storagePath = expanded
	}

	// The service is a third way to start a runtime on this data directory,
	// and `niac daemon` on the same machine must not start underneath it.
	lock, err := acquireInstanceLock()
	if err != nil {
		return serviceDaemon{}, err
	}
	d, err := newServiceDaemon(info, log, listen, storagePath)
	if err == nil {
		err = d.Start()
	}
	if err != nil {
		_ = lock.Release()
		return serviceDaemon{}, err
	}
	publishBoundAddr(lock, d.BoundAddr())
	logging.Infof("NiAC daemon started as Windows service")
	return serviceDaemon{daemon: d, lock: lock}, nil
}

func newServiceDaemon(
	info versionInfo, log *logging.ProcessLog, listen, storagePath string,
) (*daemon.Daemon, error) {
	dirs, err := prepareServiceDirs(windowsDataDir(), securedir.Options{})
	if err != nil {
		return nil, err
	}
	policyFile := filepath.Join(dirs.data, attachpolicy.FileName)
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

// expandUserHome replaces a leading "~" in path with the current user's home
// directory. Used for the Windows service storage path config which historically
// hardcoded "~/.niac/niac.db" and never expanded the tilde.
func expandUserHome(path string) (string, error) {
	if len(path) == 0 || path[0] != '~' {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path, err
	}
	return home + path[1:], nil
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
	dirs, err := resolveServiceDirs(windowsDataDir(), securedir.Options{})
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
