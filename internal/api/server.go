// Package api provides the REST API server and web UI for NIAC.
//
// The API server exposes endpoints for:
//   - Configuration management (read, update, validate)
//   - Statistics and monitoring (runtime stats, device info, topology)
//   - PCAP replay control (upload, start, stop)
//   - Alert configuration (threshold-based notifications)
//   - Simulation control in daemon mode (start, stop, status)
//
// Security features include:
//   - Bearer token authentication
//   - CSRF protection on state-changing endpoints
//   - Per-IP rate limiting (100 req/s with burst of 200)
//   - Comprehensive input validation
//   - Panic recovery middleware
//   - Security headers (CSP, X-Frame-Options, etc.)
//
// The server can operate in two modes:
//   - Standard mode: API for a running simulation
//   - Daemon mode: Full simulation lifecycle control via API
package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/topology"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"

	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/csrf"
	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
	"github.com/MustardSeedNetworks/foundation/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"

	"github.com/MustardSeedNetworks/niac-go/internal/capacity"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

const (
	// MaxRequestBodySize is the maximum size for API request bodies (1MB).
	MaxRequestBodySize = 1 << 20 // 1MB
	// MaxScenarioConfigSize bounds authored scenario YAML independently from
	// ordinary API payloads. It matches the daemon and UI limits so every
	// supported generated pack can pass through preflight and start unchanged.
	MaxScenarioConfigSize = 10 << 20 // 10MiB
	// MaxScenarioRequestBodySize covers worst-case JSON escaping of scenario YAML.
	MaxScenarioRequestBodySize = MaxScenarioConfigSize*6 + 1<<10
	// MaxWalkImportSize bounds raw text from an imported or captured SNMP
	// walk. The JSON request cap allows for escaping overhead.
	MaxWalkImportSize = 16 << 20 // 16MiB
	// MaxWalkImportBodySize allows each raw byte to become a six-byte JSON Unicode escape.
	MaxWalkImportBodySize = MaxWalkImportSize*6 + 1<<10
	// MaxPCAPUploadSize is the maximum size for a raw (decoded) PCAP file
	// upload (100MB) — this is the number advertised to users/UI copy and
	// is checked AFTER base64 decoding.
	MaxPCAPUploadSize = 100 << 20 // 100MB

	// MaxPCAPBase64Len is the maximum length of the base64-encoded PCAP
	// payload that decodes to at most MaxPCAPUploadSize raw bytes. Base64
	// expands data by 4/3 (each 3 raw bytes -> 4 encoded chars), and the
	// encoded output length always rounds up to a multiple of 4 via padding,
	// i.e. 4*ceil(N/3). Computed here as a ceiling division
	// (N+base64Ratio-1)/base64Ratio so an exactly-100MiB raw capture is
	// never rejected by an off-by-a-few-bytes floor-division error.
	MaxPCAPBase64Len = 4 * ((MaxPCAPUploadSize + base64Ratio - 1) / base64Ratio)

	// MaxPCAPUploadBodySize caps the raw HTTP request body for the PCAP
	// upload/replay endpoints (enforced via http.MaxBytesReader in
	// decodeJSONStrict, before any base64 decoding happens).
	//
	// Bug #1e: this cap used to reuse MaxPCAPUploadSize (100MB) directly for
	// the whole JSON body. A 100MB raw pcap — the max the UI advertises —
	// base64-encodes to ~137MB, so the JSON body blew past the 100MB body
	// cap and every upload was rejected with a bare 413 well below the
	// advertised limit (uploads actually failed around ~74MB raw). The body
	// cap must instead cover the base64 expansion plus the small JSON
	// envelope around it:
	//   MaxPCAPBase64Len      ≈ 139,810,136 bytes (~133.34MiB) for 100MiB raw
	//   + JSON envelope         (field names/braces/quotes/filename — at
	//                            most a few hundred bytes)
	//   + pcapEnvelopeMargin  = 2MiB safety margin
	//   ≈ 133.34MiB + ~2MiB, rounded up to a clean 140MiB
	// so a genuine 100MiB raw capture always fits comfortably under the cap.
	MaxPCAPUploadBodySize = 140 << 20 // 140MiB

	// MaxLibraryBundleUploadSize is the maximum size for a raw (decoded)
	// content bundle upload (512MB gzip-tar) — the number advertised to
	// users/UI copy, checked AFTER base64 decoding. content.Extract applies
	// its own independent per-file (256MiB) and total-uncompressed (4GiB)
	// caps once the tar is unpacked; this is the outer transfer-size guard.
	MaxLibraryBundleUploadSize = 512 << 20 // 512MB

	// MaxLibraryInstallBodySize caps the raw HTTP request body for the
	// content-bundle install endpoint (enforced via http.MaxBytesReader in
	// decodeJSONStrict, before any base64 decoding happens). Same expansion
	// math as MaxPCAPUploadBodySize (bug #1e): base64 inflates by 4/3, so
	// the cap must cover that plus the small JSON envelope around it —
	//   512MiB raw -> ~682.67MiB base64 -> +2MiB margin -> rounded up to a
	// clean 700MiB, so a genuine 512MiB raw bundle always fits comfortably.
	MaxLibraryInstallBodySize = 700 << 20 // 700MiB

	// DefaultRateLimit is the default requests per second allowed per IP.
	DefaultRateLimit = 100
	// DefaultBurst is the default burst size for rate limiting.
	DefaultBurst = 200

	// UploadRateLimit controls per-endpoint limits for upload operations.
	UploadRateLimit = 5 // 5 requests per second
	// UploadBurst is the burst allowance paired with UploadRateLimit.
	UploadBurst = 10
	// WriteRateLimit controls per-endpoint limits for write operations.
	WriteRateLimit = 20 // 20 requests per second
	// WriteBurst is the burst allowance paired with WriteRateLimit.
	WriteBurst = 40
	// FileRateLimit controls per-endpoint limits for file listing operations.
	FileRateLimit = 30 // 30 requests per second
	// FileBurst is the burst allowance paired with FileRateLimit.
	FileBurst = 60
	// WalkRateLimit controls per-endpoint limits for walk file operations.
	WalkRateLimit = 10 // 10 requests per second
	// WalkBurst is the burst allowance paired with WalkRateLimit.
	WalkBurst = 20
	// AuthRateLimit bounds the public login, setup, refresh and recovery
	// routes per client. It is a flood guard, sized so that loading the
	// sign-in page a few times in a row (each load asks for the setup and
	// recovery status) is never refused; password guessing is bounded by the
	// login guard's lockout behind it.
	AuthRateLimit = 5 // 5 requests per second
	// AuthBurst is the burst allowance paired with AuthRateLimit.
	AuthBurst = 30

	// ErrMsgRequestBodyTooLarge is the error message when HTTP request body is too large.
	ErrMsgRequestBodyTooLarge = "http: request body too large"

	// Validation and limit constants.
	maxURLLength        = 2048        // max webhook URL length
	maxInterfaceNameLen = 15          // Linux IFNAMSIZ limit
	maxPathLength       = 4096        // max file path length
	maxQueryParamLen    = 1024        // max query parameter length
	maxLoopMs           = 86400000    // max loop ms (24 hours)
	maxScaleFactor      = 1000.0      // max scale factor
	maxReplayPPS        = 10_000_000  // max replay rate (packets/sec)
	maxReplayMbps       = 1_000_000.0 // max replay throughput cap (Mbps)
	maxReplayLoopCount  = 1_000_000   // max bounded replay passes
	maxBPFFilterLen     = 1024        // max replay BPF filter expression length
	truncateErrorValue  = 50          // truncate value for error messages
	protocolCapacity    = 8           // initial protocol slice capacity
	historyListLimit    = 20          // limit for history listing
	maxFileEntries      = 200         // max file entries to return

	// HTTP server timeout constants.
	httpReadTimeout       = 10 // seconds
	httpWriteTimeout      = 10 // seconds
	httpIdleTimeout       = 60 // seconds
	httpReadHeaderTimeout = 5  // seconds

	// Background task interval constants.
	rateLimiterCleanupMins = 5 // minutes between rate limiter cleanup
	alertTickerSecs        = 5 // seconds between alert checks
	// alertCooldown is the quiet period after a threshold alert. The packet
	// total is cumulative, so once it crosses the threshold it stays across
	// it: without a cooldown a crossing re-notified on every tick, for the
	// life of the simulation.
	alertCooldown      = 15 * time.Minute
	webhookTimeoutSecs = 5 // seconds for webhook timeout

	// Bit shift constants for IP parsing.
	bitShift24 = 24
	bitShift16 = 16
	bitShift8  = 8

	// Base64 encoding ratio (4/3).
	base64Ratio = 3
)

// Sentinel errors for API server.
var (
	ErrAPIServerRequiresStackAndConfig = errors.New(
		"api server requires stack and config references",
	)
	ErrPcapFilePathOrDataRequired  = errors.New("pcap file path or data is required")
	ErrPCAPDataExceedsSizeLimit    = errors.New("PCAP data exceeds size limit (max 100MB)")
	ErrDecodedPCAPExceedsSizeLimit = errors.New("decoded PCAP exceeds size limit (max 100MB)")
	ErrPathIsADirectory            = errors.New("path is a directory")
	ErrConfigPathNotAvailable      = errors.New("config path not available")
	ErrConfigFileNotFound          = errors.New("config file not found")
	ErrUnsupportedFileKind         = errors.New("unsupported file kind")
	ErrNotADirectory               = errors.New("path is not a directory")
	ErrPathOutsideRoot             = errors.New("path is outside allowed directory")
)

// errDataDirRequired is a wiring bug: the daemon always passes its data
// directory, where the human login keeps its private files.
var errDataDirRequired = errors.New("api: ServerConfig.DataDir is required")

// errNonLoopbackRequiresToken refuses startup when --listen targets a
// non-loopback address without an API token. The message must be helpful
// because operators will hit this the first time they expose the API
// beyond 127.0.0.1 — see task #88 part 1.
var errNonLoopbackRequiresToken = errors.New(
	"niac refuses to bind a non-loopback address without an API token.\n" +
		"Set NIAC_API_TOKEN=<value> or pass --api-token=<value>.\n" +
		"If you want loopback-only (no auth), set --listen=127.0.0.1")

// errAuthDisabledNonLoopback refuses startup when NIAC_AUTH_DISABLED=true is
// set on a non-loopback bind: the variable must never open a network-reachable
// admin API. Loopback needs no opt-out, since a tokenless loopback daemon is
// already the (temporary) local mode.
var errAuthDisabledNonLoopback = errors.New(
	"niac refuses NIAC_AUTH_DISABLED=true on a non-loopback address.\n" +
		"Unset it and set NIAC_API_TOKEN=<value>, or bind loopback with --listen=127.0.0.1")

// AlertConfig controls basic threshold-based alerting.
type AlertConfig struct {
	PacketsThreshold uint64 `json:"packetsThreshold"`
	WebhookURL       string `json:"webhookUrl"`
}

// ReplayRequest represents a packet replay request.
type ReplayRequest struct {
	File       string  `json:"file"`
	LoopMs     int     `json:"loopMs"`
	Scale      float64 `json:"scale"`
	InlineData string  `json:"data,omitempty"`
	Uploaded   bool    `json:"-"`
	// RateMode paces the replay: "" / "timing" honors original inter-packet
	// timing (× Scale); "topspeed" sends back-to-back; "pps" holds Pps
	// packets/sec; "mbps" caps average throughput at MbpsCap. Pps/MbpsCap are
	// only read in their matching mode.
	RateMode string  `json:"rateMode,omitempty"`
	Pps      float64 `json:"pps,omitempty"`
	MbpsCap  float64 `json:"mbpsCap,omitempty"`
	// LoopCount bounds the number of replay passes (0 = current behavior:
	// unbounded when loopMs>0, single-shot otherwise; N>0 stops after N passes,
	// back-to-back when loopMs==0).
	LoopCount int `json:"loopCount,omitempty"`
	// BPFFilter replays only packets matching this tcpdump-style filter
	// (e.g. "udp port 53"); empty replays every packet.
	BPFFilter string `json:"bpfFilter,omitempty"`
	// RootDir is the validated allow-listed directory File was resolved
	// under; playback opens File through an os.Root anchored here so no path
	// component can escape it. Server-set, never client-supplied.
	RootDir string `json:"-"`
}

// ReplayState reports the current replay status.
type ReplayState struct {
	Running   bool      `json:"running"`
	File      string    `json:"file"`
	LoopMs    int       `json:"loopMs"`
	Scale     float64   `json:"scale"`
	RateMode  string    `json:"rateMode,omitempty"`
	Pps       float64   `json:"pps,omitempty"`
	MbpsCap   float64   `json:"mbpsCap,omitempty"`
	LoopCount int       `json:"loopCount,omitempty"`
	BPFFilter string    `json:"bpfFilter,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"`

	// Progress counters for the current (or most recent) replay iteration.
	// PacketsTotal/BytesTotal are 0 until the PCAP has been read; PercentComplete
	// is omitted (not faked as 0) whenever PacketsTotal is unknown.
	PacketsSent     uint64  `json:"packetsSent"`
	BytesSent       uint64  `json:"bytesSent"`
	PacketsTotal    uint64  `json:"packetsTotal"`
	BytesTotal      uint64  `json:"bytesTotal"`
	PercentComplete float64 `json:"percentComplete,omitempty"`
	// Passes counts completed replay iterations across the run ("iteration N").
	Passes uint64 `json:"passes"`
	// PacketsFiltered counts packets skipped by bpfFilter in the current pass.
	PacketsFiltered uint64 `json:"packetsFiltered"`
}

// ReplayManager controls PCAP playback from the API server.
type ReplayManager interface {
	Status() ReplayState
	Start(ReplayRequest) (ReplayState, error)
	Stop() (ReplayState, error)
}

// ServerConfig defines API server options.
type ServerConfig struct {
	Addr string
	// Token is the legacy Wave 1 single bearer token. When non-empty and
	// TokenFile is empty, the server seeds its tokenstore.TokenStore with this value
	// at tokenstore.ScopeReadWrite (back-compat with the pre-Wave-2 contract).
	Token string
	// TokenFile, when non-empty, points at a 0o600 JSON file with the
	// shape `{"tokens":[{"value":"...","scope":"read-only|read-write"}]}`.
	// If both Token and TokenFile are set, TokenFile wins and a one-shot
	// INFO is logged so the operator knows the env var was ignored. The
	// file is re-read on SIGHUP via Server.ReloadTokensFromFile.
	TokenFile    string
	Stack        *protocols.Stack
	Config       *config.Config
	ConfigPath   string
	Storage      *storage.Storage
	Interface    string
	Version      string
	Commit       string
	BuildTime    string
	ReleaseTrain string
	UIBuildHash  string
	Topology     topology.Graph
	Alert        AlertConfig
	// CertDir is the directory the self-signed cert+key default to when
	// CertFile and KeyFile are not explicitly set. Empty falls back to
	// `certs/` relative to the working directory.
	CertDir string
	// CertFile is the path to a PEM-encoded server certificate. Empty
	// triggers auto-generation under CertDir.
	CertFile string
	// KeyFile is the path to the PEM-encoded private key for CertFile.
	// Empty triggers auto-generation under CertDir.
	KeyFile string
	// WebhookAllowedHosts is an admin-side allowlist of hostnames that the
	// alert webhook is permitted to dispatch to. Empty = no allowlist (the
	// existing private-IP / blocked-hostname filters in
	// validateWebhookURLSSRF still apply). Non-empty = strict allowlist:
	// the parsed URL's hostname must match one of these exactly.
	WebhookAllowedHosts []string
	ApplyConfig         func(*config.Config) error
	Replay              ReplayManager
	// SuppressUnauthenticatedWarning is reserved for controlled test
	// harnesses that intentionally bind loopback with auth disabled.
	SuppressUnauthenticatedWarning bool
	// LibraryRoot is the root the unified library reads from; empty takes
	// library.DefaultRoot(). InstallPack writes to it — see PackInstallFunc.
	LibraryRoot string
	InstallPack PackInstallFunc
	// TrustedProxies are the CIDRs whose forwarding headers Server.clientIP
	// may believe (#2174). Empty leaves loopback as the only trusted hop.
	TrustedProxies []netip.Prefix
	// DataDir is NIAC's data directory (daemon.DefaultDataDir). The human
	// login keeps its credential store, setup code and recovery token in
	// private directories under it. Start refuses to run without it.
	DataDir string
}

// SimulationRequest represents a request to start a simulation.
type SimulationRequest struct {
	SessionID      string                `json:"sessionId,omitempty"`
	Interface      string                `json:"interface"`
	Attachment     string                `json:"attachment,omitempty"`
	AttachmentMode fabric.AttachmentMode `json:"attachmentMode,omitempty"`
	AccessVLAN     uint16                `json:"accessVlan,omitempty"`
	ConfigPath     string                `json:"configPath,omitempty"`
	ConfigData     string                `json:"configData,omitempty"`
	// ScenarioName, when set, tells the daemon to load a built-in
	// scenario directly from disk by name. This preserves the scenario's
	// own directory as the include_path base, which matters for scenarios
	// like vendors/paloalto-firewall.yaml that reference walk files via
	// `include_path: ".."` plus a relative `walk_file:` path. Fetching the
	// scenario content and POSTing it as ConfigData would lose that
	// directory context and trip the walk-file path-traversal guard.
	ScenarioName string `json:"scenarioName,omitempty"`
}

// SimulationStatus represents the current simulation status.
type SimulationStatus struct {
	SessionID      string                  `json:"sessionId,omitempty"`
	Selected       bool                    `json:"selected,omitempty"`
	Running        bool                    `json:"running"`
	Interface      string                  `json:"interface,omitempty"`
	AttachmentMode fabric.AttachmentMode   `json:"attachmentMode,omitempty"`
	PhysicalVLAN   uint16                  `json:"physicalVlan,omitempty"`
	ConfigPath     string                  `json:"configPath,omitempty"`
	ConfigName     string                  `json:"configName,omitempty"`
	DeviceCount    int                     `json:"deviceCount"`
	StartedAt      time.Time               `json:"startedAt,omitzero"`
	UptimeSeconds  float64                 `json:"uptimeSeconds"`
	Fabric         *SimulationFabricStatus `json:"fabric,omitempty"`
	Recovery       *SimulationRecovery     `json:"recovery,omitempty"`
	Sessions       []SimulationStatus      `json:"sessions,omitempty"`
	// Degraded marks a session that is still running but cannot exchange
	// frames: its protocol stack's workers exhausted their restarts, or the
	// shared trunk capture it rides on has stopped. Running alone would read
	// as healthy.
	Degraded       bool                `json:"degraded,omitempty"`
	DegradedReason string              `json:"degradedReason,omitempty"`
	Capture        *TrunkCaptureHealth `json:"capture,omitempty"`
	// Capacity is daemon-wide, so it is set on the top-level status only, not
	// on each entry of Sessions.
	Capacity *DaemonCapacity `json:"capacity,omitempty"`
}

// SimulationRecovery reports the most recent daemon restart recovery attempt.
type SimulationRecovery struct {
	State       string    `json:"state"`
	Message     string    `json:"message"`
	AttemptedAt time.Time `json:"attemptedAt"`
	// Failed names each saved session the restart could not bring back. The
	// daemon keeps the record so the session returns when its interface does;
	// an operator who will not wait forgets it (ForgetSavedSession).
	Failed []FailedRecoverySession `json:"failed,omitempty"`
}

// FailedRecoverySession is one saved session that did not come back.
type FailedRecoverySession struct {
	SessionID string `json:"sessionId"`
	Interface string `json:"interface"`
	Reason    string `json:"reason"`
}

// SimulationFabricStatus exposes the active routed topology and its live counters.
type SimulationFabricStatus struct {
	Topology    fabric.Topology `json:"topology"`
	Forwarded   uint64          `json:"forwarded"`
	Drops       uint64          `json:"drops"`
	Received    uint64          `json:"received"`
	Transmitted uint64          `json:"transmitted"`
}

// TrunkDropStats separates why the shared trunk discarded a frame. Frames
// tagged for a VLAN nobody serves are ordinary on a shared trunk; a session
// whose ingress queue overran is not. One aggregate counter cannot tell an
// operator which is happening.
type TrunkDropStats struct {
	Total      uint64 `json:"total"`
	Untagged   uint64 `json:"untagged"`
	Unapproved uint64 `json:"unapproved"`
	Overrun    uint64 `json:"overrun"`
	// Keyed by VLAN. UnapprovedByVLAN names at most a bounded number of
	// distinct tags, so traffic on the wire cannot size the map.
	UnapprovedByVLAN map[uint16]uint64 `json:"unapprovedByVlan,omitempty"`
	OverrunByVLAN    map[uint16]uint64 `json:"overrunByVlan,omitempty"`
}

// TrunkCaptureHealth reports one physical interface's shared capture. A session
// bound to an unhealthy trunk can neither send nor receive, so this is what
// stops it reporting as running when nothing can reach it.
type TrunkCaptureHealth struct {
	Interface    string         `json:"interface"`
	Healthy      bool           `json:"healthy"`
	Error        string         `json:"error,omitempty"`
	SessionVLANs []uint16       `json:"sessionVlans,omitempty"`
	Drops        TrunkDropStats `json:"drops"`
}

// DaemonController interface for daemon mode operations.
type DaemonController interface {
	PreflightSimulation(req SimulationRequest) (fabric.Report, error)
	// AttachmentPolicies are the operator-approved physical bindings the
	// daemon was started with; SimulationAttachments names the logical
	// attachments one prepared configuration declares. Together they are what
	// a client needs to offer a real binding instead of a guessed one.
	AttachmentPolicies() []fabric.PhysicalAttachmentPolicy
	SimulationAttachments(req SimulationRequest) (SimulationAttachments, error)
	StartSimulation(req SimulationRequest) error
	// PinAttachmentClient fixes one client MAC to one pool port of a running
	// session's attachment and restarts that session on it.
	PinAttachmentClient(sessionID string, pin AttachmentPin) error
	StopSimulation(sessionID string) error
	SelectSimulation(sessionID string) error
	// ForgetSavedSession drops a saved session that failed recovery. It
	// returns ErrSavedSessionNotFound for an ID that is not one.
	ForgetSavedSession(sessionID string) error
	GetStatus() SimulationStatus
}

// Server exposes the REST API, metrics endpoint, and Web UI.
type Server struct {
	cfg ServerConfig
	// maxDevices is the host's device budget, read once (internal/capacity).
	// Read it through deviceBudget.
	maxDevices         int
	logger             *slog.Logger
	httpServer         *http.Server
	lastAlert          uint64
	alertFiring        bool
	lastAlertAt        time.Time
	alertMu            sync.RWMutex
	configMu           sync.RWMutex
	configMutationMu   sync.Mutex
	simulations        map[string]simulationAPIState
	selectedSimulation string
	daemon             DaemonController
	captureController  CaptureController
	startTime          time.Time
	rateLimiter        *ratelimit.RateLimiter
	// csrf manages per-session CSRF tokens (#1257). Pre-port niac
	// shared one global token across all clients; the manager keys
	// tokens by sha256(bearer) so each session has its own.
	csrf          *csrf.Manager
	sseHub        *sse.Hub
	uploadLimiter *ratelimit.RateLimiter
	writeLimiter  *ratelimit.RateLimiter
	walkLimiter   *ratelimit.RateLimiter
	fileLimiter   *ratelimit.RateLimiter
	authLimiter   *ratelimit.RateLimiter
	// workers supervises the long-lived background loops (startWorkers).
	workers        *supervise.Group
	library        *library.Library
	tlsFingerprint tlsFingerprintCache
	// tokens is the active bearer-token store. Seeded from
	// ServerConfig.TokenFile (preferred) or ServerConfig.Token at
	// construction time, then rotated by Server.ReloadTokensFromFile or
	// Server.SetTokens (called from the SIGHUP handler in
	// cmd/niac/cmd_daemon.go).
	tokens *tokenstore.TokenStore
	// account is the human login: the administrator, setup, recovery and
	// browser sessions. Opened by Start; nil before it.
	account *account.Account
	// pcapCache holds recent PCAP analyses (capture leaf, ADR-0006). It
	// replaces the former package-global cache so the store is owned by the
	// Server and isolated per instance in tests.
	pcapCache *capture.Cache
}

// NewServer returns a configured API server.
func NewServer(cfg ServerConfig) *Server {
	libraryRoot := cfg.LibraryRoot
	if libraryRoot == "" {
		libraryRoot = library.DefaultRoot()
	}
	lib, err := library.Open(libraryRoot)
	if err != nil {
		// Library failure is non-fatal — log loudly, leave Server.library
		// nil, and the library endpoints will return 503. The rest of
		// the daemon (sim engine, /api/v1/devices, etc.) keeps working.
		slog.Error("[API] Failed to open content library, /api/v1/library endpoints disabled",
			"root", libraryRoot, "error", err)
	} else {
		slog.Info("[API] Content library opened", "root", lib.Root())
		bootstrapLibraryContent(lib)
	}

	srv := &Server{
		cfg:           cfg,
		maxDevices:    capacity.MaxDevices(),
		logger:        slog.Default(),
		startTime:     time.Now(),
		rateLimiter:   ratelimit.NewRateLimiter(DefaultRateLimit, DefaultBurst),
		csrf:          csrf.NewManager(),
		sseHub:        sse.NewHub(sse.Config{}),
		uploadLimiter: ratelimit.NewRateLimiter(UploadRateLimit, UploadBurst),
		writeLimiter:  ratelimit.NewRateLimiter(WriteRateLimit, WriteBurst),
		walkLimiter:   ratelimit.NewRateLimiter(WalkRateLimit, WalkBurst),
		fileLimiter:   ratelimit.NewRateLimiter(FileRateLimit, FileBurst),
		authLimiter:   ratelimit.NewRateLimiter(AuthRateLimit, AuthBurst),
		library:       lib,
		tokens:        initialTokenStore(cfg),
		pcapCache:     capture.NewCache(),
		simulations:   make(map[string]simulationAPIState),
	}
	return srv
}

// bootstrapLibraryContent runs the one-time, non-destructive population
// steps for a freshly-opened library: adopting the niac-content deb/rpm
// bundle into walks/ if it's installed and walks/ is still empty. Additive
// and a no-op on a library that already has content.
func bootstrapLibraryContent(lib *library.Library) {
	// Workstream L3a: if the niac-content deb/rpm is installed (see
	// .goreleaser.yml), adopt its full device set over the embedded
	// essentials that bootstrapWalks just seeded — precedence is deb
	// bundle > embedded starters. Additive and once: skipped as soon as
	// walks/ holds any non-starter (user/bundle) content. Local file
	// only — never a network fetch. No-op if the package isn't installed.
	bundlePath := content.PackagedBundlePath()
	manifest, installed, installErr := content.AdoptPackagedBundle(lib, bundlePath)
	switch {
	case installErr != nil:
		slog.Error("[API] Failed to adopt packaged content bundle",
			"path", bundlePath, "error", installErr)
	case installed:
		slog.Info("[API] Adopted packaged content bundle",
			"path", bundlePath, "files", manifest.Files, "bytes", manifest.Bytes)
	}
}

// initialTokenStore seeds the bearer-token store at construction time.
// Precedence (matches the Wave 2 task brief and the daemon flag help):
//  1. cfg.TokenFile non-empty: load the JSON file. On any load error we
//     log loudly and fall through to a single-token / unauth store —
//     we never start the server with a partially-applied token set.
//  2. cfg.Token non-empty: treat as a single read-write token
//     (Wave 1 back-compat).
//  3. Neither: empty store. The auth middleware short-circuits to
//     "no auth configured" and the non-loopback gate refuses to start
//     unless the listen address is loopback-only.
//
// If both are set we honour the file and log INFO so the operator
// knows NIAC_API_TOKEN was ignored.
func initialTokenStore(cfg ServerConfig) *tokenstore.TokenStore {
	if cfg.TokenFile != "" {
		tokens, err := tokenstore.LoadTokenFile(cfg.TokenFile)
		if err != nil {
			slog.Error(
				"[API] Failed to load token file at startup, falling back to NIAC_API_TOKEN (if set)",
				"path",
				cfg.TokenFile,
				"error",
				err,
			)
		} else {
			if cfg.Token != "" {
				slog.Info("[API] Token file overrides NIAC_API_TOKEN; the env var value will be ignored",
					"path", cfg.TokenFile, "tokenCount", len(tokens))
			}
			return tokenstore.NewTokenStore(tokens)
		}
	}
	if cfg.Token != "" {
		return tokenstore.NewTokenStore(
			[]tokenstore.ScopedToken{{Value: cfg.Token, Scope: tokenstore.ScopeReadWrite}},
		)
	}
	return tokenstore.NewTokenStore(nil)
}

// SetTokens atomically rotates the active bearer-token set. Used by
// the SIGHUP handler when an operator updates the underlying token
// source (file or env var). In-flight requests under the old token
// complete normally — they already passed the auth middleware and the
// handler does not re-check. Only NEW requests after the swap see
// the new tokens.
func (s *Server) SetTokens(tokens []tokenstore.ScopedToken) {
	if s.tokens == nil {
		s.tokens = tokenstore.NewTokenStore(tokens)
		return
	}
	s.tokens.Replace(tokens)
}

// ReloadTokensFromFile re-reads the configured token file and applies
// the result. Returns (count, error). On error the previous tokens
// remain active (the caller should log and continue serving).
//
// If ServerConfig.TokenFile is empty this is a no-op that returns 0
// with no error — the daemon's SIGHUP handler distinguishes the
// file-mode and env-mode paths.
func (s *Server) ReloadTokensFromFile() (int, error) {
	if s.cfg.TokenFile == "" {
		return 0, nil
	}
	tokens, err := tokenstore.LoadTokenFile(s.cfg.TokenFile)
	if err != nil {
		return 0, err
	}
	s.SetTokens(tokens)
	return len(tokens), nil
}

// AuthConfigured reports whether the server has any bearer tokens
// active. Used by the non-loopback gate (server.go) and the unauthed-
// startup warning. Replaces the bare `s.cfg.Token == ""` check.
func (s *Server) AuthConfigured() bool {
	if s.tokens == nil {
		return false
	}
	return s.tokens.Len() > 0
}

// TokenScopeCounts exposes the active token-store breakdown for the
// SIGHUP audit log line. Returns zeros when no store is attached.
// Third return is the admin-token count (#743).
func (s *Server) TokenScopeCounts() (int, int, int) {
	if s.tokens == nil {
		return 0, 0, 0
	}
	return s.tokens.ScopeCounts()
}

// BoundAddr returns the address the API listener actually bound to.
// This is the address the listener actually bound (which may differ from
// ServerConfig.Addr when a port-fallback kicks in or "127.0.0.1:0"
// was used). Returns "" when the listener is not running. Used by
// tests that need to issue HTTP requests against a randomly-bound
// daemon.
func (s *Server) BoundAddr() string {
	if s.httpServer == nil {
		return ""
	}
	return s.httpServer.Addr
}

// Start boots the HTTPS listener.
func (s *Server) Start() error {
	if err := s.checkStartupPreconditions(); err != nil {
		return err
	}
	if err := s.enforceNonLoopbackAuthGate(); err != nil {
		return err
	}
	if err := s.openAccount(); err != nil {
		return err
	}
	s.warnIfUnauthenticated()
	if s.cfg.Addr != "" {
		if err := s.startAPIListener(); err != nil {
			return err
		}
	}

	s.startBackgroundTasks()
	s.updateAlertConfig(s.cfg.Alert)

	return nil
}

// Shutdown gracefully shuts down the API server.
func (s *Server) Shutdown(ctx context.Context) error {
	var errs []error

	if s.workers != nil {
		if err := s.workers.Stop(ctx); err != nil {
			s.logger.ErrorContext(ctx, "Error stopping API workers", "error", err)
			errs = append(errs, err)
		}
	}

	// #1257: stop the CSRF manager's cleanup goroutine.
	if s.csrf != nil {
		s.csrf.Stop()
	}

	if s.httpServer != nil {
		if err := s.httpServer.Shutdown(ctx); err != nil {
			s.logger.ErrorContext(ctx, "Error shutting down HTTP server", "error", err)
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
	}

	return nil
}

// openAccount opens the human login under the data directory. A credential
// store that cannot be read stops the daemon: serving it as unclaimed would
// hand the daemon to whoever reaches the setup page first.
func (s *Server) openAccount() error {
	if s.cfg.DataDir == "" {
		return errDataDirRequired
	}
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return fmt.Errorf("resolve the process identity: %w", err)
	}
	dataDir, err := securedir.Canonical(s.cfg.DataDir, trust)
	if err != nil {
		return fmt.Errorf("resolve the data directory: %w", err)
	}
	s.account, err = account.Open(account.Config{DataDir: dataDir, Trust: trust, CSRF: s.csrf, Logger: s.logger})
	if err != nil {
		return fmt.Errorf("open the administrator account: %w", err)
	}
	return nil
}

// checkStartupPreconditions enforces that the API server can only run
// when either a daemon controller is attached or the stack+config pair
// is wired up. Extracted from Start to keep its cognitive complexity
// below the project lint threshold.
func (s *Server) checkStartupPreconditions() error {
	s.configMu.RLock()
	hasStack := s.cfg.Stack != nil
	hasConfig := s.cfg.Config != nil
	s.configMu.RUnlock()

	if s.daemon == nil && (!hasStack || !hasConfig) {
		return ErrAPIServerRequiresStackAndConfig
	}
	return nil
}

// enforceNonLoopbackAuthGate is the task #88 part-1 gate: when the
// API server is told to bind a non-loopback address it must have an
// API token configured, otherwise it refuses to start. Loopback binds
// fall through and Start continues unchanged.
func (s *Server) enforceNonLoopbackAuthGate() error {
	if s.cfg.Addr == "" {
		return nil
	}
	nonLoopback, parseErr := addrIsNonLoopback(s.cfg.Addr)
	if parseErr != nil {
		return fmt.Errorf("parse listen address: %w", parseErr)
	}
	if nonLoopback && os.Getenv("NIAC_AUTH_DISABLED") == "true" {
		return errAuthDisabledNonLoopback
	}
	if nonLoopback && !s.AuthConfigured() {
		return errNonLoopbackRequiresToken
	}
	return nil
}

// warnIfUnauthenticated logs a prominent WARN+INFO chain when the API
// is bound (Addr != "") without a token. Loopback-only binds are the
// only path that reaches this branch (the gate above already refuses
// non-loopback without a token), but we still surface the unauth state
// so the operator sees it in the startup log.
func (s *Server) warnIfUnauthenticated() {
	if s.AuthConfigured() || s.cfg.Addr == "" || s.cfg.SuppressUnauthenticatedWarning {
		return
	}
	s.logger.Warn(
		"API server running WITHOUT authentication: loopback-only, every local request is admin. "+
			"Temporary mode that ends when human login lands (#3165)",
		"event", "auth.loopback_admin",
	)
	s.logger.Warn("Set NIAC_API_TOKEN environment variable to enable authentication")
	s.logger.Info("Example: export NIAC_API_TOKEN=$(openssl rand -base64 32)")
}

// startAPIListener binds foundation's HTTPS listener (port fallback per #69,
// TLS 1.3, the self-signed default and the same-port plaintext redirect) and
// serves on it. The bind is synchronous so a fatal error (permission denied,
// every fallback port taken, an unusable certificate) reaches Start's caller
// instead of disappearing into a background log.
func (s *Server) startAPIListener() error {
	ln, err := httpserver.Listen(context.Background(), httpserver.Config{
		Addr:     s.cfg.Addr,
		CertFile: s.cfg.CertFile,
		KeyFile:  s.cfg.KeyFile,
		CertDir:  cmp.Or(s.cfg.CertDir, defaultCertDir),
		Cert: httpserver.CertOptions{
			CommonName: "NIAC Self-Signed",
			DNSNames:   []string{"localhost", "niac.local"},
		},
		Logger: s.logger,
	})
	if err != nil {
		return fmt.Errorf("API server listen: %w", err)
	}
	handler := s.apiHandler()
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		handler = s.loopbackHostGuard(handler, tcp.IP, tcp.Port)
	}
	s.httpServer = newSecureHTTPServer(ln.Addr().String(), handler)
	go func() {
		if serveErr := s.httpServer.Serve(ln); serveErr != nil &&
			!errors.Is(serveErr, http.ErrServerClosed) {
			s.logger.Error("API server (TLS) stopped", "error", serveErr)
		}
	}()
	return nil
}

// addrIsNonLoopback reports whether the host portion of a "host:port"
// listen address resolves to a non-loopback IP. An empty host, "0.0.0.0",
// "::", or any host that resolves to a non-loopback IP returns true so the
// caller can enforce the API-token requirement (task #88 part 1).
func addrIsNonLoopback(addr string) (bool, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false, fmt.Errorf("split host/port %q: %w", addr, err)
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		// Empty host means "bind all interfaces" — definitely non-loopback.
		return true, nil
	case "localhost":
		return false, nil
	}
	// Literal IP fast path.
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback(), nil
	}
	// Hostname — resolve and treat as non-loopback if any returned IP
	// is non-loopback. Unresolvable hosts surface the lookup error to the
	// caller so the operator sees the DNS failure and fixes it; we no
	// longer silently treat them as non-loopback.
	//
	// The lookup is bounded by a short context so a slow/broken resolver
	// doesn't hang server startup. noctx rule requires the resolver form
	// (net.LookupIP wraps the same call but elides the context.)
	ctx, cancel := context.WithTimeout(context.Background(), addrLookupTimeout)
	defer cancel()
	ips, lookupErr := net.DefaultResolver.LookupIPAddr(ctx, host)
	if lookupErr != nil {
		return false, fmt.Errorf("lookup %q: %w", host, lookupErr)
	}
	return slices.ContainsFunc(ips, func(ipAddr net.IPAddr) bool {
		return !ipAddr.IP.IsLoopback()
	}), nil
}

// addrLookupTimeout bounds the DNS lookup inside addrIsNonLoopback so
// startup cannot hang on a slow resolver. Two seconds is plenty for the
// localhost-vs-real-hostname decision the gate makes.
const addrLookupTimeout = 2 * time.Second

// SetDaemonController sets the daemon controller (for daemon mode).
func (s *Server) SetDaemonController(daemon DaemonController) {
	s.daemon = daemon
}

// UpdateSimulation updates the server with simulation components (for daemon mode).
func (s *Server) UpdateSimulation(
	stack *protocols.Stack,
	cfg *config.Config,
	configPath string,
	iface string,
	replay ReplayManager,
) {
	s.UpdateSimulationSession("default", stack, cfg, configPath, iface, replay)
	s.SelectSimulation("default")
}

// UpdateSimulationSession publishes one daemon runtime without changing the selected session.
func (s *Server) UpdateSimulationSession(
	sessionID string,
	stack *protocols.Stack,
	cfg *config.Config,
	configPath string,
	iface string,
	replay ReplayManager,
) {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	if s.simulations == nil {
		s.simulations = make(map[string]simulationAPIState)
	}
	ring := s.attachPacketObservers(sessionID, stack)
	s.simulations[sessionID] = simulationAPIState{
		stack: stack, config: cfg, configPath: configPath, iface: iface,
		replay: replay, capture: ring,
	}
}

// ClearSimulation clears simulation components (for daemon mode).
func (s *Server) ClearSimulation() {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	s.simulations = make(map[string]simulationAPIState)
	s.selectedSimulation = ""
	s.applySimulationState(simulationAPIState{})
}
