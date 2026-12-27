package api

import (
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// authDeps builds the dependency set the auth.Middleware needs from this
// server. Tokens is a getter so a SIGHUP token rotation (SetTokens swaps the
// store) is reflected on the next request rather than frozen at registration.
func (s *Server) authDeps() auth.Deps {
	return auth.Deps{
		Tokens:        func() *tokenstore.TokenStore { return s.tokens },
		RateLimiter:   s.rateLimiter,
		Logger:        s.logger,
		ClientIP:      s.clientIP,
		WriteErr:      errorFunc,
		Session:       s.sessionUser,
		SetupRequired: s.setupRequired,
		WriteUnreadable: func(w http.ResponseWriter, r *http.Request, cause error) {
			writeAPIError(w, r, errAccountUnreadable.WithCause(cause))
		},
	}
}

// sessionUser authenticates a request's session: a browser session, or the
// local CLI credential as a bearer (pkg/session refuses it from the cookie).
// The account is nil until Start opens it (and in handler tests that never
// start a listener).
func (s *Server) sessionUser(r *http.Request) (string, error) {
	claims, err := s.requestSession(r)
	return claims.Username, err
}

// setupRequired reports a daemon whose administrator is not set up yet.
func (s *Server) setupRequired() bool {
	if s.account == nil {
		return false
	}
	return s.account.Unclaimed()
}

// csrfKey is the CSRF session key for every route and for the token endpoint:
// sha256 of the access token however it arrived — the session cookie first,
// then any bearer (a session token, the local CLI credential or an API token).
// A request carrying neither has no session a forged request could ride, so it
// is not checked: an authenticated route has refused it already, and a logout
// that presents only the refresh cookie may still end that session (a
// cross-site page cannot send the SameSite=Strict cookie at all).
func (s *Server) csrfKey(r *http.Request) (string, bool) {
	if s.account != nil {
		return s.account.Sessions().CSRFKey(r)
	}
	bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return csrf.SessionKeyFromRequest(r), ok && bearer != ""
}

// contentSecurityPolicy is niac's CSP: roots fixes every other hardening
// header, the sources are the product's. fonts.googleapis.com and
// fonts.gstatic.com serve Google Fonts. script-src permits no 'unsafe-inline';
// the only inline handler (a font loader onload) was removed from index.html.
// style-src still allows 'unsafe-inline' because Tailwind v4 emits inline
// <style> blocks during HMR and a few first-paint utility rules; dropping it
// needs a nonced build pipeline.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"img-src 'self' data:; " +
	"font-src 'self' https://fonts.gstatic.com; " +
	"connect-src 'self'; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"form-action 'self'"

// browserPolicy wraps every response, the SPA shell and the public auth routes
// included, in the fleet's hardening headers and its CORS gate. niac admits no
// other origin, so the gate passes same-origin requests and refuses the rest
// with 403. Both constructors fail only on a malformed constant, a programming
// error, so they panic like the registrar's Scope hook does.
func browserPolicy(next http.Handler) http.Handler {
	headers, err := route.SecurityHeaders(contentSecurityPolicy)
	if err != nil {
		panic(err)
	}
	cors, err := route.CORS{}.Middleware(errorFunc)
	if err != nil {
		panic(err)
	}
	return headers(cors(noStore(next)))
}

// noStore keeps API answers, which carry operator data, out of every cache.
// The SPA handler overrides it for its content-hashed assets.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}
