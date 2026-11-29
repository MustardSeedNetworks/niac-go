// SPDX-License-Identifier: BUSL-1.1

package auth

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// ErrorFunc writes a structured error response. Auth rejections carry no
// structured details, so the signature is narrower than the api package's
// writeError (which takes a []ErrorDetail this leaf must not import); the api
// package adapts writeError to this type.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, status int, code, message string)

// ClientIPFunc extracts the client IP from a request (the api injects its
// getClientIP, which encodes the proxy-header policy).
type ClientIPFunc func(*http.Request) string

// Deps are the dependencies Middleware needs. Data values (RateLimiter, Logger)
// are captured at registration; Tokens is a getter so a SIGHUP token
// rotation that swaps the store is still seen on the next request. The function
// values are the api-specific concerns the leaf must not own.
type Deps struct {
	// Tokens returns the currently-active token store. A getter (not a value)
	// so token rotation via SetTokens is reflected per request.
	Tokens          func() *tokenstore.TokenStore
	RateLimiter     *ratelimit.RateLimiter
	Logger          *slog.Logger
	SecurityHeaders func(http.ResponseWriter, *http.Request)
	ClientIP        ClientIPFunc
	WriteErr        ErrorFunc
	// LocalToken returns the daemon's local command-line credential, an admin
	// bearer published in a private file on the host for `niac status` and
	// friends. Empty before the daemon publishes it.
	LocalToken func() string
	// Session reports the administrator a request's browser session (cookie,
	// or the same access token as a bearer) speaks for. A session is admin
	// scope: it is the one human account.
	Session func(*http.Request) (username string, ok bool)
}

// Middleware wraps a handler with security headers, per-IP rate limiting,
// bearer-token authentication, and scope enforcement. It stashes
// the resolved scope on the request context (see WithScope) for downstream
// gates like AdminProtect. Logic is unchanged from the previous *Server method;
// only the dependencies are now injected.
func Middleware(d Deps, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The registrar assigned the request ID (and set X-Request-ID) before
		// this middleware runs; log lines quote the same one the client got.
		requestID := route.RequestID(r.Context())

		d.SecurityHeaders(w, r)

		// FEATURE #104: per-IP rate limiting.
		clientIP := d.ClientIP(r)
		if !d.RateLimiter.GetLimiter(clientIP).Allow() {
			d.WriteErr(w, r, http.StatusTooManyRequests, "rate_limit_exceeded",
				"Rate limit exceeded. Please try again later.")
			d.Logger.WarnContext(r.Context(), "[API] Rate limit exceeded",
				"event", "api.rate_limited",
				"requestID", requestID,
				"clientIP", clientIP,
				"userAgent", r.UserAgent(),
				"path", r.URL.Path)

			return
		}

		if username, ok := d.Session(r); ok {
			next(w, r.WithContext(WithUser(WithScope(r.Context(), tokenstore.ScopeAdmin), username)))

			return
		}

		// Only accept the Authorization header (not query params, for security).
		// There is no unauthenticated path: a request without a session, the
		// local CLI credential or an API token is refused, on any bind.
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if local := d.LocalToken(); local != "" && token != "" &&
			subtle.ConstantTimeCompare([]byte(token), []byte(local)) == 1 {
			next(w, r.WithContext(WithScope(r.Context(), tokenstore.ScopeAdmin)))

			return
		}

		var (
			scope tokenstore.TokenScope
			ok    bool
		)
		if tokens := d.Tokens(); tokens != nil {
			scope, ok = tokens.Lookup(token)
		}
		if !ok {
			d.WriteErr(w, r, http.StatusUnauthorized, "unauthorized",
				"Invalid or missing authentication token")
			d.Logger.WarnContext(r.Context(),
				"[API] Unauthorized request",
				"event", "auth.unauthorized",
				"requestID", requestID,
				"clientIP", clientIP,
				"userAgent", r.UserAgent(),
				"path", r.URL.Path,
				"tokenPresent", token != "",
			)

			return
		}

		// Wave 2: scope enforcement. Safe methods (GET/HEAD/OPTIONS/TRACE)
		// accept ScopeReadOnly; state-changing methods require ScopeReadWrite.
		// A read-only token attempting a write returns 403 (valid token, just
		// under-privileged) rather than 401.
		required := tokenstore.RequiredScopeForMethod(r.Method)
		if scope < required {
			d.WriteErr(w, r, http.StatusForbidden, "forbidden", "token lacks required scope")
			// #1257 (Wave 5): unified `event=auth.forbidden` across
			// seed/niac/stem so SIEM rules can filter authz denials with one
			// expression. `reason` distinguishes niac's scope-based denial from
			// seed's role-based denial so detections can still split on mechanism.
			d.Logger.WarnContext(r.Context(),
				"[API] Forbidden request: token scope insufficient",
				"event", "auth.forbidden",
				"reason", "scope",
				"requestID", requestID,
				"clientIP", clientIP,
				"userAgent", r.UserAgent(),
				"path", r.URL.Path,
				"method", r.Method,
				"tokenScope", scope.String(),
				"requiredScope", required.String(),
			)
			return
		}

		// #743: stash the resolved scope so AdminProtect (and future scope-aware
		// middleware) can read it without re-doing token lookup.
		next(w, r.WithContext(WithScope(r.Context(), scope)))
	}
}

// AdminProtect wraps handlers that require ScopeAdmin (destructive
// whole-config operations like replacing the topology via /api/v1/config).
// Middleware must run upstream — AdminProtect reads the scope it stashed; an
// unstashed context is treated as 403 so missing wiring fails closed rather
// than silently bypassing.
//
// Safe methods are exempt, so a route that serves both a read and a
// destructive write can carry one admin flag without putting its GET behind
// admin too. This mirrors csrf.Protect, which skips safe methods for the same
// reason, and it reuses RequiredScopeForMethod so "safe" is defined in exactly
// one place.
func AdminProtect(
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tokenstore.RequiredScopeForMethod(r.Method) == tokenstore.ScopeReadOnly {
			next(w, r)

			return
		}

		scope, ok := ScopeFromContext(r.Context())
		if !ok || scope < tokenstore.ScopeAdmin {
			writeErr(w, r, http.StatusForbidden, "forbidden",
				"this operation requires an admin-scoped token")
			logger.WarnContext(r.Context(),
				"[API] Forbidden request: admin scope required",
				"event", "auth.forbidden",
				"reason", "scope",
				"requestID", route.RequestID(r.Context()),
				"clientIP", clientIP(r),
				"userAgent", r.UserAgent(),
				"path", r.URL.Path,
				"method", r.Method,
				"requiredScope", tokenstore.ScopeAdmin.String(),
			)

			return
		}

		next(w, r)
	}
}
