package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/csrf"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// authDeps builds the dependency set the auth.Middleware needs from this
// server. Tokens is a getter so a SIGHUP token rotation (SetTokens swaps the
// store) is reflected on the next request rather than frozen at registration.
func (s *Server) authDeps() auth.Deps {
	return auth.Deps{
		Tokens:          func() *tokenstore.TokenStore { return s.tokens },
		RateLimiter:     s.rateLimiter,
		Logger:          s.logger,
		Addr:            s.cfg.Addr,
		SecurityHeaders: addSecurityHeaders,
		ClientIP:        s.clientIP,
		WriteErr:        simpleErr,
		NonLoopback:     addrIsNonLoopback,
		Session:         s.sessionUser,
	}
}

// sessionUser authenticates a request's browser session. The account is nil
// until Start opens it (and in handler tests that never start a listener).
func (s *Server) sessionUser(r *http.Request) (string, bool) {
	if s.account == nil {
		return "", false
	}
	sessions := s.account.Sessions()
	token, ok := sessions.AccessToken(r)
	if !ok {
		return "", false
	}
	claims, err := sessions.Authenticate(token)
	if err != nil {
		return "", false
	}
	return claims.Username, true
}

// csrfKey is the CSRF session key for every route and for the token endpoint:
// sha256 of the session's access token (cookie first, then bearer), or of the
// bearer alone. Every request has a key, so a mutating request without one is
// still checked against the empty bearer's token rather than waved through.
func (s *Server) csrfKey(r *http.Request) (string, bool) {
	if s.account != nil {
		if key, ok := s.account.Sessions().CSRFKey(r); ok {
			return key, true
		}
	}
	return csrf.SessionKeyFromRequest(r), true
}

// addSecurityHeaders adds security headers to all HTTP responses
// SECURITY FIX #102: Comprehensive security headers to prevent web attacks.
func addSecurityHeaders(w http.ResponseWriter, r *http.Request) {
	// Prevent MIME type sniffing
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// Prevent clickjacking attacks
	w.Header().Set("X-Frame-Options", "DENY")

	// Enable XSS protection (legacy, but still useful for older browsers)
	w.Header().Set("X-XSS-Protection", "1; mode=block")

	// Content Security Policy - restrict resource loading.
	// Note: fonts.googleapis.com and fonts.gstatic.com are allowed for Google Fonts.
	// script-src no longer permits 'unsafe-inline'; the only inline handler we
	// had (a font loader onload) was removed from index.html. style-src still
	// allows 'unsafe-inline' because Tailwind v4 emits inline <style> blocks
	// during HMR and a few first-paint utility rules; revisiting requires a
	// nonced build pipeline (tracked separately).
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; "+
			"script-src 'self'; "+
			"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; "+
			"img-src 'self' data:; "+
			"font-src 'self' https://fonts.gstatic.com; "+
			"connect-src 'self'; "+
			"object-src 'none'; "+
			"base-uri 'self'; "+
			"form-action 'self'")

	// Only add HSTS if connection is over TLS
	if r.TLS != nil {
		w.Header().Set("Strict-Transport-Security",
			"max-age=31536000; includeSubDomains")
	}

	// Restrict browser features
	w.Header().Set("Permissions-Policy",
		"geolocation=(), microphone=(), camera=(), payment=(), usb=(), magnetometer=()")

	// Control referrer information
	w.Header().Set("Referrer-Policy", "no-referrer")

	// CORS: restrict to same-origin only
	origin := r.Header.Get("Origin")
	if origin != "" {
		// Only allow same-origin requests; reject cross-origin
		host := r.Host
		if origin == "http://"+host || origin == "https://"+host {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Csrf-Token, X-Request-ID")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		}
	}

	// Prevent caching of API responses
	w.Header().Set("Cache-Control", "no-store")
}

func withSecurityHeaders(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		addSecurityHeaders(w, r)
		next(w, r)
	}
}
