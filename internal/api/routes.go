package api

import (
	"context"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
)

// registerAPIRoutes registers every endpoint on reg.
//
// Every route — the SPA shell and the introspection endpoints included — is
// installed through the capability registry, which composes its policy (rate
// limiting, auth, method gate, CSRF, admin scope, body cap) in one canonical
// order so a route cannot ship without it. roots' check-route-policy.sh
// enforces this. /__version, /__capabilities and the /health probes are
// deliberately unauthenticated deployment introspection, and
// /api/v1/certificate serves the public certificate for the browser to trust. The SPA shell is also
// public so it can collect a bearer token in browser memory before calling the
// protected API.
func (s *Server) registerAPIRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{Path: "/__version", Handler: s.buildVersionHandler().ServeHTTP, Methods: []string{http.MethodGet}},
		{Path: "/__capabilities", Handler: reg.ServeManifest, Methods: []string{http.MethodGet}},
		{Path: "/health/live", Handler: s.handleHealthLive, Methods: []string{http.MethodGet}},
		{Path: "/health/ready", Handler: s.handleHealthReady, Methods: []string{http.MethodGet}},
		// Public like /__version: the certificate is what the TLS handshake
		// already sends, and the warning it clears comes before sign-in.
		{
			Path: "/api/v1/certificate", Handler: s.handleCertificateDownload,
			Methods: []string{http.MethodGet}, Limiter: limitAuth,
		},
	})

	// Top-level authenticated reads + the CSRF-token endpoint.
	reg.RegisterAll([]route.Route{
		{Path: "/api/v1/csrf-token", Handler: s.handleCSRFToken, Auth: true, Methods: []string{http.MethodGet}},
		{Path: "/api/v1/stats", Handler: s.handleStats, Auth: true, Methods: []string{http.MethodGet}},
		{
			Path: fleet.SiblingsPath, Handler: s.siblings.Handler().ServeHTTP,
			Auth: true, Methods: []string{http.MethodGet},
		},
		{Path: "/api/v1/devices", Handler: s.handleDevices, Auth: true, Methods: []string{http.MethodGet}},
		{Path: "/api/v1/history", Handler: s.handleHistory, Auth: true, Methods: []string{http.MethodGet}},
	})

	s.registerAccountRoutes(reg)
	s.registerSessionRoutes(reg)
	s.registerWriteProtectedRoutes(reg)
	s.registerReadOnlyRoutes(reg)
	s.registerLibraryRoutes(reg)
	s.registerScenarioRoutes(reg)
	s.registerWalkRoutes(reg)
	s.registerPcapRoutes(reg)
	s.registerSSERoutes(reg)
	s.registerUpdateRoutes(reg)
	s.registerMaintenanceRoutes(reg)

	// Metrics require auth (#172).
	reg.RegisterAll([]route.Route{
		{Path: "/metrics", Handler: s.handleMetrics, Auth: true, Methods: []string{http.MethodGet}},
		{
			Path:    "/api/",
			Handler: s.handleAPINotFound,
			Auth:    true,
			// Hidden: a catch-all whose every method would document as an
			// operation a client could call.
			Hidden: true,
			Methods: []string{
				http.MethodGet,
				http.MethodHead,
				http.MethodPost,
				http.MethodPut,
				http.MethodPatch,
				http.MethodDelete,
				http.MethodOptions,
			},
		},
	})

	// Static assets contain no privileged data. Serving the shell without auth
	// lets the browser prompt for a token; all data still comes from protected
	// /api routes and the token never enters a URL.
	// Hidden: the shell is not an API operation, and its every-path pattern
	// would otherwise document as one.
	reg.Register(route.Route{
		Path:    "/",
		Handler: s.serveSPA(),
		Methods: []string{http.MethodGet, http.MethodHead},
		Hidden:  true,
	})
}

// registerMaintenanceRoutes installs what Settings > Daemon offers an operator
// without a shell on the host. A backup carries the credentials the scenarios
// simulate and a restore replaces the whole library, so both take the admin
// scope, and the restore a password step-up (ADR 0010). The support bundle
// carries the daemon's log, so it is an administrator's too; a route's Scope
// leaves its reads to any token.
func (s *Server) registerMaintenanceRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:    "/api/v1/support-bundle",
			Handler: auth.RequireAdmin(s.logger, s.clientIP, errorFunc, s.handleSupportBundle),
			Auth:    true, Methods: []string{http.MethodGet}, Limiter: limitFile,
		},
		{
			Path: "/api/v1/library/backup", Handler: s.handleLibraryBackup, Auth: true,
			Methods: []string{http.MethodPost}, Limiter: limitWrite, CSRF: true, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/library/restore", Handler: s.requireStepUp(s.handleLibraryRestore), Auth: true,
			Methods: []string{http.MethodPost}, MaxBodyBytes: maxLibraryArchiveBytes,
			SelfRecheck: true,
			Limiter:     limitWrite, CSRF: true, Scope: scopeAdmin,
		},
	})
}

func (s *Server) registerScenarioRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:    "/api/v1/scenario/packs",
			Handler: s.handleScenarioPacks,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/scenario/profiles",
			Handler: s.handleScenarioProfiles,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/scenario/profiles/captured",
			Handler: s.handleCapturedProfileCreate,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/scenario/generate",
			Handler: s.handleScenarioGenerate,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
	})
}

// registerAccountRoutes installs the human login. Setup, login, refresh and
// recovery are public by nature — they are how a caller gets a session — so
// they carry the auth limiter instead of Auth. Setup and recovery are proved
// by a one-time code read from the host; logout needs the session's CSRF
// token so a cross-site page cannot sign the operator out.
func (s *Server) registerAccountRoutes(reg *route.Registrar) {
	get, post := []string{http.MethodGet}, []string{http.MethodPost}
	reg.RegisterAll([]route.Route{
		{Path: "/api/v1/setup/status", Handler: s.handleSetupStatus, Methods: get, Limiter: limitAuth},
		{Path: "/api/v1/setup/complete", Handler: s.handleSetupComplete, Methods: post, Limiter: limitAuth},
		{Path: "/api/v1/auth/login", Handler: s.handleLogin, Methods: post, Limiter: limitAuth},
		{Path: "/api/v1/auth/refresh", Handler: s.handleRefresh, Methods: post, Limiter: limitAuth},
		{Path: "/api/v1/auth/logout", Handler: s.handleLogout, Methods: post, CSRF: true, Limiter: limitAuth},
		// Step-up re-checks the password of a signed-in administrator (ADR 0010):
		// a session, its CSRF token and the auth limiter, like a sign-in.
		{
			Path: "/api/v1/auth/step-up", Handler: s.handleStepUp, Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		// The code step of a sign-in: proved by the challenge a correct password
		// returned, so it is public like login.
		{Path: "/api/v1/auth/login/totp", Handler: s.handleLoginTOTP, Methods: post, Limiter: limitAuth},
		// The administrator's own factors and password: a session, its CSRF
		// token and the auth limiter; the handlers admit only a browser session.
		// Adding or removing a factor also takes a step-up (ADR 0010).
		{
			Path: "/api/v1/auth/totp", Handler: s.handleTOTP, Auth: true, Methods: get,
			MaxBodyBytes: maxAuthBodySize, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/totp/begin", Handler: s.requireStepUp(s.handleTOTPBegin), Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/totp/confirm", Handler: s.handleTOTPConfirm, Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/totp/disable", Handler: s.requireStepUp(s.handleTOTPDisable), Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/password", Handler: s.handleChangePassword, Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		// Passkeys: the origin they work on and sign-in are public like login;
		// the administrator's own passkeys are like the authenticator app's.
		{Path: "/api/v1/auth/passkey", Handler: s.handlePasskeyConfig, Methods: get, Limiter: limitAuth},
		{
			Path:    "/api/v1/auth/passkey/login/begin",
			Handler: s.handlePasskeyLoginBegin,
			Methods: post,
			Limiter: limitAuth,
		},
		{
			Path: account.WebAuthnLoginFinishPath, Handler: s.handlePasskeyLoginFinish, Methods: post,
			MaxBodyBytes: maxPasskeyBodySize, Limiter: limitAuth,
		},
		{
			Path: "/api/v1/auth/passkeys", Handler: s.handlePasskeys, Auth: true, Methods: get,
			Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/passkeys/begin", Handler: s.requireStepUp(s.handlePasskeyBegin), Auth: true,
			Methods: post, MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: account.WebAuthnRegisterFinishPath, Handler: s.handlePasskeyFinish, Auth: true, Methods: post,
			MaxBodyBytes: maxPasskeyBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/passkeys/rename", Handler: s.handlePasskeyRename, Auth: true, Methods: post,
			MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{
			Path: "/api/v1/auth/passkeys/remove", Handler: s.requireStepUp(s.handlePasskeyRemove), Auth: true,
			Methods: post, MaxBodyBytes: maxAuthBodySize, CSRF: true, Limiter: limitAuth, Scope: scopeAdmin,
		},
		{Path: "/api/v1/recovery/status", Handler: s.handleRecoveryStatus, Methods: get, Limiter: limitAuth},
		{Path: "/api/v1/recovery/complete", Handler: s.handleRecoveryComplete, Methods: post, Limiter: limitAuth},
		// Recovery with a passkey: public, because the caller forgot the
		// password. Proved by the assertion, then by the grant it earned in the
		// same browser; a session the request carries is never looked at.
		{
			Path: account.PasskeyRecoveryPath + "begin", Handler: s.handlePasskeyRecoveryBegin, Methods: post,
			MaxBodyBytes: maxAuthBodySize, Limiter: limitAuth,
		},
		{
			Path: account.PasskeyRecoveryPath + "finish", Handler: s.handlePasskeyRecoveryFinish, Methods: post,
			MaxBodyBytes: maxPasskeyBodySize, Limiter: limitAuth,
		},
		{
			Path: account.PasskeyRecoveryPath + "complete", Handler: s.handlePasskeyRecoveryComplete, Methods: post,
			MaxBodyBytes: maxAuthBodySize, Limiter: limitAuth,
		},
	})
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, r *http.Request) {
	writeAPIError(w, r, apierr.New(apierr.NotFound, "There is no API endpoint at "+r.URL.Path+".",
		"Check the path against the API reference (docs/REST_API.md); the client may be older than the daemon."))
}

// registerWriteProtectedRoutes registers state-changing routes (write rate
// limit + CSRF). Whole-topology replacement additionally requires an
// admin-scoped token: /api/v1/config and /config/import. AdminProtect exempts
// safe methods, so /api/v1/config still serves GET to a read-only token.
func (s *Server) registerWriteProtectedRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		// #2173: PUT/PATCH/POST here replace the entire topology and the
		// on-disk config in one shot, which is what ScopeAdmin exists for
		// (tokenstore.ScopeAdmin's doc, #743). GET stays readable to any
		// admitted scope because AdminProtect exempts safe methods. Routine
		// per-device edits are NOT this route — they go to /config/devices/.
		{
			Path:    "/api/v1/config",
			Handler: s.handleConfig,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
		{
			Path:    "/api/v1/config/devices",
			Handler: s.handleDevicesV2,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/config/devices/",
			Handler: s.handleDevicesV2,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/config/merge",
			Handler: s.handleConfigMerge,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		// #743: whole-topology replacement is admin-class (an admin-scoped token
		// in addition to read-write); routine per-device edits / configs CRUD
		// stay at ScopeReadWrite because they are normal operator actions.
		{
			Path:    "/api/v1/config/import",
			Handler: s.handleConfigImport,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
		// Replay accepts inline PCAP payloads (handleReplay POST decodes up to
		// MaxPCAPUploadBodySize, which accounts for base64 + JSON envelope
		// overhead on top of the MaxPCAPUploadSize raw cap), so the registry
		// cap must match that, not 1MB.
		{
			Path:         "/api/v1/replay",
			Handler:      s.handleReplay,
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPost, http.MethodDelete},
			MaxBodyBytes: MaxPCAPUploadBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/alerts",
			Handler: s.handleAlerts,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPut, http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		// Global debug verbosity (GET current + default, PUT to set). The stack
		// reads the global level live, so PUT takes effect with no restart.
		{
			Path:    "/api/v1/debug/level",
			Handler: s.handleDebugLevel,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPut},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/capture/filter",
			Handler: s.handleCaptureFilter,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPut, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
		// Restart re-execs the daemon (inside the service on Windows): admin
		// scope, CSRF, the write limiter and a password step-up (ADR 0010).
		{
			Path:    "/api/v1/service/restart",
			Handler: s.requireStepUp(s.handleServiceRestart),
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
		// Standalone packet capture (POST=start, DELETE=stop, GET=status).
		{
			Path:    "/api/v1/capture",
			Handler: s.handleStandaloneCapture,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPost, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
	})
}

// registerLibraryRoutes registers the content library surface (#548): networks
// full CRUD, walks/pcaps read-only listing, and the walk mutation actions
// (revert, sanitize) that carry write rate limit + CSRF like the networks
// POST above. Split out of registerReadOnlyRoutes to keep both under the
// funlen cap as the library surface grows (#950).
func (s *Server) registerLibraryRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:         "/api/v1/library/drafts",
			Handler:      s.handleLibraryDrafts,
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPost},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:         "/api/v1/library/drafts/",
			Handler:      s.handleLibraryDraftByName,
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			// The saved network is a generated scenario, so this route
			// carries the authored-scenario body cap the drafts, preflight
			// and simulation routes carry. On the 1 MiB default, five of the
			// seven shipped packs answered 413 and could not be kept in the
			// library the daemon starts from (#2203).
			Path:         "/api/v1/library/networks",
			Handler:      s.handleLibraryNetworks,
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPost},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/library/networks/",
			Handler: s.handleLibraryNetworkByName,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/library/walks",
			Handler: s.handleLibraryWalks,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		// Revert mutates the walk on disk (restores + removes the .orig
		// sidecar), so — like the networks POST above — it carries write
		// rate limit + CSRF rather than being GET-only like its sibling.
		{
			Path:    "/api/v1/library/walks/revert",
			Handler: s.handleLibraryWalkRevert,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		// Sanitize mutates the walk on disk (preserves the original, then
		// overwrites with a scrubbed copy — see library.PreserveOriginal),
		// so it carries the same write rate limit + CSRF as revert (#950).
		{
			Path:    "/api/v1/library/walks/sanitize",
			Handler: s.handleLibraryWalkSanitize,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/library/walks/sanitize-batch",
			Handler: s.handleLibraryWalkSanitizeBatch,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/library/pcaps",
			Handler: s.handleLibraryPcaps,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		// Install accepts a gzip-tar content bundle (base64 in the JSON body,
		// like /api/v1/pcap/upload) and extracts it over the whole library —
		// networks/walks/pcaps at once — so it carries the same admin-class
		// policy as /api/v1/config/import: write rate limit, CSRF, AND an
		// admin-scoped token (#897 L3b), plus the larger body cap the base64
		// expansion needs (see MaxLibraryInstallBodySize).
		{
			Path:         "/api/v1/library/install",
			Handler:      s.handleLibraryInstall,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxLibraryInstallBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
			Scope:        scopeAdmin,
		},
	})
}

// registerReadOnlyRoutes registers reads plus the mutating CRUD endpoints that
// historically shared this group; the mutating ones carry write rate limit +
// CSRF (#740). csrfProtect internally skips GET, so reads pass through.
func (s *Server) registerReadOnlyRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:    "/api/v1/config/schema",
			Handler: s.handleConfigSchema,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/files",
			Handler: s.handleFiles,
			Auth:    true,
			Methods: []string{http.MethodGet},
			Limiter: limitFile,
		},
		// Per-device actions. synthesize-walk (#546 p2) mutates the library +
		// running config YAML, so this path carries write rate limit + CSRF;
		// csrf.Protect skips safe GETs, so the read-only interfaces action
		// (#897 p5f) added alongside it isn't CSRF-gated in practice.
		{
			Path:    "/api/v1/devices/",
			Handler: s.dispatchDeviceSubpath,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
		},
		// Read-only catalogs / schemas.
		{
			Path:    "/api/v1/synthesize-walk/models",
			Handler: s.handleSynthesizeWalkModels,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/device-schemas",
			Handler: s.handleDeviceEditorSchema,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/device-schemas/",
			Handler: s.handleDeviceEditorSchema,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
	})
	s.registerTopologyReadOnlyRoutes(reg)
	s.registerSimulationRoutes(reg)
	// A route's Scope leaves its reads to any token; these are an administrator's.
	reg.Register(route.Route{
		Path:    "/api/v1/api-tokens",
		Handler: auth.RequireAdmin(s.logger, s.clientIP, errorFunc, s.handleAPITokens),
		Auth:    true,
		Methods: []string{http.MethodGet},
	})
}

func (s *Server) registerSimulationRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:         "/api/v1/simulation/attachments",
			Handler:      s.handleSimulationAttachments,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:         "/api/v1/simulation/preflight",
			Handler:      s.handleSimulationPreflight,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:         "/api/v1/simulation",
			Handler:      s.handleSimulation,
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
			MaxBodyBytes: MaxScenarioRequestBodySize,
			SelfRecheck:  true,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/simulation/unsaved",
			Handler: s.handleSimulationUnsaved,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		// Forgetting deletes a saved session's persisted record: a destructive
		// state change, so admin scope in addition to CSRF and the write limiter.
		{
			Path:    "/api/v1/simulation/recovery",
			Handler: s.handleSimulationRecovery,
			Auth:    true,
			Methods: []string{http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
	})
}

func (s *Server) registerTopologyReadOnlyRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{Path: "/api/v1/topology", Handler: s.handleTopology, Auth: true, Methods: []string{http.MethodGet}},
		{
			Path:    "/api/v1/topology/export",
			Handler: s.handleTopologyExport,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{Path: "/api/v1/segments", Handler: s.handleSegments, Auth: true, Methods: []string{http.MethodGet}},
		{
			Path:         "/api/v1/client-errors",
			Handler:      s.handleClientErrors,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxRequestBodySize,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/errors",
			Handler: s.handleErrors,
			Auth:    true,
			Methods: []string{
				http.MethodGet,
				http.MethodPost,
				http.MethodPut,
				http.MethodDelete,
			},
			Limiter: limitWrite,
			CSRF:    true,
		},
		{
			Path:         "/api/v1/errors/actions",
			Handler:      s.handleDeviceAction,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxRequestBodySize,
			Limiter:      limitWrite,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/interfaces",
			Handler: s.handleInterfaces,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		// POST approves a host interface for simulated traffic, PUT changes an
		// approval to another mode and DELETE withdraws one, each persisted to
		// the root-owned policy file: admin scope, CSRF, the write limiter and
		// a password step-up (ADR 0010). AdminProtect and requireStepUp exempt
		// GET, so every scope still reads the list.
		{
			Path:         "/api/v1/attachment-policies",
			Handler:      s.requireStepUp(s.handleAttachmentPolicies),
			Auth:         true,
			Methods:      []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
			MaxBodyBytes: MaxRequestBodySize,
			Limiter:      limitWrite,
			CSRF:         true,
			Scope:        scopeAdmin,
		},
		{Path: "/api/v1/runtime", Handler: s.handleRuntime, Auth: true, Methods: []string{http.MethodGet}},
		{Path: "/api/v1/behaviors", Handler: s.handleBehaviors, Auth: true, Methods: []string{http.MethodGet}},
		{Path: "/api/v1/version", Handler: s.handleVersion, Auth: true, Methods: []string{http.MethodGet}},
		{Path: "/api/v1/neighbors", Handler: s.handleNeighbors, Auth: true, Methods: []string{http.MethodGet}},
		// #762: scope discovery — safe GET, no CSRF / write wrappers needed.
		{Path: "/api/v1/auth/scope", Handler: s.handleAuthScope, Auth: true, Methods: []string{http.MethodGet}},
	})
}

// registerWalkRoutes registers SNMP walk validation endpoints (walk rate limit).
func (s *Server) registerWalkRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:         "/api/v1/walk/import",
			Handler:      s.handleWalkImport,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			Limiter:      limitWalk,
			CSRF:         true,
			MaxBodyBytes: MaxWalkImportBodySize,
			SelfRecheck:  true,
		},
		{
			Path:    "/api/v1/walk/capture-profile",
			Handler: s.handleWalkCaptureProfile,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWalk,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/walk/validate",
			Handler: s.handleWalkValidation,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWalk,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/walk/analyze",
			Handler: s.handleWalkAnalyze,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWalk,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/walk/fix",
			Handler: s.handleWalkValidation,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWalk,
			CSRF:    true,
		},
		{
			Path:    "/api/v1/walk/list",
			Handler: s.handleWalkList,
			Auth:    true,
			Methods: []string{http.MethodGet},
			Limiter: limitWalk,
		},
		{
			Path:    "/api/v1/walk/validate-all",
			Handler: s.handleWalkBatchValidate,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWalk,
			CSRF:    true,
		},
	})
}

// registerPcapRoutes registers PCAP analysis endpoints. Upload is
// additionally rate-limited + CSRF-protected.
func (s *Server) registerPcapRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		// Upload decodes a base64 PCAP payload up to MaxPCAPUploadSize (100MB
		// raw) via decodeJSONStrict, but the base64-encoded JSON body is
		// larger than that (~137MB); the registry cap must match
		// MaxPCAPUploadBodySize so it never truncates a valid capture before
		// the handler reads it.
		{
			Path:         "/api/v1/pcap/upload",
			Handler:      s.handlePcapUpload,
			Auth:         true,
			Methods:      []string{http.MethodPost},
			MaxBodyBytes: MaxPCAPUploadBodySize,
			SelfRecheck:  true,
			Limiter:      limitUpload,
			CSRF:         true,
		},
		{
			Path:    "/api/v1/pcap/",
			Handler: s.handlePcapAnalysis,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
	})
}

// registerSSERoutes registers Server-Sent Events streams. The log names
// accounts and addresses, so only an administrator follows it.
func (s *Server) registerSSERoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:    "/api/v1/stream/packets",
			Handler: s.handleSSEPackets,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/stream/logs",
			Handler: auth.RequireAdmin(s.logger, s.clientIP, errorFunc, s.handleSSELogs),
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/stream/status",
			Handler: s.handleSSEStatus,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
	})
}

// newSecureHTTPServer creates an HTTP server with security timeouts configured.
func newSecureHTTPServer(addr string, handler http.Handler) *http.Server {
	// SECURITY FIX #99: Add HTTP timeouts to prevent slowloris attacks
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadTimeout:       httpReadTimeout * time.Second,
		WriteTimeout:      httpWriteTimeout * time.Second,
		IdleTimeout:       httpIdleTimeout * time.Second,
		ReadHeaderTimeout: httpReadHeaderTimeout * time.Second,
		MaxHeaderBytes:    MaxRequestBodySize, // 1MB
	}
}

// apiWorkerRestarts is how many times a faulted API worker is restarted before
// the supervisor stops the group. Each worker is a loop that carries no state
// between iterations, so one fault must not cost the daemon its event stream,
// its rate-limiter cleanup or its alerts for the rest of its life.
const apiWorkerRestarts = 3

// startBackgroundTasks starts the API's long-lived workers and tees slog into
// the SSE hub.
func (s *Server) startBackgroundTasks() {
	s.startWorkers(alertTickerSecs * time.Second)
	s.logger.Info("[SSE] Server-Sent Events hub started")

	// Tee slog into the SSE hub so the Protocol Debug Console gets
	// real-time daemon logs: the process tee main installed broadcasts on
	// this hub from now on. A second daemon (tests) just rotates the hub.
	// The tee filters out "[SSE]"-prefixed records so the hub's own log
	// lines don't recurse.
	sse.SetLogHub(s.sseHub)
}

// startWorkers runs the SSE hub and the alert check
// under one supervisor, so a panic in any of them is logged and the worker
// restarted instead of killing the daemon. Registration order is dependency
// order: the hub that serves every stream stops last.
func (s *Server) startWorkers(alertEvery time.Duration) {
	restart := supervise.RestartN(apiWorkerRestarts)
	s.workers = supervise.New(s.logger)
	s.workers.Add("api-sse-hub", restart, s.runSSEHub)
	s.workers.Add("api-alerts", restart, func(ctx context.Context) error {
		return s.alertLoop(ctx, alertEvery)
	})
	s.workers.Add("api-cli-credential", restart, func(ctx context.Context) error {
		return s.cliCredentialLoop(ctx, cliRepublishEvery)
	})
	s.workers.Add("api-cli-pin", restart, func(ctx context.Context) error {
		return s.cliPinLoop(ctx, cliPinCheckEvery)
	})
	if s.cfg.TokenFile != "" {
		s.workers.Add("api-token-file", restart, func(ctx context.Context) error {
			return s.tokenFileLoop(ctx, tokenFileCheckEvery)
		})
	}
	if s.libraryReady() {
		s.workers.Add("api-library-warm", restart, s.warmLibraryList)
	}
	if s.updates != nil {
		s.workers.Add("api-update-check", restart, func(ctx context.Context) error {
			s.updates.Run(ctx)
			return nil
		})
	}
	s.workers.Start(context.Background())
}

// warmLibraryList lists the networks once at startup, so the first operator
// to open the Simulation page does not pay for loading every saved network
// (a saved pack copy takes about a second). It runs once and finishes; a list
// that arrives while it runs waits for it and is answered from what it found.
func (s *Server) warmLibraryList(ctx context.Context) error {
	if _, err := s.library.ListNetworks(); err != nil {
		s.logger.WarnContext(ctx, "[API] library: warm network list", "error", err)
	}
	return nil
}

// runSSEHub runs the hub until the supervisor cancels ctx. The hub is stopped
// from ctx rather than when Run returns: a panic that exhausts the restarts
// still cancels ctx, and a stopped hub releases the stream handlers waiting
// to register instead of leaving them blocked on a loop that is gone.
func (s *Server) runSSEHub(ctx context.Context) error {
	context.AfterFunc(ctx, s.sseHub.Stop)
	s.sseHub.Run()
	return nil
}
