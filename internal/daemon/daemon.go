// Package daemon provides a long-running service that can start/stop NIAC simulations dynamically
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
	frl "github.com/MustardSeedNetworks/roots/pkg/ratelimit"
	"github.com/MustardSeedNetworks/roots/pkg/supervise"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/gopacket/gopacket"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/capacity"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/hostradio"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/scenarioroots"
	"github.com/MustardSeedNetworks/niac-go/internal/signon"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// Sentinel errors for daemon package.
var (
	ErrConfigDataExceedsMaxSize = fmt.Errorf("%w: config data exceeds maximum size", api.ErrSimulationConfigInvalid)
	ErrConfigPathOrDataRequired = fmt.Errorf(
		"%w: either config_path, config_data, or scenario_name must be provided", api.ErrSimulationConfigInvalid,
	)
	ErrNoSimulationRunning     = api.ErrNoSimulationRunning
	ErrScenarioNotFound        = errors.New("built-in scenario not found")
	ErrInvalidSimulationConfig = fmt.Errorf("%w: semantic validation failed", api.ErrSimulationConfigInvalid)

	// errInvalidInlineSessionID rejects a session id that would be
	// interpolated into the inline config filename. Unexported: callers reach
	// it through StartSimulation, which reports it as a start failure.
	errInvalidInlineSessionID = errors.New("invalid session id for the inline config filename")
)

const (
	// DefaultDebugLevel is the default debug level for the capture
	// engine + protocol stack. Set to 1 (DebugLevelBasic) so the
	// per-protocol "Starting periodic advertisements" lines and
	// neighbor-discovery info messages reach the Debug Console out
	// of the box. Without this the SSE log tee (PR #574) is wired
	// correctly but operators see an empty Debug Console because
	// every ProtocolLogf call gates on debugLevel >= 1. Per-packet
	// verbose logging still requires raising the level explicitly.
	DefaultDebugLevel = 1
	e2eDryRunEnv      = "NIAC_E2E_DRY_RUN_SIMULATION"
)

// Config holds daemon configuration.
type Config struct {
	ListenAddr string
	// Token is the primary single bearer token read from NIAC_API_TOKEN.
	// Forwarded to api.ServerConfig.Token.
	Token string
	// TokenFile is the Wave 2 multi-token JSON file path. Forwarded to
	// api.ServerConfig.TokenFile. When non-empty, the daemon's SIGHUP
	// handler re-reads this path on each signal.
	TokenFile string
	// RecentLog is the end of the process log, for a support bundle; nil when
	// the process keeps none.
	RecentLog func() []byte
	// DataDir is where the API keeps the human login's private files
	// (api.ServerConfig.DataDir).
	DataDir     string
	StoragePath string
	// StorageKeep bounds the run history; 0 keeps every run.
	StorageKeep  int
	RecoveryPath string
	Version      string
	Commit       string
	BuildTime    string
	ReleaseTrain string
	UIBuildHash  string
	// WebhookAllowedHosts restricts the alert webhook destination to an
	// admin-managed set of hostnames. Empty = no allowlist (the existing
	// private-IP / blocked-hostname filters still apply).
	WebhookAllowedHosts []string
	// CertDir is the directory holding the self-signed cert+key when
	// CertFile/KeyFile are not explicitly set.
	CertDir string
	// CertFile / KeyFile are an operator's PEM pair, set together or not at
	// all; both empty serves the self-signed pair under CertDir.
	CertFile string
	KeyFile  string
	// TrustedProxies are the CIDRs whose X-Forwarded-For may name the client
	// the per-IP rate limiter counts against (#2174). Empty leaves loopback
	// as the only trusted hop.
	TrustedProxies frl.TrustedProxies
	// PublicOrigin is the HTTPS origin operators browse to
	// (api.ResolvePublicOrigin); empty is https://localhost on the bound port.
	PublicOrigin string
	// AttachmentPolicies are operator-owned permissions for routed physical
	// bindings. An administrator's approval adds to them at run time, so the
	// daemon reads them only through Daemon.AttachmentPolicies.
	AttachmentPolicies []fabric.PhysicalAttachmentPolicy
	// AttachmentPolicyFile is the policy file an approval is written to, the
	// same one AttachmentPolicies was read from, and AttachmentPolicyTrust
	// says whose files it accepts. An empty path records no approval.
	AttachmentPolicyFile  string
	AttachmentPolicyTrust ifpolicy.Trust
	// AttachmentHelper edits AttachmentPolicyFile for a daemon that cannot
	// write it: the Linux service account, through the root helper behind
	// niac-attachment-approve.socket (ADR 0011). Nil where the daemon writes
	// the file itself or has no helper.
	AttachmentHelper func(attachpolicy.Request) (ifpolicy.Reply, error)
	// AttachmentPolicyFlags are the --attachment-policy flags alone, which a
	// reload of the file merges with what the file then holds.
	AttachmentPolicyFlags []fabric.PhysicalAttachmentPolicy
	// DebugLevel is the verbosity every simulation starts at, 0 (quiet) to 3
	// (trace). A long-lived daemon can change it afterwards through
	// PUT /api/v1/debug/level; a `--once` run has no listener, so the flag is
	// the only control it has. Zero is quiet, not "unset": callers that want
	// the normal level pass DefaultDebugLevel.
	DebugLevel int
}

// Daemon manages the NIAC simulation lifecycle.
type Daemon struct {
	cfg       Config
	apiServer *api.Server
	storage   *storage.Storage

	// packInstallMu serialises library-content installs; see InstallPack.
	packInstallMu sync.Mutex
	examples      library.Examples // the generated scenario packs that were started

	// policyMu guards cfg.AttachmentPolicies, which an administrator's
	// approval extends at run time. It also serialises approvals, so two
	// cannot interleave their file edits.
	policyMu sync.RWMutex
	// historyAside names the run histories that were set aside; nil without a run history.
	historyAside *historyAside
	// policyWatch reloads the policy file when it changes; nil without one.
	policyWatch *supervise.Group
	// listInterfaces lists the host's capture interfaces; an approval
	// names one of them or nothing.
	listInterfaces func() ([]string, error)

	// maxDevices is the device budget for every session together, derived from
	// the memory this process may use (internal/capacity) when it is built.
	// Read it through deviceBudget.
	maxDevices int

	// restart carries an administrator's restart request to the process
	// loop (RequestRestart).
	restart chan struct{}
	// stopping is set when Shutdown begins; nothing starts after it.
	stopping atomic.Bool

	// runLock is held while any simulation runs, so `niac update` waits for
	// the operator to stop it (ADR 0012). Nil without a data directory.
	runLock *update.RunGuard
	// updateRequests leaves requests for the updater, the API's too.
	updateRequests *update.Requests

	// changes is held by whatever starts, stops or edits a session, across its
	// disk writes and network calls. The session fields below change only while
	// both locks are held, so its holder may read them without mu.
	changes sync.Mutex
	// mu guards the fields below and is never held across a disk write: the
	// status takes it, and must answer whatever a start or a stop waits for.
	mu         sync.RWMutex
	simulation *Simulation
	sessions   *sessionRegistry
	trunks     map[string]*managedTrunkCapture
	recovery   *api.SimulationRecovery
	// startSimulation is injectable so replacement failure and cleanup are deterministic in tests.
	startSimulation simulationStarter
	// capture is the optional standalone packet-capture session that
	// runs without a simulation. Mutually exclusive with simulation
	// because both want exclusive ownership of the same libpcap
	// interface handle; see internal/daemon/capture.go.
	capture                *standaloneCapture
	captureLastError       string
	captureInterfaceExists func(string) bool
	newCaptureEngine       func(string, int) (captureEngine, error)
	captureRunner          func(context.Context, captureEngine, func(gopacket.Packet)) error
	// writeState replaces one state file; tests stand in a slow disk for it.
	writeState func(directory, name string, data []byte) error
	// checkRadio and startRadio reach the host's Wi-Fi; tests stand in for it.
	checkRadio func(context.Context, string) error
	startRadio func(context.Context, hostradio.AccessPoint, hostradio.Ledger) (signon.Radio, error)
}

// Simulation represents a running NIAC simulation.
type Simulation struct {
	SessionID  string
	Request    api.SimulationRequest
	Interface  string
	Binding    fabric.Binding
	ConfigPath string
	ConfigName string
	StartedAt  time.Time

	engine *capture.Engine
	stack  *protocols.Stack
	cfg    *config.Config
	fabric *fabric.Topology
	replay api.ReplayManager
	cancel context.CancelFunc
	close  func()
	radios onAir
	// runtimeWriter supervises the durable runtime-state writer for this session.
	runtimeWriter     *supervise.Group
	runtimeGeneration string
	hostAddresses     hostAddressWatch
	// releaseRun gives back this session's hold on the run lock.
	releaseRun func()
}

type simulationResources struct {
	engine *capture.Engine
	stack  *protocols.Stack
	replay api.ReplayManager
	cancel context.CancelFunc
	close  func()
	radios onAir
}

// restoreRuntimeState reinstalls durable runtime state on a freshly configured
// stack. It runs after the compiled fabric is installed and before the stack
// starts, so no protocol answers from the compiled state a crashed session had
// already moved away from.
type restoreRuntimeState func(*protocols.Stack) error

type simulationStarter func(
	string,
	*config.Config,
	*fabric.Topology,
	bool,
	int,
	restoreRuntimeState,
) (simulationResources, error)

// ErrStoragePath reports a storage path that leads out of where it says.
var ErrStoragePath = errors.New("storage path must not contain '..' components")

// NewDaemon creates a new daemon instance. It refuses what [CheckState] does.
func NewDaemon(cfg Config) (*Daemon, error) {
	if (cfg.CertFile == "") != (cfg.KeyFile == "") {
		return nil, ErrOperatorCertPair
	}
	storagePath, err := resolveStoragePath(cfg.StoragePath)
	if err != nil {
		return nil, err
	}
	// Before anything in the data is changed.
	if err = CheckState(cfg.RecoveryPath, storagePath); err != nil {
		return nil, err
	}
	daemon := &Daemon{
		cfg:                    cfg,
		listInterfaces:         hostInterfaceNames,
		maxDevices:             capacity.MaxDevices(),
		sessions:               newSessionRegistry(),
		restart:                make(chan struct{}, 1),
		trunks:                 make(map[string]*managedTrunkCapture),
		startSimulation:        startSimulationResources,
		writeState:             writeStateFile,
		checkRadio:             hostradio.Check,
		startRadio:             startHostRadio,
		captureInterfaceExists: capture.InterfaceExists,
		newCaptureEngine: func(name string, debugLevel int) (captureEngine, error) {
			return capture.New(name, debugLevel)
		},
		updateRequests: update.NewRequests(cfg.DataDir, cfg.Version,
			update.NewStarter(updatepolicy.Product(), slog.Default()), slog.Default()),
		captureRunner: func(
			ctx context.Context,
			engine captureEngine,
			handler func(gopacket.Packet),
		) error {
			return engine.StartCaptureContext(ctx, handler)
		},
	}
	if cfg.DataDir != "" {
		daemon.runLock = update.NewRunGuard(cfg.DataDir)
	}

	// Open storage if enabled
	if storagePath != "" {
		daemon.storage, err = openHistory(storagePath, cfg.StorageKeep)
		if err != nil {
			return nil, err
		}
		daemon.historyAside = newHistoryAside(storage.Aside(storagePath))
	}

	return daemon, nil
}

// Start starts the daemon's API server and the saved sessions.
func (d *Daemon) Start() error {
	// The API answers before the saved sessions run again. A start or a stop
	// that comes in between waits for them: it would replace a saved session.
	d.changes.Lock()
	defer d.changes.Unlock()

	// Create API server
	serverCfg := api.ServerConfig{
		Addr:                d.cfg.ListenAddr,
		Token:               d.cfg.Token,
		TokenFile:           d.cfg.TokenFile,
		Version:             d.cfg.Version,
		Commit:              d.cfg.Commit,
		BuildTime:           d.cfg.BuildTime,
		ReleaseTrain:        d.cfg.ReleaseTrain,
		UIBuildHash:         d.cfg.UIBuildHash,
		Storage:             d.storage,
		WebhookAllowedHosts: d.cfg.WebhookAllowedHosts,
		CertDir:             d.cfg.CertDir,
		CertFile:            d.cfg.CertFile,
		KeyFile:             d.cfg.KeyFile,
		TrustedProxies:      d.cfg.TrustedProxies,
		PublicOrigin:        d.cfg.PublicOrigin,
		DataDir:             d.cfg.DataDir,
		InstallPack:         d.InstallPack,
		SupportBundle:       d.supportBundle,
		BackupLibrary:       backupLibrary,
		RestoreLibrary:      d.restoreLibrary,
		RequestRestart:      d.RequestRestart,
		UpdateProduct:       updatepolicy.Product(),
		UpdateRequests:      d.updateRequests,
		// Stack, Config, etc. will be nil until simulation starts
	}

	d.apiServer = api.NewServer(serverCfg)

	// Set daemon controller on the API server
	// This allows the API to call our Start/Stop/Status methods
	d.apiServer.SetDaemonController(d)
	d.apiServer.SetCaptureController(d)

	d.announceSavedSessions()
	err := d.apiServer.Start()
	if err != nil {
		if d.storage != nil {
			closeErr := d.storage.Close()
			if closeErr != nil {
				logging.Errorf("Error closing storage during cleanup: %v", closeErr)
			}
		}

		return fmt.Errorf("start API server: %w", err)
	}

	d.recordTokenFile()
	d.raiseLoweredRadios()
	d.recoverSavedSessionsLocked()
	d.settleOrphanedRuns()
	d.startAttachmentPolicyWatch()

	return nil
}

// BoundAddr is the address the API listener actually bound to, which is not
// the configured one when the +1..+9 port fallback fired. It is empty before
// Start. Callers publish it so a second start can name the holder's real port.
func (d *Daemon) BoundAddr() string {
	if d.apiServer == nil {
		return ""
	}
	return d.apiServer.BoundAddr()
}

// CertificateFingerprint is that of the certificate the API listener serves, and
// empty before Start.
func (d *Daemon) CertificateFingerprint() string {
	if d.apiServer == nil {
		return ""
	}
	return d.apiServer.CertificateFingerprint()
}

// ReloadTokens re-reads the configured token source (file or env) and
// publishes the new token set to the API server. Returns the rotated
// token count and any error encountered while loading. On error no API
// token is accepted — the caller (typically the SIGHUP handler in
// cmd/niac) should log and keep serving: a browser session and the local
// command line still sign in.
//
// Sources, in precedence order — same as initialTokenStore:
//  1. TokenFile non-empty: re-read the JSON file.
//  2. TokenFile empty, Token non-empty: republish the single token as
//     ScopeReadWrite. An operator can
//     `export NIAC_API_TOKEN=<new>; kill -HUP <pid>` and the daemon
//     picks up the new value without restarting. cfg.Token is
//     re-read from the daemon's env on every call so the rotation
//     actually picks up the new value.
//  3. Neither set: clear the store. The non-loopback gate is a
//     startup-time check, not a per-request check, so this does not
//     change the listen address; new requests simply fall through to
//     the unauthed branch (matching Wave 1's loopback default).
func (d *Daemon) ReloadTokens() (int, error) {
	if d.apiServer == nil {
		return 0, errors.New("api server not started")
	}
	if d.cfg.TokenFile != "" {
		return d.apiServer.ReloadTokensFromFile()
	}
	envToken := os.Getenv("NIAC_API_TOKEN")
	switch {
	case envToken != "":
		d.apiServer.SetTokens(
			[]tokenstore.ScopedToken{{Value: envToken, Scope: tokenstore.ScopeReadWrite}},
		)
		return 1, nil
	case d.cfg.Token != "":
		// Fall back to the daemon's startup-captured token when the
		// env var has been unset between starts (rare but possible).
		d.apiServer.SetTokens(
			[]tokenstore.ScopedToken{{Value: d.cfg.Token, Scope: tokenstore.ScopeReadWrite}},
		)
		return 1, nil
	default:
		d.apiServer.SetTokens(nil)
		return 0, nil
	}
}

// TokenScopeCounts returns the number of active (read-only,
// read-write, admin) tokens in the API server's token store. Used by
// the SIGHUP handler to surface a useful audit line without leaking
// token values. Third return is the admin-token count (#743).
func (d *Daemon) TokenScopeCounts() (int, int, int) {
	if d.apiServer == nil {
		return 0, 0, 0
	}
	return d.apiServer.TokenScopeCounts()
}

// maxSimulationConfigSize limits the size of inline-posted simulation configs.
const maxSimulationConfigSize = 10 * 1024 * 1024 // 10MB limit

// loadSimulationConfig resolves either inline ConfigData or a cleaned ConfigPath into a Config.
// Inline data loads without a path; startGenerationLocked writes it to the
// session's own file only once the start is admitted.
func loadSimulationConfig(req api.SimulationRequest) (*config.Config, string, error) {
	switch {
	case req.ScenarioName != "":
		return loadNamedScenario(req.ScenarioName)
	case req.ConfigData != "":
		if len(req.ConfigData) > maxSimulationConfigSize {
			return nil, "", fmt.Errorf(
				"%w: %d bytes (got %d bytes)",
				ErrConfigDataExceedsMaxSize,
				maxSimulationConfigSize,
				len(req.ConfigData),
			)
		}
		configDir, err := inlineConfigDir()
		if err != nil {
			return nil, "", fmt.Errorf("%w: load configuration: %w", api.ErrSimulationConfigInvalid, err)
		}
		cfg, err := config.LoadYAMLBytesManaged(
			[]byte(req.ConfigData),
			configDir,
			simulationConfigRoots(),
		)
		if err != nil {
			return nil, "", fmt.Errorf("%w: load configuration: %w", api.ErrSimulationConfigInvalid, err)
		}
		return cfg, "", nil
	case req.ConfigPath != "":
		roots := simulationConfigRoots()
		cfg, managedPath, err := config.LoadYAMLManaged(req.ConfigPath, roots)
		if err != nil {
			return nil, "", fmt.Errorf(
				"%w: load configuration %s: %w", api.ErrSimulationConfigInvalid, req.ConfigPath, err,
			)
		}
		return cfg, managedPath, nil
	default:
		return nil, "", ErrConfigPathOrDataRequired
	}
}

// simulationConfigRoots lists the directories a simulation config may be
// named out of, and may name files in.
func simulationConfigRoots() []string {
	return scenarioroots.Under(libraryroot.Default())
}

func loadValidSimulationConfig(req api.SimulationRequest) (*config.Config, string, error) {
	cfg, path, err := loadSimulationConfig(req)
	if err != nil {
		return nil, "", err
	}
	result := config.NewValidator(path).Validate(cfg)
	if result.HasErrors() {
		return nil, "", fmt.Errorf("%w: %w", ErrInvalidSimulationConfig, result)
	}
	return cfg, path, nil
}

type compiledSimulationFabric struct {
	topology *fabric.Topology
}

func (d *Daemon) compileSimulationFabric(
	cfg *config.Config,
	req api.SimulationRequest,
) (compiledSimulationFabric, error) {
	if !fabric.IsRouted(cfg) {
		// A flat scenario needs an approved binding like any other. Only a
		// trunk session's stack reads the compiled binding (its wire tag), so a
		// direct or access flat session runs without a topology, as it always has.
		report := fabric.CompilePhysicalBinding(d.bindingFromRequest(req))
		if report.Safe && req.AttachmentMode != fabric.ModeTrunk {
			return compiledSimulationFabric{}, nil
		}
		return compiledFabricFromReport(report)
	}
	report := fabric.Compile(cfg, d.bindingFromRequest(req))
	return compiledFabricFromReport(report)
}

// defaultSessionID names the unnamed session.
const defaultSessionID = "default"

func inlineConfigDir() (string, error) {
	rawDir := os.Getenv("NIAC_CONFIGS_DIR")
	if rawDir == "" {
		// Prefer the home configs directory over CWD so daemon restarts find it.
		rawDir = "configs"
		if home, ok := scenarioroots.HomeConfigs(); ok {
			rawDir = home
		}
	}
	// Clean dir + reject any traversal so a hostile NIAC_CONFIGS_DIR
	// like "../../etc" can't escape its intended scope. The path is
	// always operator-controlled (daemon env) but the explicit barrier
	// lets static analysers see the check.
	cleanDir := filepath.Clean(rawDir)
	if strings.Contains(cleanDir, "..") {
		return "", fmt.Errorf("configs dir must not contain '..' components: %s", rawDir)
	}
	return cleanDir, nil
}

func e2eDryRunSimulation() bool {
	return strings.EqualFold(os.Getenv(e2eDryRunEnv), "1") ||
		strings.EqualFold(os.Getenv(e2eDryRunEnv), "true")
}

// StartSimulation starts a new simulation.
func (d *Daemon) StartSimulation(req api.SimulationRequest) error {
	generation, err := newRuntimeGeneration()
	if err != nil {
		return scrubConfigSecrets(err, nil)
	}
	// The name is read before an example is resolved: resolving turns it into
	// inline data, whose staged file name means nothing to the operator.
	name, _ := exampleReference(req)
	return scrubConfigSecrets(
		d.startGeneration(d.resolveExampleRequest(d.withDefaultBinding(req)), generation, name),
		nil,
	)
}

// startGeneration starts one session. configName is the scenario name the
// operator picked; empty names the session after its configuration file.
func (d *Daemon) startGeneration(req api.SimulationRequest, generation, configName string) error {
	d.changes.Lock()
	defer d.changes.Unlock()
	if d.stopping.Load() {
		return errStopping
	}
	return d.startGenerationLocked(req, generation, configName, false)
}

// startGenerationLocked holds the update run lock (ADR 0012) for the life of
// the simulation it starts: the simulation releases it when it stops. Caller
// holds d.changes, here and wherever a name ends in Locked, unless it says d.mu.
func (d *Daemon) startGenerationLocked(
	req api.SimulationRequest, generation, configName string, recovering bool,
) error {
	releaseRun, err := d.holdRunLock()
	if err != nil {
		return err
	}
	err = d.startHeldGenerationLocked(req, generation, configName, recovering, releaseRun)
	if err != nil {
		releaseRun()
	}
	return err
}

func (d *Daemon) startHeldGenerationLocked(
	req api.SimulationRequest, generation, configName string, recovering bool, releaseRun func(),
) (err error) {
	sessionID, binding, err := d.prepareSessionStart(req, recovering)
	if err != nil {
		return err
	}
	dryRun := e2eDryRunSimulation()

	cfg, configPath, err := d.loadAuthorizedSimulationConfig(req)
	if err != nil {
		return err
	}
	// From here a failure's text may quote the configuration: scrub its
	// credentials so the API may log the cause.
	defer func() { err = scrubConfigSecrets(err, cfg) }()
	// Per-config limits are already applied above. This is the daemon-wide
	// budget: without it the device ceiling would apply once per session and
	// so bound nothing.
	if err = d.admitSessionLocked(cfg); err != nil {
		return err
	}
	compiledFabric, err := d.compileSimulationFabric(cfg, req)
	if err != nil {
		return err
	}
	compiled := compiledFabric.topology
	var restore restoreRuntimeState
	if recovering {
		restore = d.runtimeStateRestorer(sessionID, generation)
	}
	resources, err := d.startResourcesAndRadios(req, cfg, compiled, dryRun, restore)
	if err != nil {
		return err
	}
	run := sessionRun{sessionID, generation}
	configPath, finish, err := d.stageRun(run, req.ConfigData, configPath, resources.stack, recovering)
	if err != nil {
		resources.stop()
		return err
	}
	committed := false
	defer func() { finish(committed) }()
	replaced := d.savedSession(sessionID)

	simulation := newSimulation(sessionID, binding, req, configPath, configName, cfg, compiled, resources)
	simulation.runtimeGeneration = generation
	if persistErr := d.commitSimulationGeneration(simulation, recovering); persistErr != nil {
		resources.stop()
		return fmt.Errorf("persist active simulation: %w", persistErr)
	}
	committed = true
	if !recovering {
		// A fresh start under a saved session's ID replaces its record.
		d.dropRecoveryFailure(sessionID)
	}

	simulation.releaseRun = releaseRun
	d.publishSimulation(simulation)
	d.settleReplacedRun(replaced, simulation)
	d.startRuntimeStateWriter(simulation)

	logging.Successf("✓ Simulation started on %s with %d devices", req.Interface, len(cfg.Devices))
	// The preflight warning again, for a start that skipped preflight.
	if !dryRun {
		if risk := hostIPv6AutoconfRisk(compiled); risk != nil {
			logging.Warningf("%s %s", risk.Message, risk.Hint)
		}
	}
	d.startConfiguredReplay(resources.replay, cfg, configPath, dryRun)
	return nil
}

func (d *Daemon) prepareSessionStart(req api.SimulationRequest, recovering bool) (string, fabric.Binding, error) {
	sessionID := req.SessionID
	if sessionID == "" {
		sessionID = defaultSessionID
	}
	// A start never replaces a running session: the operator stops it first,
	// so nothing running is torn down by a start that names it by mistake.
	if d.sessions.get(sessionID) != nil {
		return "", fabric.Binding{}, sessionAlreadyRunning(sessionID)
	}
	binding := d.bindingFromRequest(req)
	if err := d.sessions.validateBinding(sessionID, binding); err != nil {
		return "", fabric.Binding{}, err
	}
	if err := hostInterfaceRefusal(hostInterfaceNames, req.Interface, e2eDryRunSimulation(), !recovering); err != nil {
		return "", fabric.Binding{}, err
	}
	return sessionID, binding, nil
}

func newSimulation(
	sessionID string,
	binding fabric.Binding,
	req api.SimulationRequest,
	configPath, configName string,
	cfg *config.Config,
	compiled *fabric.Topology,
	resources simulationResources,
) *Simulation {
	intent := req
	intent.SessionID = sessionID
	intent.ConfigPath = configPath
	intent.ConfigData = ""
	intent.ScenarioName = ""
	if configName == "" {
		configName = filepath.Base(configPath)
	}
	return &Simulation{
		SessionID:  sessionID,
		Request:    intent,
		Interface:  req.Interface,
		Binding:    binding,
		ConfigPath: configPath,
		ConfigName: configName,
		StartedAt:  time.Now(),
		engine:     resources.engine,
		stack:      resources.stack,
		cfg:        cfg,
		fabric:     compiled,
		replay:     resources.replay,
		cancel:     resources.cancel,
		close:      resources.close,
		radios:     resources.radios,
	}
}

func (d *Daemon) startConfiguredReplay(
	manager api.ReplayManager,
	cfg *config.Config,
	configPath string,
	dryRun bool,
) {
	if !dryRun && manager != nil &&
		cfg.CapturePlayback != nil &&
		strings.TrimSpace(cfg.CapturePlayback.FileName) != "" {
		fileName := resolvePlaybackPath(cfg.CapturePlayback.FileName, configPath)
		_, replayErr := manager.Start(api.ReplayRequest{
			File:   fileName,
			LoopMs: cfg.CapturePlayback.LoopTime,
			Scale:  cfg.CapturePlayback.ScaleTime,
		})
		if replayErr != nil {
			logging.Warningf("PCAP playback auto-start failed: %v", replayErr)
		} else {
			logging.Successf("✓ PCAP playback auto-started: %s", fileName)
		}
	}
}

func (d *Daemon) loadAuthorizedSimulationConfig(
	req api.SimulationRequest,
) (*config.Config, string, error) {
	cfg, configPath, err := loadValidSimulationConfig(req)
	if err != nil {
		return nil, "", err
	}
	if countErr := api.ValidateConfigDeviceCount(cfg, d.deviceBudget()); countErr != nil {
		return nil, "", countErr
	}
	if runtimeErr := config.ValidateRuntimeRequirements(cfg); runtimeErr != nil {
		return nil, "", runtimeErr
	}
	return cfg, configPath, nil
}

// resolvePlaybackPath turns a (possibly relative) capture_playbacks file_name
// into an absolute path. Relative paths resolve against the directory holding
// the config file — same convention as the legacy CLI's include_path handling.
func resolvePlaybackPath(fileName, configPath string) string {
	if filepath.IsAbs(fileName) {
		return fileName
	}
	if configPath == "" {
		return fileName
	}
	return filepath.Join(filepath.Dir(configPath), fileName)
}

// StopSimulation stops the current simulation, whether or not its scenario is kept elsewhere.
func (d *Daemon) StopSimulation(sessionID string) error {
	return d.stopSession(sessionID, discardUnsaved)
}

func (d *Daemon) stopSession(sessionID string, may savedOrDiscarded) error {
	d.changes.Lock()
	defer d.changes.Unlock()
	sim := d.simulation
	if sessionID != "" {
		if sim = d.sessions.get(sessionID); sim == nil {
			return api.ErrSimulationSessionNotFound
		}
	}
	if sim == nil {
		return ErrNoSimulationRunning
	}
	if may == onlySaved && d.losesScenario(sessionRun{sim.SessionID, sim.runtimeGeneration}, sim.ConfigPath) {
		return &api.UnsavedScenarioError{SessionID: sim.SessionID}
	}
	return scrubConfigSecrets(d.stopSimulationLocked(sim, true), sim.cfg)
}

func (d *Daemon) stopSimulationLocked(sim *Simulation, clearIntent bool) error {
	if clearIntent {
		if clearErr := d.persistSessionsExcluding(sim.SessionID); clearErr != nil {
			return fmt.Errorf("clear active simulation: %w", clearErr)
		}
	}

	d.withdrawSimulation(sim)
	d.stopSimulation(sim)
	if sim.releaseRun != nil {
		sim.releaseRun()
	}
	d.settleRuntimeState(sim, clearIntent)
	if clearIntent {
		d.discardRun(sessionRun{sim.SessionID, sim.runtimeGeneration}, sim.ConfigPath)
		// A shutdown keeps its sessions for the next start, so only an
		// operator's stop of the last one lets a waiting update go ahead.
		if d.sessions.len() == 0 {
			d.reraiseUpdateRequest()
		}
	}

	logging.Infof("Simulation stopped")

	return nil
}

// SelectSimulation makes one running session the target of runtime API surfaces.
func (d *Daemon) SelectSimulation(sessionID string) error {
	d.changes.Lock()
	defer d.changes.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	sim := d.sessions.get(sessionID)
	if sim == nil {
		return api.ErrSimulationSessionNotFound
	}
	d.simulation = sim
	if d.apiServer != nil {
		d.apiServer.SelectSimulation(sessionID)
	}
	return nil
}

func (d *Daemon) stopSimulation(sim *Simulation) {
	stopRuntimeStateWriter(sim)
	simulationResources{
		engine: sim.engine,
		stack:  sim.stack,
		replay: sim.replay,
		cancel: sim.cancel,
		close:  sim.close,
		radios: sim.radios,
	}.stop()
	if d.storage != nil && sim.stack != nil && sim.cfg != nil {
		stats := sim.stack.GetStats()
		if err := d.storage.AddRun(storage.RunRecord{
			StartedAt:       sim.StartedAt,
			Duration:        time.Since(sim.StartedAt),
			Interface:       sim.Interface,
			ConfigName:      sim.ConfigName,
			DeviceCount:     len(sim.cfg.Devices),
			PacketsSent:     stats.PacketsSent,
			PacketsReceived: stats.PacketsReceived,
			Errors:          stats.Errors,
		}); err != nil {
			logging.Errorf("The run was not added to the history: %v", err)
		}
	}
}

// GetStatus returns the current simulation status.
func (d *Daemon) GetStatus() api.SimulationStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()

	capacity := d.aggregateUsageLocked()
	status := api.SimulationStatus{
		HistoryAside: d.historyAside.names(),
		Running:      d.simulation != nil,
		Recovery:     d.recovery,
		Capacity:     &capacity,
	}
	if d.sessions != nil {
		ids := make([]string, 0, d.sessions.len())
		for id := range d.sessions.sessions {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		for _, id := range ids {
			session := d.sessions.get(id)
			status.Sessions = append(status.Sessions, d.simulationStatusLocked(
				session, d.simulation != nil && d.simulation.SessionID == id,
			))
		}
	}

	if d.simulation != nil {
		selected := d.simulationStatusLocked(d.simulation, true)
		selected.Sessions = status.Sessions
		selected.Recovery = status.Recovery
		selected.Capacity = status.Capacity
		selected.HistoryAside = status.HistoryAside
		return selected
	}

	return status
}

func expandPath(path string) string {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err == nil {
			path = filepath.Join(home, path[1:])
		}
	}
	// Clean the path to remove any .. or . elements
	return filepath.Clean(path)
}

// compiledFabricFromReport turns a compiler report into the daemon's internal
// result, carrying the diagnostics out as structure rather than as text so the
// API can answer a configuration error with the same list preflight shows.
func compiledFabricFromReport(report fabric.Report) (compiledSimulationFabric, error) {
	if !report.Safe {
		return compiledSimulationFabric{}, fabric.NewUnsafeTopologyError(report.Diagnostics)
	}
	return compiledSimulationFabric{topology: &report.Topology}, nil
}
