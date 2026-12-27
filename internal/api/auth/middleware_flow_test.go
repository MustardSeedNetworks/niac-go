// SPDX-License-Identifier: BUSL-1.1

package auth_test

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	frl "github.com/MustardSeedNetworks/roots/pkg/ratelimit"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// outcome is what the downstream handler observed, or the rejection written.
type outcome struct {
	status   int
	code     string
	reached  bool
	scope    tokenstore.TokenScope
	hasScope bool
	user     string
}

type flowCase struct {
	name      string
	method    string
	header    string // Authorization header value, "" for none
	unclaimed bool   // the daemon has no administrator yet
	session   string // username the Session func reports, "" for no session
	// sessionErr is why the Session func reports none; nil for ErrNoToken.
	sessionErr error
	tokens     *tokenstore.TokenStore
	burst      int
	drain      bool // spend the rate-limit burst before the request under test
	want       outcome
	wantLogs   []string // events expected in the log, in order
}

func runFlow(t *testing.T, tc flowCase) (outcome, []map[string]any) {
	t.Helper()

	var got outcome
	records := captureLogs(t, func(logger *slog.Logger) {
		burst := tc.burst
		if burst == 0 {
			burst = 100
		}
		handler := auth.Middleware(auth.Deps{
			Tokens: func() *tokenstore.TokenStore { return tc.tokens },
			// One token an hour: the burst is the whole budget for the test.
			RateLimiter: frl.New(frl.Config{Limit: 1, Window: time.Hour, Burst: burst}),
			Logger:      logger,
			ClientIP:    testClientIP,
			WriteErr: func(w http.ResponseWriter, _ *http.Request, status int, code, _ string) {
				got.status, got.code = status, code
				w.WriteHeader(status)
			},
			WriteUnreadable: func(w http.ResponseWriter, _ *http.Request, cause error) {
				if !errors.Is(cause, session.ErrUnavailable) {
					t.Errorf("cause = %v", cause)
				}
				got.status = http.StatusServiceUnavailable
				w.WriteHeader(got.status)
			},
			SetupRequired: func() bool { return tc.unclaimed },
			Session: func(*http.Request) (string, error) {
				if tc.session == "" && tc.sessionErr == nil {
					return "", session.ErrNoToken
				}
				return tc.session, tc.sessionErr
			},
		}, func(w http.ResponseWriter, r *http.Request) {
			got.reached = true
			got.status = http.StatusOK
			got.scope, got.hasScope = auth.ScopeFromContext(r.Context())
			got.user = auth.UserFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		method := tc.method
		if method == "" {
			method = http.MethodGet
		}
		send := func() {
			req := httptest.NewRequest(method, "/api/v1/devices", nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			handler(httptest.NewRecorder(), req)
		}
		if tc.drain {
			for range burst {
				send()
			}
			got = outcome{}
		}
		send()
	})

	return got, records
}

func eventNames(records []map[string]any) []string {
	var events []string
	for _, r := range records {
		if e, ok := r["event"].(string); ok {
			events = append(events, e)
		}
	}

	return events
}

func TestMiddleware_Flow(t *testing.T) {
	t.Parallel()

	store := tokenstore.NewTokenStore([]tokenstore.ScopedToken{
		{Value: "ro", Scope: tokenstore.ScopeReadOnly},
		{Value: "rw", Scope: tokenstore.ScopeReadWrite},
		{Value: "adm", Scope: tokenstore.ScopeAdmin},
	})

	cases := []flowCase{
		{
			name: "no credentials is refused", tokens: store,
			want:     outcome{status: 401, code: "unauthorized"},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name: "unknown bearer is refused the same way as none", tokens: store, header: "Bearer nope",
			want:     outcome{status: 401, code: "unauthorized"},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name: "authorization without Bearer prefix is treated as a raw token", tokens: store, header: "Basic rw",
			want:     outcome{status: 401, code: "unauthorized"},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name: "nil token store refuses instead of panicking", header: "Bearer rw",
			want:     outcome{status: 401, code: "unauthorized"},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name: "a session whose account cannot be read is not refused as ended", tokens: store,
			sessionErr: session.ErrUnavailable,
			want:       outcome{status: 503},
		},
		{
			name: "an API token does not need the account", tokens: store, header: "Bearer ro",
			sessionErr: session.ErrUnavailable,
			want:       outcome{status: 200, reached: true, scope: tokenstore.ScopeReadOnly, hasScope: true},
		},
		{
			name: "a daemon with no administrator says setup is required", tokens: store, unclaimed: true,
			header:   "Bearer nope",
			want:     outcome{status: 401, code: auth.CodeSetupRequired},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name: "an API token still works before setup", tokens: store, unclaimed: true, header: "Bearer rw",
			method: http.MethodPost,
			want:   outcome{status: 200, reached: true, scope: tokenstore.ScopeReadWrite, hasScope: true},
		},
		{
			name: "session is admin and carries the username", tokens: store, session: "kris", method: http.MethodPost,
			want: outcome{status: 200, reached: true, scope: tokenstore.ScopeAdmin, hasScope: true, user: "kris"},
		},
		{
			name: "session wins over a bad bearer", tokens: store, session: "kris", header: "Bearer nope",
			want: outcome{status: 200, reached: true, scope: tokenstore.ScopeAdmin, hasScope: true, user: "kris"},
		},
		{
			name: "read-only token may read", tokens: store, header: "Bearer ro",
			want: outcome{status: 200, reached: true, scope: tokenstore.ScopeReadOnly, hasScope: true},
		},
		{
			name: "read-only token may not write", tokens: store, header: "Bearer ro", method: http.MethodPut,
			want:     outcome{status: 403, code: "forbidden"},
			wantLogs: []string{"auth.forbidden"},
		},
		{
			name:   "read-write token may write and gets no user",
			tokens: store,
			header: "Bearer rw",
			method: http.MethodPatch,
			want:   outcome{status: 200, reached: true, scope: tokenstore.ScopeReadWrite, hasScope: true},
		},
		{
			name: "admin token may write", tokens: store, header: "Bearer adm", method: http.MethodDelete,
			want: outcome{status: 200, reached: true, scope: tokenstore.ScopeAdmin, hasScope: true},
		},
		{
			name:     "rate limit applies before any credential check",
			tokens:   store,
			header:   "Bearer adm",
			burst:    1,
			drain:    true,
			want:     outcome{status: 429, code: "rate_limit_exceeded"},
			wantLogs: []string{"api.rate_limited"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, records := runFlow(t, tc)
			if got != tc.want {
				t.Errorf("outcome = %+v, want %+v", got, tc.want)
			}

			if events := eventNames(records); !slices.Equal(events, tc.wantLogs) {
				t.Errorf("events = %v, want %v", events, tc.wantLogs)
			}
		})
	}
}

// TestMiddleware_UnauthorizedLogNeverContainsToken pins that a rejected
// credential is reported only as present/absent, never echoed into the log.
func TestMiddleware_UnauthorizedLogNeverContainsToken(t *testing.T) {
	t.Parallel()

	const secret = "super-secret-guess"
	_, records := runFlow(t, flowCase{
		tokens: tokenstore.NewTokenStore(nil), header: "Bearer " + secret,
	})

	var found bool
	for _, r := range records {
		if r["event"] != "auth.forbidden" || r["reason"] != "credentials" {
			continue
		}
		found = true
		if r["tokenPresent"] != true {
			t.Errorf("tokenPresent = %v, want true", r["tokenPresent"])
		}
		for k, v := range r {
			if s, ok := v.(string); ok && s == secret {
				t.Errorf("log field %q echoes the presented token", k)
			}
		}
	}
	if !found {
		t.Fatal("no auth.forbidden reason=credentials record")
	}
}

func TestUserContext(t *testing.T) {
	t.Parallel()

	if got := auth.UserFromContext(t.Context()); got != "" {
		t.Errorf("UserFromContext(empty) = %q, want empty", got)
	}
	ctx := auth.WithUser(t.Context(), "kris")
	if got := auth.UserFromContext(ctx); got != "kris" {
		t.Errorf("UserFromContext = %q, want kris", got)
	}
	if _, ok := auth.ScopeFromContext(ctx); ok {
		t.Error("WithUser must not imply a scope")
	}
}
