// Package daemon provides a long-running service that can start/stop NIAC simulations dynamically
package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	frl "github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
	"github.com/MustardSeedNetworks/foundation/pkg/supervise"
	"github.com/gopacket/gopacket"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/api/builtins"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/approvehelper"
	"github.com/MustardSeedNetworks/niac-go/internal/attachpolicy"
	"github.com/MustardSeedNetworks/niac-go/internal/capacity"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/replay"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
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
	// CertFile / KeyFile are explicit PEM paths; empty triggers
	// auto-generation under CertDir.
	CertFile string
	KeyFile  string
	// TrustedProxies are the CIDRs whose X-Forwarded-For may name the client
	// the per-IP rate limiter counts against (#2174). Empty leaves loopback
	// as the only trusted hop.
	TrustedProxies frl.TrustedProxies
	// AttachmentPolicies are operator-owned permissions for routed physical
	// bindings. An administrator's approval adds to them at run time, so the
	// daemon reads them only through Daemon.AttachmentPolicies.
	AttachmentPolicies []fabric.PhysicalAttachmentPolicy
	// AttachmentPolicyFile is the policy file an approval is written to, the
	// same one AttachmentPolicies was read from, and AttachmentPolicyTrust
	// says whose files it accepts. An empty path records no approval.
	AttachmentPolicyFile  string
	AttachmentPolicyTrust attachpolicy.Trust
	// AttachmentRecorder records an approval in AttachmentPolicyFile for a
	// daemon that cannot write it: the Linux service account, through the
	// root helper behind niac-attachment-approve.socket (ADR 0011). Nil
	// where the daemon writes the file itself or has no helper.
	AttachmentRecorder func(attachpolicy.Policy) (approvehelper.Reply, error)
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
	examples      exampleDocs // shipped examples' start documents, each built once

	// policyMu guards cfg.AttachmentPolicies, which an administrator's
	// approval extends at run time. It also serialises approvals, so two
	// cannot interleave their file edits.
	policyMu sync.RWMutex
	// policyWatch reloads the policy file when it changes; nil without one.
	policyWatch *supervise.Group
	// listInterfaces lists the host's capture interfaces; an approval
	// names one of them or nothing.
	listInterfaces func() ([]string, error)

	// maxDevices is the device budget for every session together, derived from
	// the memory this process may use (internal/capacity) when it is built.
	// Read it through deviceBudget.
	maxDevices int

	mu         sync.RWMutex
	simulation *Simulation
	sessions   *sessionRegistry
	trunks     map[string]*managedTrunkCapture
	recovery   *api.SimulationRecovery
	// migrationFailures maps each saved scenario the start-up migration could
	// not bring up to the schema to why, for the recovery card.
	migrationFailures map[string]error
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
	// runtimeWriter supervises the durable runtime-state writer for this session.
	runtimeWriter     *supervise.Group
	runtimeGeneration string
}

type simulationResources struct {
	engine *capture.Engine
	stack  *protocols.Stack
	replay api.ReplayManager
	cancel context.CancelFunc
	close  func()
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

// NewDaemon creates a new daemon instance.
func NewDaemon(cfg Config) (*Daemon, error) {
	daemon := &Daemon{
		cfg:                    cfg,
		listInterfaces:         hostInterfaceNames,
		maxDevices:             capacity.MaxDevices(),
		sessions:               newSessionRegistry(),
		trunks:                 make(map[string]*managedTrunkCapture),
		startSimulation:        startSimulationResources,
		captureInterfaceExists: capture.InterfaceExists,
		newCaptureEngine: func(name string, debugLevel int) (captureEngine, error) {
			return capture.New(name, debugLevel)
		},
		captureRunner: func(
			ctx context.Context,
			engine captureEngine,
			handler func(gopacket.Packet),
		) error {
			return engine.StartCaptureContext(ctx, handler)
		},
	}

	// Open storage if enabled
	if cfg.StoragePath != "" && cfg.StoragePath != "disabled" {
		// SECURITY: Check for path traversal in the INPUT before filepath.Clean
		// strips it. Cleaning first would let "/etc/../etc/passwd" slip through.
		if strings.Contains(cfg.StoragePath, "..") {
			return nil, fmt.Errorf(
				"storage path must not contain '..' components: %s",
				cfg.StoragePath,
			)
		}

		storagePath := expandPath(cfg.StoragePath)

		var err error

		daemon.storage, err = storage.Open(storagePath, cfg.StorageKeep)
		if err != nil {
			return nil, fmt.Errorf("open storage: %w", err)
		}
	}

	return daemon, nil
}

// Start starts the daemon's API server.
func (d *Daemon) Start() error {
	// Before the library opens or recovery restarts anything from disk.
	d.migrateSavedScenarios()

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
		DataDir:             d.cfg.DataDir,
		InstallPack:         d.InstallPack,
		// Stack, Config, etc. will be nil until simulation starts
	}

	d.apiServer = api.NewServer(serverCfg)

	// Set daemon controller on the API server
	// This allows the API to call our Start/Stop/Status methods
	d.apiServer.SetDaemonController(d)
	d.apiServer.SetCaptureController(d)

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

	d.recoverActiveSimulation()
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

// ReloadTokens re-reads the configured token source (file or env) and
// publishes the new token set to the API server. Returns the rotated
// token count and any error encountered while loading. On error the
// previously-active tokens stay in effect — the caller (typically the
// SIGHUP handler in cmd/niac) should log and keep serving.
//
// Sources, in precedence order — same as initialTokenStore:
//  1. TokenFile non-empty: re-read the JSON file.
//  2. TokenFile empty, Token non-empty: republish the single token as
//     ScopeReadWrite. This is the back-compat path: an operator can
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

// Shutdown gracefully shuts down the daemon.
func (d *Daemon) Shutdown(ctx context.Context) error {
	// Preserve active launch intent across process and host restarts.
	d.mu.Lock()
	if d.sessions != nil {
		for d.sessions.len() > 0 {
			d.simulation = d.sessions.first()
			if stopErr := d.stopSimulationLocked(false); stopErr != nil {
				logging.Errorf("Error stopping simulation: %v", stopErr)
				break
			}
		}
	}
	d.mu.Unlock()

	// Stop standalone capture if running. StopCapture is idempotent so
	// the no-capture case is a fast nil return.
	if captureErr := d.StopCapture(); captureErr != nil {
		logging.Errorf("Error stopping standalone capture: %v", captureErr)
	}

	d.stopAttachmentPolicyWatch(ctx)

	// Shutdown API server
	if d.apiServer != nil {
		shutdownErr := d.apiServer.Shutdown(ctx)
		if shutdownErr != nil {
			return fmt.Errorf("shutdown API server: %w", shutdownErr)
		}
	}

	// Close storage
	if d.storage != nil {
		closeErr := d.storage.Close()
		if closeErr != nil {
			logging.Errorf("Error closing storage: %v", closeErr)
		}
	}

	return nil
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
			return nil, "", fmt.Errorf("%w: load configuration: %w", api.ErrSimulationConfigInvalid, err)
		}
		return cfg, managedPath, nil
	default:
		return nil, "", ErrConfigPathOrDataRequired
	}
}

// simulationConfigRoots lists the directories a simulation config may be
// named out of. NIAC_CONFIGS_DIR replaces the built-in configs locations
// instead of preceding them, so a daemon started against isolated directories
// cannot resolve a config out of the invoking user's $HOME (P1-16). The
// library root and the template search path are governed by their own
// settings and stay in the list either way.
func simulationConfigRoots() []string {
	roots := []string{filepath.Join(library.DefaultRoot(), string(library.KindNetworks))}
	if custom := os.Getenv("NIAC_CONFIGS_DIR"); custom != "" {
		roots = append([]string{custom}, roots...)
	} else {
		roots = append(roots,
			"configs",
			"/var/lib/niac/configs",
			os.ExpandEnv("$HOME/.niac/configs"),
		)
	}
	return append(roots, builtins.Dirs()...)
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
		// Prefer $HOME/.niac/configs over CWD so daemon restarts find it.
		if home, err := os.UserHomeDir(); err == nil {
			rawDir = filepath.Join(home, ".niac", "configs")
		} else {
			rawDir = "configs"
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
		d.startGeneration(d.resolveExampleRequest(d.withDefaultBinding(req)), generation, name, false),
		nil,
	)
}

// startGeneration starts one session. configName is the scenario name the
// operator picked; empty names the session after its configuration file.
func (d *Daemon) startGeneration(req api.SimulationRequest, generation, configName string, recovering bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.startGenerationLocked(req, generation, configName, recovering)
}

func (d *Daemon) startGenerationLocked(
	req api.SimulationRequest, generation, configName string, recovering bool,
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
	resources, err := d.startResourcesForRequest(req, cfg, compiled, dryRun, restore)
	if err != nil {
		resources.stop()
		return err
	}
	committed := false
	if req.ConfigData != "" {
		var finish func(bool)
		configPath, finish, err = stageInlineSessionConfig(req.ConfigData, sessionID, generation)
		if err != nil {
			resources.stop()
			return fmt.Errorf("persist inline config: %w", err)
		}
		defer func() { finish(committed) }()
	}

	simulation := newSimulation(sessionID, binding, req, configPath, configName, cfg, compiled, resources)
	simulation.runtimeGeneration = generation
	if persistErr := d.commitSimulationGeneration(simulation, recovering); persistErr != nil {
		resources.stop()
		d.clearRuntimeState(sessionID, generation)
		return fmt.Errorf("persist active simulation: %w", persistErr)
	}
	committed = true
	if !recovering {
		// A fresh start under a saved session's ID replaces its record.
		d.dropRecoveryFailureLocked(sessionID)
	}

	d.publishSimulation(simulation)
	d.startRuntimeStateWriter(simulation)

	logging.Successf("✓ Simulation started on %s with %d devices", req.Interface, len(cfg.Devices))
	d.startConfiguredReplay(resources.replay, cfg, configPath, dryRun)
	return nil
}

func (d *Daemon) prepareSessionStart(req api.SimulationRequest, recovering bool) (string, fabric.Binding, error) {
	if d.sessions == nil {
		d.sessions = newSessionRegistry()
	}
	if d.trunks == nil {
		d.trunks = make(map[string]*managedTrunkCapture)
	}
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
	if err := hostInterfaceRefusal(req.Interface, e2eDryRunSimulation(), !recovering); err != nil {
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

// StopSimulation stops the current simulation.
func (d *Daemon) StopSimulation(sessionID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if sessionID != "" {
		if d.sessions == nil || d.sessions.get(sessionID) == nil {
			return api.ErrSimulationSessionNotFound
		}
		d.simulation = d.sessions.get(sessionID)
	}

	var cfg *config.Config
	if d.simulation != nil {
		cfg = d.simulation.cfg
	}
	return scrubConfigSecrets(d.stopSimulationLocked(true), cfg)
}

func (d *Daemon) stopSimulationLocked(clearIntent bool) error {
	if d.simulation == nil {
		return ErrNoSimulationRunning
	}
	if clearIntent {
		if clearErr := d.persistSessionsExcluding(d.simulation.SessionID); clearErr != nil {
			return fmt.Errorf("clear active simulation: %w", clearErr)
		}
	}

	sim := d.simulation
	d.sessions.remove(sim.SessionID)
	if d.apiServer != nil {
		d.apiServer.RemoveSimulation(sim.SessionID)
	}
	d.simulation = d.sessions.first()
	if d.apiServer != nil {
		if d.simulation == nil {
			d.apiServer.ClearSimulation()
		} else {
			d.apiServer.SelectSimulation(d.simulation.SessionID)
		}
	}
	d.stopSimulation(sim)
	d.settleRuntimeState(sim, clearIntent)
	if clearIntent {
		d.removeInlineConfig(sim.SessionID, sim.runtimeGeneration)
	}

	logging.Infof("Simulation stopped")

	return nil
}

// Publishing a second session must not redirect unscoped readers from the first.
func (d *Daemon) publishSimulation(sim *Simulation) {
	d.sessions.add(sim.SessionID, sim)
	adopt := d.simulation == nil || d.simulation.SessionID == sim.SessionID
	if adopt {
		d.simulation = sim
	}
	if d.apiServer == nil {
		return
	}
	d.apiServer.UpdateSimulationSession(
		sim.SessionID,
		sim.stack,
		sim.cfg,
		sim.ConfigPath,
		sim.Interface,
		sim.replay,
	)
	if adopt {
		d.apiServer.SelectSimulation(sim.SessionID)
	}
}

// SelectSimulation makes one running session the target of runtime API surfaces.
func (d *Daemon) SelectSimulation(sessionID string) error {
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
	}.stop()
	if d.storage != nil && sim.stack != nil && sim.cfg != nil {
		stats := sim.stack.GetStats()
		_ = d.storage.AddRun(storage.RunRecord{
			StartedAt:       sim.StartedAt,
			Duration:        time.Since(sim.StartedAt),
			Interface:       sim.Interface,
			ConfigName:      sim.ConfigName,
			DeviceCount:     len(sim.cfg.Devices),
			PacketsSent:     stats.PacketsSent,
			PacketsReceived: stats.PacketsReceived,
			Errors:          stats.Errors,
		})
	}
}

// GetStatus returns the current simulation status.
func (d *Daemon) GetStatus() api.SimulationStatus {
	d.mu.RLock()
	defer d.mu.RUnlock()

	capacity := d.aggregateUsageLocked()
	status := api.SimulationStatus{
		Running:  d.simulation != nil,
		Recovery: d.recovery,
		Capacity: &capacity,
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
		return selected
	}

	return status
}

// simulationStatusLocked builds one session's status with the health of its stack
// workers and shared trunk. A session whose workers or trunk capture died still
// "runs" but cannot exchange a frame, so its status has to carry that or an
// operator reads it as healthy. Caller holds d.mu.
func (d *Daemon) simulationStatusLocked(sim *Simulation, selected bool) api.SimulationStatus {
	status := simulationStatus(sim, selected)
	if failure := sim.stack.WorkerFailure(); failure != "" {
		status.Degraded = true
		status.DegradedReason = failure
	} else if transport := sim.stack.TransportFailure(); transport != "" {
		status.Degraded = true
		status.DegradedReason = transport
	}
	if sim.Binding.Mode != fabric.ModeTrunk {
		return status
	}
	managed, ok := d.trunks[sim.Interface]
	if !ok {
		return status
	}
	health := managed.capture.health(sim.Interface)
	status.Capture = &health
	if !health.Healthy {
		status.Degraded = true
		status.DegradedReason = health.Error
	}
	return status
}

func simulationStatus(sim *Simulation, selected bool) api.SimulationStatus {
	status := api.SimulationStatus{
		SessionID:      sim.SessionID,
		Selected:       selected,
		Running:        true,
		Interface:      sim.Interface,
		AttachmentMode: sim.Binding.Mode,
		PhysicalVLAN:   sim.Binding.AccessVLAN,
		ConfigPath:     sim.ConfigPath,
		ConfigName:     sim.ConfigName,
		StartedAt:      sim.StartedAt,
		UptimeSeconds:  time.Since(sim.StartedAt).Seconds(),
	}
	// Prefer the running stack's config: it is replaced by ReloadConfig, whereas
	// sim.cfg is captured at session start and never reassigned, so it goes stale
	// the moment a device is added or removed (D13).
	if live := sim.stack.Config(); live != nil {
		status.DeviceCount = live.DeviceCount()
	} else if sim.cfg != nil {
		status.DeviceCount = sim.cfg.DeviceCount()
	}
	if sim.fabric != nil && sim.stack != nil {
		stats := sim.stack.GetStats()
		topology, ok := sim.stack.RuntimeFabricTopology()
		if !ok {
			topology = *sim.fabric
		}
		status.Fabric = &api.SimulationFabricStatus{
			Topology: topology, Forwarded: stats.FabricForwarded, Drops: stats.FabricDrops,
			DropReasons: stats.FabricDropReasons,
			Received:    stats.PacketsReceived, Transmitted: stats.PacketsSent,
		}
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

// newReplayController returns the API's replay manager over a
// replay.Controller bound to engine.
func newReplayController(engine capture.PacketSender, debugLevel int) api.ReplayManager {
	return replayManager{controller: replay.New(engine, debugLevel)}
}

// replayManager serves a replay.Controller as api.ReplayManager. The replay
// package owns its request and state types and the API owns the wire DTOs;
// the daemon maps between them so neither imports the other (#2434).
type replayManager struct {
	controller *replay.Controller
}

func (m replayManager) Status() api.ReplayState {
	return api.ReplayState(m.controller.Status())
}

func (m replayManager) Start(req api.ReplayRequest) (api.ReplayState, error) {
	state, err := m.controller.Start(replay.Request{
		File:      req.File,
		LoopMs:    req.LoopMs,
		Scale:     req.Scale,
		RateMode:  req.RateMode,
		Pps:       req.Pps,
		MbpsCap:   req.MbpsCap,
		LoopCount: req.LoopCount,
		BPFFilter: req.BPFFilter,
		RootDir:   req.RootDir,
		Uploaded:  req.Uploaded,
	})
	return api.ReplayState(state), err
}

func (m replayManager) Stop() (api.ReplayState, error) {
	state, err := m.controller.Stop()
	return api.ReplayState(state), err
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
