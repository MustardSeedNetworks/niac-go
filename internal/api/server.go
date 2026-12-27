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
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/topology"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"

	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	frl "github.com/MustardSeedNetworks/roots/pkg/ratelimit"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/supervise"
	"github.com/MustardSeedNetworks/roots/pkg/update"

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
	alertTickerSecs = 5 // seconds between alert checks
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
	// Error is why the last replay ended before its last pass; omitted while
	// one runs and after one that finished or was stopped.
	Error string `json:"error,omitempty"`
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
	// Token is the single bearer token of NIAC_API_TOKEN. When non-empty and
	// TokenFile is empty, the server seeds its tokenstore.TokenStore with this value
	// at tokenstore.ScopeReadWrite.
	Token string
	// TokenFile, when non-empty, points at a 0o600 JSON file with the
	// shape `{"format":1,"tokens":[{"name":"...","sha256":"...","scope":"read-only"}]}`,
	// which `niac token` writes.
	// If both Token and TokenFile are set, TokenFile wins and a one-shot
	// INFO is logged so the operator knows the env var was ignored. The
	// file is re-read when it changes, and on SIGHUP.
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
	// CertDir is the directory the self-signed cert+key default to when
	// CertFile and KeyFile are not explicitly set. Empty is resolved by
	// CertLocator.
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
	// LibraryRoot is the root the unified library reads from; empty takes
	// libraryroot.Default(). InstallPack writes to it — see PackInstallFunc.
	LibraryRoot string
	InstallPack PackInstallFunc
	// SupportBundle writes redacted diagnostics for the library at root, or for
	// the daemon alone when root is empty. BackupLibrary writes the library at
	// root as an archive RestoreLibrary accepts, and returns the names in root
	// that are not the library's, which the archive does not hold.
	SupportBundle func(root string, out io.Writer) error
	BackupLibrary func(root string, out io.Writer) ([]string, error)
	// RestoreLibrary replaces the library at root with a backup. Like
	// InstallPack it is the daemon's, which queues the library's writers.
	RestoreLibrary func(archive io.Reader, root string) ([]string, error)
	// RequestRestart asks the process to shut down gracefully and start the
	// daemon again (re-exec in place on macOS and Linux, inside the service
	// on Windows). Simulations come back; every session ends. Nil without a
	// daemon.
	RequestRestart func()
	// TrustedProxies are the CIDRs whose forwarding headers Server.clientIP
	// may believe (#2174). Empty leaves loopback as the only trusted hop.
	TrustedProxies frl.TrustedProxies
	// DataDir is NIAC's data directory (daemon.DefaultDataDir). The human
	// login keeps its credential store, setup code and recovery token in
	// private directories under it. Start refuses to run without it.
	DataDir string
	// UpdateProduct is the release this daemon looks for once the
	// administrator is set up and the operator turned checking on (ADR 0012).
	// The zero Product serves no update surface.
	UpdateProduct update.Product
	// UpdateRequests leaves requests for the updater. It is needed where
	// UpdateProduct is set.
	UpdateRequests *update.Requests
	// PublicOrigin is the HTTPS origin operators browse to, from
	// ResolvePublicOrigin; passkeys are bound to it. Empty is
	// https://localhost on the bound port.
	PublicOrigin string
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
	// Radios puts authored access point radios on the air, each on a Wi-Fi
	// interface of this host. A radio not listed stays in the model only.
	Radios []RadioBinding `json:"radios,omitempty"`
}

// RadioBinding assigns one of the host's Wi-Fi interfaces to an authored radio.
type RadioBinding struct {
	Device        string `json:"device"`
	Interface     string `json:"interface"`
	HostInterface string `json:"hostInterface"`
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
	// Warnings name what on the host interferes with a session that still
	// exchanges frames, each with the operator's fix.
	Warnings []fabric.Diagnostic `json:"warnings,omitempty"`
	// Capacity is daemon-wide, so it is set on the top-level status only, not
	// on each entry of Sessions.
	Capacity *DaemonCapacity `json:"capacity,omitempty"`
	// HistoryAside names the run histories NIAC could not use and set aside, while they
	// are still there. On the top-level status only.
	HistoryAside []string `json:"historyAside,omitempty"`
}

// RecoveryStarting is the state while the saved sessions start again after a
// restart. The daemon answers in the meantime, and a session that is not back
// yet is missing from the status.
const RecoveryStarting = "starting"

// SimulationRecovery reports the most recent daemon restart recovery attempt.
type SimulationRecovery struct {
	// State is RecoveryStarting, "recovered" or "failed".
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
	Topology  fabric.Topology `json:"topology"`
	Forwarded uint64          `json:"forwarded"`
	Drops     uint64          `json:"drops"`
	// DropReasons splits Drops by why each frame was dropped. Most of a
	// healthy session's drops are discovery_not_on_attachment: LLDP/CDP from
	// devices off the tester's segment, which a real switch port would not
	// carry either.
	DropReasons map[string]uint64 `json:"dropReasons,omitempty"`
	Received    uint64            `json:"received"`
	Transmitted uint64            `json:"transmitted"`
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

// AttachmentPolicyController is the daemon's approved physical bindings and
// the administrator's edits to them. Every edit applies at once, and its
// refusals are apierr values naming the next step. None can touch an
// approval from an --attachment-policy flag, which AttachmentPolicyFlags lists.
type AttachmentPolicyController interface {
	// AttachmentPolicies are the operator-approved physical bindings the
	// daemon holds now. With SimulationAttachments they are what a client
	// needs to offer a real binding instead of a guessed one.
	AttachmentPolicies() []fabric.PhysicalAttachmentPolicy
	AttachmentPolicyFlags() []fabric.PhysicalAttachmentPolicy
	// ApproveAttachment records an administrator's approval of one binding
	// and returns the approvals it replaced, as policy-file entries.
	ApproveAttachment(approval AttachmentApproval) ([]string, error)
	// ChangeAttachment swaps one approval for another on the same interface
	// and returns the approvals that went, the changed one first.
	ChangeAttachment(change AttachmentChange) ([]string, error)
	RemoveAttachment(policy AttachmentPolicy) error
}

// SessionEnder ends a session for good. StopSimulation and ForgetSavedSession
// give up a scenario that is kept nowhere else. StopSavedSimulation and
// ForgetSavedScenario return an UnsavedScenarioError for it and change nothing.
type SessionEnder interface {
	StopSimulation(sessionID string) error
	StopSavedSimulation(sessionID string) error
	// ForgetSavedSession drops a saved session that failed recovery. It
	// returns ErrSavedSessionNotFound for an ID that is not one.
	ForgetSavedSession(sessionID string) error
	ForgetSavedScenario(sessionID string) error
	// SessionScenario reads the scenario of a running session or of a saved one
	// that failed recovery.
	SessionScenario(sessionID string) (SessionScenario, error)
}

// DaemonController interface for daemon mode operations.
type DaemonController interface {
	AttachmentPolicyController
	SessionEnder

	PreflightSimulation(req SimulationRequest) (fabric.Report, error)
	// SimulationAttachments names the logical attachments one prepared
	// configuration declares.
	SimulationAttachments(req SimulationRequest) (SimulationAttachments, error)
	StartSimulation(req SimulationRequest) error
	// PinAttachmentClient fixes one client MAC to one pool port of a running
	// session's attachment and restarts that session on it.
	PinAttachmentClient(sessionID string, pin AttachmentPin) error
	SelectSimulation(sessionID string) error
	GetStatus() SimulationStatus
}

// Server exposes the REST API, metrics endpoint, and Web UI.
type Server struct {
	cfg ServerConfig
	// maxDevices is the host's device budget, read once (internal/capacity).
	// Read it through deviceBudget.
	maxDevices     int
	logger         *slog.Logger
	serving        *httpserver.Serving
	lastAlert      uint64
	alertFiring    bool
	lastAlertAt    time.Time
	alertMu        sync.RWMutex
	alert          AlertConfig
	alertPolicyErr error // why alerts.json could not be used; nil once a policy is saved
	alertSaveMu    sync.Mutex
	// What a read-only token is shown instead of a credential; see viewer.go.
	configSecrets      atomic.Pointer[[]string]
	webhookSecrets     atomic.Pointer[[]string]
	hiddenConfigs      atomic.Pointer[map[*config.Config]*config.Config]
	hiddenTexts        hiddenTexts
	configMu           sync.RWMutex
	configMutationMu   sync.Mutex
	simulations        map[string]simulationAPIState
	selectedSimulation string
	daemon             DaemonController
	captureController  CaptureController
	startTime          time.Time
	rateLimiter        *ratelimit.Limiter
	// csrf manages per-session CSRF tokens (#1257). Pre-port niac
	// shared one global token across all clients; the manager keys
	// tokens by sha256(bearer) so each session has its own.
	csrf          *csrf.Manager
	sseHub        *sse.Hub
	uploadLimiter *ratelimit.Limiter
	writeLimiter  *ratelimit.Limiter
	walkLimiter   *ratelimit.Limiter
	fileLimiter   *ratelimit.Limiter
	authLimiter   *ratelimit.Limiter
	// workers supervises the long-lived background loops (startWorkers).
	workers *supervise.Group
	library *library.Library
	// listener is the HTTPS listener startAPIListener bound; nil before it.
	// It serves, and fingerprints, the certificate it reloads on its own.
	listener atomic.Pointer[httpserver.Listener]
	// tokens is the active bearer-token store. Seeded from
	// ServerConfig.TokenFile (preferred) or ServerConfig.Token at
	// construction time, then rotated by Server.ReloadTokensFromFile or
	// Server.SetTokens (called from the SIGHUP handler in
	// cmd/niac/cmd_daemon.go).
	tokens *tokenstore.TokenStore
	// tokenFileErr is why ServerConfig.TokenFile did not load; Start refuses
	// to serve with it set.
	tokenFileErr error
	// tokenFile is what the server last made of ServerConfig.TokenFile.
	tokenFile tokenFileState
	// account is the human login: the administrator, setup, recovery and
	// browser sessions. Opened by Start; nil before it.
	account *account.Account
	// cliTokenPath is where the local command-line credential is published
	// (cli_token.go); cliMu orders the publishers (start, setup, recovery and
	// the schedule) and shutdown's removal.
	cliMu        sync.Mutex
	cliTokenPath string
	cliTrust     securedir.Options
	// cliPin is the fingerprint in the published credential; empty while
	// none is published.
	cliPin string
	// pcapCache holds recent PCAP analyses (capture leaf, ADR-0006). It
	// replaces the former package-global cache so the store is owned by the
	// Server and isolated per instance in tests.
	pcapCache *capture.Cache
	// updates looks for a newer release while the operator has turned
	// checking on (ADR 0012); nil without a data directory. updateMu orders
	// the settings writes.
	updates  *update.Checker
	siblings *fleet.Directory
	updateMu sync.Mutex
}

// NewServer returns a configured API server.
func NewServer(cfg ServerConfig) *Server {
	if cfg.CertDir == "" {
		cfg.CertDir = CertLocator("").Resolve().Dir
	}
	libraryRoot := cfg.LibraryRoot
	if libraryRoot == "" {
		libraryRoot = libraryroot.Default()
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
		rateLimiter:   ratelimit.New(DefaultRateLimit, DefaultBurst),
		csrf:          csrf.NewManager(),
		sseHub:        sse.NewHub(sse.Config{}),
		uploadLimiter: ratelimit.New(UploadRateLimit, UploadBurst),
		writeLimiter:  ratelimit.New(WriteRateLimit, WriteBurst),
		walkLimiter:   ratelimit.New(WalkRateLimit, WalkBurst),
		fileLimiter:   ratelimit.New(FileRateLimit, FileBurst),
		authLimiter:   ratelimit.New(AuthRateLimit, AuthBurst),
		library:       lib,
		pcapCache:     capture.NewCache(),
		simulations:   make(map[string]simulationAPIState),
	}
	srv.publishSecrets()
	srv.sseHub.SetMask(srv.streamMask())
	// NIAC is in the fleet table, so NewDirectory cannot fail.
	srv.siblings, _ = fleet.NewDirectory(fleet.NIAC)
	srv.tokens, srv.tokenFileErr = srv.initialTokenStore(cfg)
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
	ln := s.listener.Load()
	if ln == nil {
		return ""
	}
	return ln.Addr().String()
}

// CertificateFingerprint is the httpserver.Fingerprint of the certificate the API
// listener serves, or "" when the listener is not running.
func (s *Server) CertificateFingerprint() string {
	ln := s.listener.Load()
	if ln == nil {
		return ""
	}
	return ln.Fingerprint()
}

// ServeFailed delivers the error that stopped the API listener after a
// successful Start. It is nil, and so never ready, when there is no listener.
func (s *Server) ServeFailed() <-chan error {
	if s.serving == nil {
		return nil
	}
	return s.serving.Err()
}

// Start boots the HTTPS listener.
func (s *Server) Start() error {
	if err := s.checkStartupPreconditions(); err != nil {
		return err
	}
	if s.tokenFileErr != nil {
		return s.tokenFileErr
	}
	if err := s.openAccount(); err != nil {
		return err
	}
	if err := s.openUpdateChecker(); err != nil {
		return err
	}
	s.openAlertPolicy()
	if s.cfg.Addr != "" {
		if err := s.startAPIListener(); err != nil {
			return err
		}
	}

	s.startBackgroundTasks()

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

	if err := s.removeCLIToken(); err != nil {
		s.logger.ErrorContext(ctx, "Error removing the CLI credential", "error", err)
		errs = append(errs, err)
	}

	// #1257: stop the CSRF manager's cleanup goroutine.
	if s.csrf != nil {
		s.csrf.Stop()
	}

	if s.serving != nil {
		if err := s.serving.Drain(ctx); err != nil {
			s.logger.ErrorContext(ctx, "Error shutting down HTTP server", "error", err)
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return errs[0]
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

// startAPIListener binds roots' HTTPS listener (port fallback per #69,
// TLS 1.3, the self-signed default and the same-port plaintext redirect) and
// serves on it. The bind is synchronous so a fatal error (permission denied,
// every fallback port taken, an unusable certificate) reaches Start's caller
// instead of disappearing into a background log.
func (s *Server) startAPIListener() error {
	ln, err := httpserver.Listen(context.Background(), httpserver.Config{
		Addr:          s.cfg.Addr,
		CertFile:      s.cfg.CertFile,
		KeyFile:       s.cfg.KeyFile,
		CertDir:       s.cfg.CertDir,
		Cert:          ServerCertOptions(),
		Logger:        s.logger,
		BeforeServing: s.beforeServing,
	})
	if err != nil {
		return fmt.Errorf("API server listen: %w", err)
	}
	s.listener.Store(ln)
	// The default origin names the port actually bound, which a fallback
	// may have moved.
	var port int
	if addr, isTCP := ln.Addr().(*net.TCPAddr); isTCP {
		port = addr.Port
	}
	if err = s.account.EnablePasskeys(passkey.ConfigFor(s.cfg.PublicOrigin, port, passkeyDisplayName)); err != nil {
		s.logger.Warn("Passkeys are off", "event", "auth.passkey.disabled", "error", err)
	}
	s.serving, err = httpserver.Start(newSecureHTTPServer(ln.Addr().String(), s.loopbackHostGuard(s.apiHandler())), ln)
	if err != nil {
		return fmt.Errorf("API server start: %w", err)
	}
	return nil
}

// beforeServing takes back the updater's mark, on the directory of
// update.CLI.DataDir, and only then saves something there: the credential, which a
// command that reaches this daemon has to find.
func (s *Server) beforeServing() error {
	if err := s.cfg.UpdateProduct.Answering(s.cfg.DataDir)(); err != nil {
		return err
	}
	return s.republishCLIToken()
}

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
	s.publishSecrets()
}

// ClearSimulation clears simulation components (for daemon mode).
func (s *Server) ClearSimulation() {
	s.configMu.Lock()
	defer s.configMu.Unlock()
	s.simulations = make(map[string]simulationAPIState)
	s.selectedSimulation = ""
	s.applySimulationState(simulationAPIState{})
	s.publishSecrets()
}
