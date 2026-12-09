// Package ratelimit is niac's rate-limit policy: the per-endpoint middleware
// wrappers, their error codes and logs, over the shared limiter in foundation
// pkg/ratelimit. It is a leaf of internal/api (see ADR-0006): it never
// imports the api package, so the boundary is enforced by depguard.
package ratelimit

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	frl "github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
)

// Limiter is the shared per-key token bucket.
type Limiter = frl.Limiter

// New returns a limiter that refills perSecond tokens every second per key
// and holds at most burst.
func New(perSecond, burst int) *Limiter {
	return frl.New(frl.Config{Limit: perSecond, Window: time.Second, Burst: burst})
}

// ClientIPFunc extracts the client IP from a request. The api package injects
// its client-address policy so the leaf needs no knowledge of proxy headers.
type ClientIPFunc func(*http.Request) string

// ErrorFunc writes a structured error response. Rate-limit rejections never
// carry error details, so the signature is intentionally narrower than the
// api package's writeError (which takes a []ErrorDetail the leaf must not
// import). The api package adapts writeError to this type.
type ErrorFunc func(w http.ResponseWriter, r *http.Request, status int, code, message string)

// Refuse advises the client when to retry, whole seconds rounded up and never
// below one, then writes the 429 through writeErr.
func Refuse(w http.ResponseWriter, r *http.Request, writeErr ErrorFunc, d frl.Decision, code, message string) {
	seconds := max(1, int((d.RetryAfter+time.Second-1)/time.Second))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeErr(w, r, http.StatusTooManyRequests, code, message)
}

// Upload applies stricter rate limiting for upload endpoints.
func Upload(
	rl *Limiter,
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if d := rl.Allow(ip); !d.Allowed {
			Refuse(w, r, writeErr, d, "upload_rate_limit_exceeded",
				"Upload rate limit exceeded. Please wait before uploading again.")
			logger.WarnContext(
				r.Context(),
				"[API] Upload rate limit exceeded",
				"clientIP",
				ip,
				"path",
				r.URL.Path,
			)
			return
		}
		next(w, r)
	}
}

// Write applies moderate rate limiting for state-changing methods.
func Write(
	rl *Limiter,
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.Method == http.MethodPut ||
			r.Method == http.MethodPatch || r.Method == http.MethodDelete {
			ip := clientIP(r)
			if d := rl.Allow(ip); !d.Allowed {
				Refuse(w, r, writeErr, d, "write_rate_limit_exceeded",
					"Write rate limit exceeded. Please wait before making more changes.")
				logger.WarnContext(
					r.Context(),
					"[API] Write rate limit exceeded",
					"clientIP",
					ip,
					"path",
					r.URL.Path,
				)
				return
			}
		}
		next(w, r)
	}
}

// Walk applies rate limiting for walk-file operations.
func Walk(
	rl *Limiter,
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if d := rl.Allow(ip); !d.Allowed {
			Refuse(w, r, writeErr, d, "walk_rate_limit_exceeded",
				"Walk file operation rate limit exceeded. Please wait before trying again.")
			logger.WarnContext(
				r.Context(),
				"[API] Walk rate limit exceeded",
				"clientIP",
				ip,
				"path",
				r.URL.Path,
			)
			return
		}
		next(w, r)
	}
}

// File applies rate limiting for file-listing operations (prevents rapid
// enumeration of the file listing endpoint).
func File(
	rl *Limiter,
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if d := rl.Allow(ip); !d.Allowed {
			Refuse(w, r, writeErr, d, "file_rate_limit_exceeded",
				"File listing rate limit exceeded. Please wait before trying again.")
			logger.WarnContext(
				r.Context(),
				"[API] File rate limit exceeded",
				"clientIP",
				ip,
				"path",
				r.URL.Path,
			)
			return
		}
		next(w, r)
	}
}

// Auth limits the public account routes (login, setup, refresh, recovery) on
// every method. They sit outside the auth middleware and its general limiter;
// the login guard's lockout sits behind this one.
func Auth(
	rl *Limiter,
	logger *slog.Logger,
	clientIP ClientIPFunc,
	writeErr ErrorFunc,
	next http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if d := rl.Allow(ip); !d.Allowed {
			Refuse(w, r, writeErr, d, "auth_rate_limit_exceeded",
				"Too many sign-in requests. Please wait before trying again.")
			logger.WarnContext(r.Context(), "[API] Auth rate limit exceeded", "event", "api.rate_limited",
				"clientIP", ip, "path", r.URL.Path)
			return
		}
		next(w, r)
	}
}
