// SPDX-License-Identifier: BUSL-1.1

package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// ErrorFunc writes a structured error response. Auth rejections carry no
// structured details, so the signature is narrower than the api package's
// writeError (which takes a []ErrorDetail this leaf must not import); the api
// package adapts writeError to this type.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, status int, code, message string)

// CodeSetupRequired is the refusal code for a daemon with no administrator.
const CodeSetupRequired = "setup_required"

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
	Tokens      func() *tokenstore.TokenStore
	RateLimiter *ratelimit.Limiter
	Logger      *slog.Logger
	ClientIP    ClientIPFunc
	WriteErr    ErrorFunc
	// WriteUnreadable answers a request whose account could not be read, and logs why.
	WriteUnreadable func(w http.ResponseWriter, r *http.Request, cause error)
	// Session reports the administrator a request's session speaks for: a
	// browser session (cookie, or the same access token as a bearer) or the
	// daemon's local command-line credential (a bearer only). Either is admin
	// scope: it is the one human account. session.ErrUnavailable means the
	// account could not be read, any other error that there is no such session.
	Session func(*http.Request) (username string, err error)
	// SetupRequired reports a daemon with no administrator yet, which has no
	// local credential to publish; its refusal says how to set one up.
	SetupRequired func() bool
}

// Middleware wraps a handler with per-IP rate limiting,
// bearer-token authentication, and scope enforcement. It stashes
// the resolved scope on the request context (see WithScope) for downstream
// gates like AdminProtect. Logic is unchanged from the previous *Server method;
// only the dependencies are now injected.
func Middleware(d Deps, next http.HandlerFunc) http.HandlerFunc {
	authenticated := Authenticate(d, next)
	return func(w http.ResponseWriter, r *http.Request) {
		// FEATURE #104: per-IP rate limiting.
		clientIP := d.ClientIP(r)
		if dec := d.RateLimiter.Allow(clientIP); !dec.Allowed {
			ratelimit.Refuse(w, r, ratelimit.ErrorFunc(d.WriteErr), dec, "rate_limit_exceeded",
				"Rate limit exceeded. Please try again later.")
			d.Logger.WarnContext(r.Context(), "[API] Rate limit exceeded",
				"event", "api.rate_limited",
				"requestID", route.RequestID(r.Context()),
				"clientIP", clientIP,
				"userAgent", r.UserAgent(),
				"path", r.URL.Path)

			return
		}
		authenticated(w, r)
	}
}

// Authenticate is [Middleware] without the rate limit: the registrar runs it
// again once a request's body has been read, and that is not a second request.
func Authenticate(d Deps, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The registrar assigned the request ID (and set X-Request-ID) before
		// this middleware runs; log lines quote the same one the client got.
		requestID := route.RequestID(r.Context())
		clientIP := d.ClientIP(r)

		username, sessionErr := d.Session(r)
		if sessionErr == nil {
			next(w, r.WithContext(WithUser(WithScope(r.Context(), tokenstore.ScopeAdmin), username)))

			return
		}

		// Only accept the Authorization header (not query params, for security).
		// There is no unauthenticated path: a request without a session, the
		// local CLI credential or an API token is refused, on any bind.
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

		var (
			scope tokenstore.TokenScope
			ok    bool
		)
		if tokens := d.Tokens(); tokens != nil {
			scope, ok = tokens.Lookup(token)
		}
		if !ok && errors.Is(sessionErr, session.ErrUnavailable) {
			// No 401: the page takes that for the end of its session.
			d.WriteUnreadable(w, r, sessionErr)
			return
		}
		if !ok {
			code, message := "unauthorized", "Invalid or missing authentication token"
			if d.SetupRequired() {
				code, message = CodeSetupRequired, "NIAC has no administrator yet, so it has no credential "+
					"for the command line or a browser."
			}
			d.WriteErr(w, r, http.StatusUnauthorized, code, message)
			authlog.Forbidden(r.Context(),
				d.Logger.With("requestID", requestID, "userAgent", r.UserAgent(), "tokenPresent", token != ""),
				r, authlog.ReasonCredentials, clientIP, "")

			return
		}

		// Wave 2: scope enforcement. Safe methods (GET/HEAD/OPTIONS/TRACE)
		// accept ScopeReadOnly; state-changing methods require ScopeReadWrite.
		// A read-only token attempting a write returns 403 (valid token, just
		// under-privileged) rather than 401.
		required := tokenstore.RequiredScopeForMethod(r.Method)
		if scope < required {
			d.WriteErr(w, r, http.StatusForbidden, "forbidden",
				"The request's token does not have the scope this action needs.")
			authlog.Forbidden(r.Context(), d.Logger, r, authlog.ReasonScope, clientIP, "")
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
	admin := RequireAdmin(logger, clientIP, writeErr, next)

	return func(w http.ResponseWriter, r *http.Request) {
		if tokenstore.RequiredScopeForMethod(r.Method) == tokenstore.ScopeReadOnly {
			next(w, r)

			return
		}
		admin(w, r)
	}
}

// IsAdmin reports whether the request has the admin scope. One without a scope
// never went through Middleware and has not.
func IsAdmin(ctx context.Context) bool {
	scope, ok := ScopeFromContext(ctx)

	return ok && scope == tokenstore.ScopeAdmin
}

// RequireAdmin is AdminProtect for a route whose reads are an administrator's
// too: it exempts no method.
func RequireAdmin(
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !IsAdmin(r.Context()) {
			writeErr(w, r, http.StatusForbidden, "forbidden",
				"This action needs an admin-scoped token or a signed-in session.")
			authlog.Forbidden(r.Context(), logger, r, authlog.ReasonScope, clientIP(r), "")

			return
		}

		next(w, r)
	}
}
