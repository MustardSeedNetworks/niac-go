package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/reexec"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	frl "github.com/MustardSeedNetworks/roots/pkg/ratelimit"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

const (
	daemonTLSPort         = 8445
	daemonDefaultListenIP = "127.0.0.1"
)

type daemonOptions struct {
	// recentLog reads the end of this process's own log.
	recentLog            func() []byte
	listen               string
	storagePath          string
	storageKeep          int
	once                 bool
	onceDuration         time.Duration
	onceInterface        string
	onceConfig           string
	onceSessionID        string
	onceAttachment       string
	onceAttachmentMode   string
	onceAccessVLAN       int
	webhookAllowedHosts  []string
	attachmentPolicies   []string
	attachmentPolicyFile string
	certDir              string
	tlsCert              string
	tlsKey               string
	publicOrigin         string
	apiToken             string
	debugLevel           int
	// Wave 2 (SIGHUP rotation + scoped tokens) options. tokenFile is the
	// path to a 0o600 JSON file containing one or more {value, scope}
	// pairs; preferred over apiToken / NIAC_API_TOKEN. SIGHUP re-reads
	// whichever source is active.
	tokenFile string
}

// daemonLongHelp is `niac daemon --help`'s description.
const daemonLongHelp = `Start NIAC as a daemon process that serves the web UI and allows
starting/stopping simulations dynamically without restarting the daemon.

The daemon runs the API server and web UI independently from the simulation
engine, allowing you to:
  - Start/stop simulations from the web UI
  - Change network interfaces without restarting
  - Switch between different configuration files
  - Stop one scenario and start another without restarting the daemon
  - Run several scenarios at once, one per physical VLAN, on a trunk attachment

The daemon serves HTTPS on 127.0.0.1:8445 by default. Every request needs
authentication, on any address. The web UI signs in with the administrator
account; a new daemon has none and writes a one-time setup code to
<data dir>/auth-setup/setup-code for the setup page (or run 'niac setup').
Automation uses API tokens (NIAC_API_TOKEN, --api-token or --token-file).
Local CLI commands read the credential the daemon publishes in
<data dir>/cli/token, so they need the daemon's account or root. The daemon
publishes it once the administrator exists, replaces it every 12 hours and
after recovery, and a restart ends it.

Physical attachments a simulation may bind come from --attachment-policy flags
and from the root-owned policy file 'niac attachment-policy' manages; the
daemon merges both at start and refuses to start if they contradict. Every
scenario, flat or routed, starts only on an approved interface, loopback
included, and a --once run is no exception. An administrator can also
approve an interface when starting on it (the Simulation page, or 'niac
simulation start --approve-interface'); a daemon running as root records that
in the policy file and applies it at once. A policy file that anyone but root
could have written is ignored with an error in the log.`

func addDaemonCommand(root *cobra.Command, services *serviceOptions, info versionInfo) {
	options := &daemonOptions{recentLog: services.log.Bytes}

	daemonCmd := &cobra.Command{
		Use:   "daemon",
		Short: "Run NIAC in daemon mode with web UI control",
		Long:  daemonLongHelp,
		Example: `  # Default: HTTPS on 127.0.0.1:8445; open it and complete setup
  niac daemon

  # Listen on all interfaces
  niac daemon --listen 0.0.0.0

  # Add an API token for scripts
  export NIAC_API_TOKEN=$(openssl rand -base64 32)
  niac daemon

  # Use a token file with scoped tokens (see 'niac token')
  niac daemon --token-file /etc/niac/tokens.json

  # Permit routed labs on an operator-managed access port
  niac daemon --attachment-policy eth0=access:200

  # Permit concurrent scenario VLANs on an operator-managed trunk
  niac daemon --attachment-policy eth0=trunk:200,201,202,203,204,205,299

  # Permit a directly connected untagged tester
  niac daemon --attachment-policy eth1=direct

  # Approve an interface permanently instead (root-owned policy file, read at start)
  sudo niac attachment-policy add eth1=direct

  # Disable run-history persistence
  niac daemon --storage disabled`,
		Args: cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			if options.once {
				return runDaemonOnce(options, info, args)
			}
			if len(args) > 0 {
				// A usage error, same as a mistyped subcommand: exit 2, so a
				// script can tell "you called it wrong" from "the run failed".
				return withExitCode(exitUsage, fmt.Errorf(
					"daemon takes no positional arguments without --once, got %d "+
						"(did you mean: niac daemon --once %s)", len(args), strings.Join(args, " ")))
			}

			return runDaemonRestarting(options, info)
		},
	}

	daemonCmd.Flags().
		StringVar(&options.listen, "listen", "", "Address to listen on for the HTTPS API and web UI (default: 127.0.0.1:8445)")
	daemonCmd.Flags().
		StringVar(&options.storagePath, "storage", "~/.niac/niac.db", "Path to run history database (use 'disabled' to disable)")
	// A long-lived daemon can change verbosity later through
	// PUT /api/v1/debug/level; a --once run has no listener, so this is the
	// only control it has. One global level, matching that endpoint's
	// contract -- the deleted CLI's per-protocol --debug-lldp and friends had
	// no counterpart in the handlers, which all read the global level.
	daemonCmd.Flags().
		IntVarP(&options.debugLevel, "debug", "d", daemon.DefaultDebugLevel,
			"Simulation log verbosity: 0 quiet, 1 normal, 2 verbose, 3 trace")
	addDaemonOnceFlags(daemonCmd, options)
	daemonCmd.Flags().
		IntVar(&options.storageKeep, "storage-keep", storage.DefaultRunRetention,
			"Run history records to keep, pruned oldest first on start (0 keeps every run)")
	daemonCmd.Flags().
		StringSliceVar(&options.webhookAllowedHosts, "webhook-allowed-host", nil,
			"Hostname allowed as alert webhook destination (repeatable; if any are set, all webhook URLs must match exactly). When unset, the existing private-IP/blocked-hostname filter is used.")
	daemonCmd.Flags().
		StringArrayVar(&options.attachmentPolicies, "attachment-policy", nil,
			"Operator-approved physical attachment (repeatable): "+attachpolicy.Syntax+
				". Merged with the policy file (see 'niac attachment-policy').")
	daemonCmd.Flags().
		StringVar(&options.attachmentPolicyFile, "attachment-policy-file", "",
			"Policy file to read and record approvals in, owned by the account the daemon runs as "+
				"(default: the installed root-owned file)")
	_ = daemonCmd.Flags().MarkHidden("attachment-policy-file")

	daemonCmd.Flags().
		StringVar(&options.certDir, "cert-dir", "", "Directory holding the self-signed cert and key (default: NIAC_CERT_DIR, else the installed service's certs directory, else certs/ in the working directory)")
	daemonCmd.Flags().
		StringVar(&options.tlsCert, "tls-cert", "",
			"Operator certificate chain (PEM) to serve instead of the self-signed one; needs --tls-key (default: NIAC_TLS_CERT)")
	daemonCmd.Flags().
		StringVar(&options.tlsKey, "tls-key", "",
			"Private key (PEM) for --tls-cert (default: NIAC_TLS_KEY)")
	daemonCmd.Flags().
		StringVar(&options.publicOrigin, "public-origin", "",
			"HTTPS origin operators browse to, such as https://niac.example.com:8445; passkeys work only there "+
				"(default: NIAC_PUBLIC_ORIGIN, else https://localhost on the bound port)")
	daemonCmd.Flags().
		StringVar(&options.apiToken, "api-token", "", "API bearer token for automation (preferred: NIAC_API_TOKEN).")
	daemonCmd.Flags().
		StringVar(&options.tokenFile, "token-file", "",
			"Path to a 0600 JSON file with scoped tokens (overrides --api-token / NIAC_API_TOKEN). "+
				"Manage it with 'niac token'; a change takes effect within seconds.")

	root.AddCommand(daemonCmd)
}

// addDaemonOnceFlags registers the single-shot flag group. Kept apart from the
// long-lived daemon's own flags because it is one cohesive mode: every flag
// here is inert without --once, and the grouping is what the help output
// should show.
func addDaemonOnceFlags(cmd *cobra.Command, options *daemonOptions) {
	cmd.Flags().
		BoolVar(&options.once, "once", false,
			"Run one session in the foreground and exit with a JSON summary")
	cmd.Flags().
		DurationVar(&options.onceDuration, "duration", 0,
			"With --once, how long to run before stopping (0 runs until interrupted)")
	cmd.Flags().
		StringVar(&options.onceSessionID, "session-id", "once",
			"With --once, the session identifier to run under")
	cmd.Flags().
		StringVar(&options.onceAttachment, "attachment", "",
			"With --once, the logical attachment to bind (default: the scenario's only one)")
	cmd.Flags().
		StringVar(&options.onceAttachmentMode, "attachment-mode", "direct",
			"With --once, the physical binding mode: direct, access or trunk")
	cmd.Flags().
		IntVar(&options.onceAccessVLAN, "access-vlan", 0,
			"With --once, the VLAN for access or trunk mode")
}

// resolveDaemonTokenFile layers --token-file / NIAC_API_TOKEN_FILE in
// the documented precedence order. Returns the resolved path (or "").
func resolveDaemonTokenFile(o *daemonOptions) string {
	if o.tokenFile != "" {
		return o.tokenFile
	}
	return os.Getenv("NIAC_API_TOKEN_FILE")
}

// resolveDaemonTrustedProxies reads NIAC_TRUSTED_PROXIES, the CIDRs whose
// X-Forwarded-For may name the client the per-IP rate limiter counts against
// (#2174).
//
// Unset — the default — leaves loopback as the only trusted hop, so the
// setting is additive and cannot loosen a deployment that does not use it. A
// malformed or all-trusting list is a startup failure rather than a setting
// that is silently ignored: an operator who believes their proxy is trusted
// and is wrong gets one shared bucket for every client, which is the
// awkwardness this exists to remove.
func resolveDaemonTrustedProxies() (frl.TrustedProxies, error) {
	trustedProxies, err := api.ParseTrustedProxies(os.Getenv(api.TrustedProxiesEnv))
	if err != nil {
		return frl.TrustedProxies{}, fmt.Errorf("%s: %w", api.TrustedProxiesEnv, err)
	}
	if list := os.Getenv(api.TrustedProxiesEnv); list != "" {
		logging.Infof(
			"Trusted proxies configured — forwarding headers from loopback and %s key rate limits",
			list,
		)
	}

	return trustedProxies, nil
}

func resolveDaemonListen(o *daemonOptions) string {
	listen := o.listen
	if listen == "" {
		listen = os.Getenv("NIAC_LISTEN_ADDR")
	}
	switch {
	case listen == "":
		listen = net.JoinHostPort(daemonDefaultListenIP, strconv.Itoa(daemonTLSPort))
	case !strings.Contains(listen, ":"):
		listen = net.JoinHostPort(listen, strconv.Itoa(daemonTLSPort))
	}
	return listen
}

// resolveDaemonReach is how clients reach the daemon: the proxies whose
// forwarding headers it believes, and the origin operators browse to.
func resolveDaemonReach(o *daemonOptions) (frl.TrustedProxies, string, error) {
	trustedProxies, err := resolveDaemonTrustedProxies()
	if err != nil {
		return frl.TrustedProxies{}, "", err
	}
	publicOrigin, err := api.ResolvePublicOrigin(o.publicOrigin)
	if err != nil {
		return frl.TrustedProxies{}, "", err
	}
	return trustedProxies, publicOrigin, nil
}

// resolveDaemonCertDir returns the certificate directory api.CertLocator
// chooses: --cert-dir, else NIAC_CERT_DIR, else the installed service's
// directory if it holds a certificate, else certs/ under the working
// directory (on Windows, the service directory).
func resolveDaemonCertDir(o *daemonOptions) string {
	loc := api.CertLocator(o.certDir).Resolve()
	logging.Infof("TLS certificate directory: %s (from %s)", loc.Dir, loc.Source)
	return loc.Dir
}

// resolveDaemonAPIToken layers NIAC_API_TOKEN over --api-token.
func resolveDaemonAPIToken(o *daemonOptions) string {
	return resolveAPIToken(o.apiToken)
}

// logDaemonAuthMode announces which API token source is in force. The web UI
// always needs a sign-in; tokens are for automation.
func logDaemonAuthMode(token, tokenFile string) {
	switch {
	case tokenFile != "":
		logging.Infof("API tokens enabled (token file: %s; SIGHUP rotates)", tokenFile)
	case token != "":
		logging.Infof("API token enabled (single token via env/flag; SIGHUP rotates)")
	default:
		logging.Infof(
			"No API token configured: the web UI needs a sign-in; local CLI commands use the daemon's local credential",
		)
	}
}

// checkedDaemonDirs returns the certificate directory and the operator's own
// certificate file. It refuses a start that [checkServicePlace] does, and
// directories that another account can change. The certificate directory is not used
// beside the operator's own certificate.
func checkedDaemonDirs(options *daemonOptions) (string, string, error) {
	certDir := resolveDaemonCertDir(options)
	certFile := cmp.Or(options.tlsCert, os.Getenv("NIAC_TLS_CERT"))
	used := certDir
	if certFile != "" {
		used = ""
	}
	if err := checkServicePlace(options); err != nil {
		return "", "", needsOperator(err)
	}
	if err := api.CheckDirs(daemon.DefaultDataDir(), used); err != nil {
		return "", "", needsOperator(err)
	}
	return certDir, certFile, nil
}

// checkServicePlace refuses a start that would keep the installed service's data
// in another place, or that would use the service's own directories by hand.
//
// An account in the library comes first: without NIAC_LIBRARY_ROOT, which the
// refusal of a directory of the service's own has the operator remove, nothing
// would find it any more, and NIAC would offer to be set up anew.
func checkServicePlace(options *daemonOptions) error {
	if err := checkAccountPlace(daemon.DefaultDataDir()); err != nil {
		return err
	}
	if err := checkServiceDataDir(); err != nil {
		return err
	}
	return checkStartedByHand(options)
}

func runDaemon(options *daemonOptions, info versionInfo) (err error) {
	logging.InitColors(true)

	// Even before the lock, which is a file in the data directory.
	certDir, certFile, err := checkedDaemonDirs(options)
	if err != nil {
		return err
	}

	// Before anything is resolved, opened or bound: a second daemon on
	// this data directory would otherwise bind a fallback port and then write
	// the first one's database, library and recovery record.
	lock, err := acquireInstanceLock()
	if errors.Is(err, update.ErrStateMixed) {
		return needsOperator(err)
	}
	// Not needsOperator: whoever holds the lock may be about to let go of it.
	if err != nil {
		return err
	}
	defer func() { releaseInstance(lock, err) }()

	listenAddr := resolveDaemonListen(options)
	token := resolveDaemonAPIToken(options)
	tokenFile := resolveDaemonTokenFile(options)
	policyFile := resolvePolicyStore(options.attachmentPolicyFile)
	attachmentPolicies, flagPolicies, policyErr := resolveAttachmentPolicies(policyFile, options.attachmentPolicies)
	if policyErr != nil {
		return needsOperator(policyErr)
	}

	trustedProxies, publicOrigin, reachErr := resolveDaemonReach(options)
	if reachErr != nil {
		return needsOperator(reachErr)
	}

	logging.Infof("Starting NIAC Daemon %s", info.version)
	logging.Infof("Web UI will be available at https://%s", listenAddr)
	logDaemonAuthMode(token, tokenFile)

	cfg := daemon.Config{
		ListenAddr:            listenAddr,
		Token:                 token,
		TokenFile:             tokenFile,
		StoragePath:           options.storagePath,
		StorageKeep:           options.storageKeep,
		RecoveryPath:          daemon.DefaultRecoveryPath(),
		DataDir:               daemon.DefaultDataDir(),
		RecentLog:             options.recentLog,
		Version:               info.version,
		Commit:                info.commit,
		BuildTime:             info.date,
		ReleaseTrain:          info.releaseTrain,
		UIBuildHash:           info.uiBuildHash,
		WebhookAllowedHosts:   options.webhookAllowedHosts,
		CertDir:               certDir,
		CertFile:              certFile,
		KeyFile:               cmp.Or(options.tlsKey, os.Getenv("NIAC_TLS_KEY")),
		AttachmentPolicies:    attachmentPolicies,
		AttachmentPolicyFile:  policyFile.path,
		AttachmentPolicyTrust: policyFile.trust,
		AttachmentHelper:      policyFile.helper,
		AttachmentPolicyFlags: flagPolicies,
		DebugLevel:            options.debugLevel,
		TrustedProxies:        trustedProxies,
		PublicOrigin:          publicOrigin,
	}

	d, newErr := daemon.NewDaemon(cfg)
	if errors.Is(newErr, daemon.ErrOperatorCertPair) || errors.Is(newErr, daemon.ErrStoragePath) {
		return needsOperator(newErr)
	}
	if newErr != nil {
		return fmt.Errorf("failed to create daemon: %w", newErr)
	}

	if startErr := d.Start(); startErr != nil {
		return fmt.Errorf("failed to start daemon: %w", startErr)
	}

	// The port is only knowable now: the listener may have walked past a busy
	// one, and the holder's record should name where it actually answers.
	publishBoundAddr(lock, d)

	logging.Successf("✓ Daemon started successfully")
	logging.Infof("Press Ctrl+C to stop (SIGHUP reloads the certificate and rotates tokens without restart)")

	// Wave 2 (#91): SIGHUP rotates the bearer-token set without
	// restart. Operators can edit the token file or update
	// NIAC_API_TOKEN and `kill -HUP <pid>` to apply the new value;
	// in-flight requests under the old token are unaffected.
	//
	// This is daemon-mode-specific: standalone mode's SIGHUP handler
	// (main.go's handleReload) reloads the YAML config instead, because
	// there is no API token to rotate there. See docs/DEPLOYMENT.md
	// "Signal Handling".
	hupChan := make(chan os.Signal, 1)
	signal.Notify(hupChan, syscall.SIGHUP)
	defer signal.Stop(hupChan)
	hupDone := make(chan struct{})
	go handleSIGHUP(hupChan, hupDone, d)
	defer close(hupDone)

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigChan)
	restart, serveErr := awaitStop(sigChan, d.RestartRequested(), d.ServeFailed())

	if stopErr := stopDaemon(d, serveErr); stopErr != nil {
		return stopErr
	}
	if restart {
		return errRestart
	}
	return nil
}

// stopDaemon shuts the daemon down gracefully. serveErr is the listener failure
// that ended the run, if one did.
func stopDaemon(d *daemon.Daemon, serveErr error) error {
	logging.Infof("\nShutting down daemon...")

	ctx, cancel := context.WithTimeout(context.Background(), statsTickerInterval*time.Second)
	defer cancel()

	if shutdownErr := d.Shutdown(ctx); shutdownErr != nil {
		logging.Errorf("Error during shutdown: %v", shutdownErr)
		return errors.Join(serveErr, fmt.Errorf("failed to shutdown daemon: %w", shutdownErr))
	}
	if serveErr != nil {
		return serveErr
	}
	logging.Successf("✓ Daemon stopped gracefully")
	return nil
}

// awaitStop blocks until a stop signal or an administrator's restart request
// arrives, and reports whether it was a restart, or until the API listener
// fails, and returns that failure.
func awaitStop(stop <-chan os.Signal, restart <-chan struct{}, failed <-chan error) (bool, error) {
	select {
	case <-stop:
		return false, nil
	case <-restart:
		return true, nil
	case err := <-failed:
		return false, fmt.Errorf("the web server stopped: %w", err)
	}
}

// errRestart is runDaemon's answer when an administrator asked for a restart:
// the daemon has shut down gracefully and released its lock and listener.
var errRestart = errors.New("restart requested")

// runDaemonRestarting runs the daemon until it stops for good. A restart an
// administrator asked for re-executes the binary in place (macOS, Linux: same
// PID, so the service manager counts no restart and an upgraded binary is the
// one that starts); where the platform cannot exec, it runs the daemon again in
// this process.
//
// A shutdown that ran out of time (daemon.ErrStillStopping) is not restarted
// here: the process ends with that error, which ends the unfinished work and
// gives back the lock, and the service manager starts NIAC again.
func runDaemonRestarting(options *daemonOptions, info versionInfo) error {
	for {
		err := runDaemon(options, info)
		if !errors.Is(err, errRestart) {
			return err
		}
		logging.Infof("Restarting NIAC")
		if execErr := reexec.Exec(os.Args[1:]); !errors.Is(execErr, reexec.ErrUnsupported) {
			return fmt.Errorf("restart NIAC: %w", execErr)
		}
	}
}

// handleSIGHUP services the SIGHUP rotation channel. It runs as a goroutine
// for the daemon's lifetime and exits when `done` is closed (the main
// loop closes it on shutdown so this handler never outlives the daemon).
//
// On each SIGHUP we ask the daemon to re-read its attachment policy file
// (which it also watches), its TLS certificate (which it also watches) and
// its configured token source. The daemon returns (count, error); we log either outcome
// with the scope breakdown but never log the token values themselves.
// On error no API token is accepted; the operator still gets in with a browser
// session or the local command line.
func handleSIGHUP(hupChan <-chan os.Signal, done <-chan struct{}, d *daemon.Daemon) {
	for {
		select {
		case <-done:
			return
		case <-hupChan:
			if err := d.ReloadAttachmentPolicies(); err != nil {
				logging.Errorf("SIGHUP: %v", err)
			}
			if err := d.ReloadCertificate(context.Background()); err != nil {
				logging.Errorf("SIGHUP: %v; the previous certificate is still served", err)
			}
			count, err := d.ReloadTokens()
			if err != nil {
				logging.Errorf(
					"SIGHUP: token reload failed (%v); no API token is accepted until the file loads",
					err,
				)
				continue
			}
			ro, rw, admin := d.TokenScopeCounts()
			logging.Infof(
				"SIGHUP: token set rotated (%d total: read-only=%d, read-write=%d, admin=%d)",
				count, ro, rw, admin,
			)
		}
	}
}

// resolveAPIToken returns the API token, preferring the NIAC_API_TOKEN
// environment variable over the flag value: a flag lands in the process list.
func resolveAPIToken(flagToken string) string {
	if envToken := os.Getenv("NIAC_API_TOKEN"); envToken != "" {
		return envToken
	}
	return flagToken
}
