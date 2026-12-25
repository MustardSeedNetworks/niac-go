// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/content"
)

// bodyAfter is a request body that runs before when it is first read.
type bodyAfter struct {
	io.Reader

	before func()
}

func (b *bodyAfter) Read(p []byte) (int, error) {
	if b.before != nil {
		b.before()
		b.before = nil
	}
	return b.Reader.Read(p)
}

// heldRequest is a request with bearer's credential that runs before once its
// body is asked for.
func (h *stepUpHarness) heldRequest(method, path, bearer, body string, before func()) *http.Request {
	h.t.Helper()
	req := httptest.NewRequest(method, path, &bodyAfter{Reader: strings.NewReader(body), before: before})
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("If-Match", `"held"`)
	token, err := h.server.csrf.GetOrCreate(csrf.SessionKey(bearer))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("X-Csrf-Token", token)
	return req
}

// browser starts a session and returns its bearer and its claims.
func (h *stepUpHarness) browser() (string, session.Claims) {
	h.t.Helper()
	tokens, err := h.server.account.Sessions().Start("admin")
	if err != nil {
		h.t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.Access)
	claims, err := h.server.account.Sessions().AuthenticateRequest(req)
	if err != nil {
		h.t.Fatal(err)
	}
	return tokens.Access, claims
}

func (h *stepUpHarness) grant(req *http.Request, claims session.Claims) {
	h.t.Helper()
	token, _, err := h.server.account.StepUps().GrantVerified(req.Context(), claims,
		func(context.Context) error { return nil })
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set(StepUpHeader, token)
}

// endings are the ways a credential ends.
func (h *stepUpHarness) endings() map[string]func() (string, session.Claims, func()) {
	n := 0
	next := func() string { n++; return fmt.Sprintf("quite another long password %d", n) }
	current := accountTestPassword
	return map[string]func() (string, session.Claims, func()){
		"recovery": func() (string, session.Claims, func()) {
			bearer, claims := h.browser()
			return bearer, claims, func() { current = next(); h.recoverAccount(current) }
		},
		"password change": func() (string, session.Claims, func()) {
			bearer, claims := h.browser()
			_, other := h.browser()
			return bearer, claims, func() {
				to := next()
				if _, err := h.server.account.ChangePassword(
					h.t.Context(),
					"192.0.2.9",
					other,
					current,
					to,
				); err != nil {
					h.t.Fatal(err)
				}
				current = to
			}
		},
		"API token removed": func() (string, session.Claims, func()) {
			token := generateTestToken()
			h.server.SetTokens([]tokenstore.ScopedToken{{Value: token, Scope: tokenstore.ScopeAdmin}})
			return token, session.Claims{}, func() { h.server.SetTokens(nil) }
		},
	}
}

// heldWrite is one write of the API.
type heldWrite struct{ method, path string }

// heldWrites are the writes behind a sign-in, from the route list, so a new
// one is covered the day it is added.
func heldWrites() []heldWrite {
	const drafts = "/api/v1/library/drafts/"
	writes := []heldWrite{{http.MethodPatch, drafts + "lab/topology"}, {http.MethodPut, drafts + "lab/behaviors"}}
	for _, p := range RouteManifest() {
		path := p.Path
		if strings.HasSuffix(path, "/") {
			path += "lab"
		}
		for _, method := range p.Methods {
			switch {
			case !p.Auth, isSafeMethod(method):
			case p.SelfRecheck && method == http.MethodDelete:
				// A handler that checks its own caller never waits for the body
				// of a DELETE.
			case p.Path == drafts && method == http.MethodPatch:
				// Only below a draft: the two above.
			default:
				writes = append(writes, heldWrite{method, path})
			}
		}
	}
	return writes
}

func TestEveryWriteChecksTheCaller(t *testing.T) {
	h, network := maintenanceHarness(t)
	h.server.cfg.Replay = &stubReplay{}
	h.server.cfg.InstallPack = content.Extract
	unlimited := ratelimit.New(1e6, 1<<20)
	for _, limiter := range []**ratelimit.Limiter{
		&h.server.rateLimiter, &h.server.writeLimiter, &h.server.walkLimiter,
		&h.server.uploadLimiter, &h.server.fileLimiter, &h.server.authLimiter,
	} {
		*limiter = unlimited
	}
	h.mux = h.server.apiHandler()
	draft, err := h.server.library.CreateDraft("lab", labNetwork)
	if err != nil {
		t.Fatal(err)
	}

	writes := heldWrites()
	for name, begin := range h.endings() {
		t.Run(name, func(t *testing.T) {
			for _, write := range writes {
				h.checkHeldWrite(t, write, draft.Revision, begin)
			}
		})
	}
	got, err := os.ReadFile(network)
	if err != nil || string(got) != labNetwork {
		t.Errorf("the library changed: %q, %v", got, err)
	}
	after, err := h.server.library.ReadDraft("lab")
	if err != nil || after.Revision != draft.Revision {
		t.Errorf("the draft changed: %+v, %v", after, err)
	}
	if len(h.daemon.policies) != 0 {
		t.Errorf("the attachment policies changed: %v", h.daemon.policies)
	}
}

// checkHeldWrite expects write to be checked again once its body is read.
func (h *stepUpHarness) checkHeldWrite(
	t *testing.T, write heldWrite, revision string, begin func() (string, session.Claims, func()),
) {
	t.Helper()
	bearer, claims, end := begin()
	read := false
	req := h.heldRequest(write.method, write.path, bearer, "{}", func() { read = true; end() })
	req.Header.Set("If-Match", strconv.Quote(revision))
	browser := claims.SessionID != ""
	if browser {
		h.grant(req, claims)
	}
	rec := httptest.NewRecorder()
	h.mux.ServeHTTP(rec, req)
	if !browser && !read && rec.Code == http.StatusForbidden {
		return // a browser-only action refuses an API token first
	}
	if rec.Code != http.StatusUnauthorized || !read {
		t.Errorf("%s %s: %d, body read %v; want 401 after the body: %s",
			write.method, write.path, rec.Code, read, rec.Body)
	}
}

// TestRestoreChecksTheCaller: a backup is applied for a caller whose session is
// in force once it has been received, whatever follows the archive in the body.
func TestRestoreChecksTheCaller(t *testing.T) {
	// More than a reader buffers, and nothing gzip can shrink.
	extra := make([]byte, 256<<10)
	if _, err := rand.Read(extra); err != nil {
		t.Fatal(err)
	}
	for name, tt := range map[string]struct {
		upload  func(t *testing.T, archive []byte) []byte
		ended   int
		inForce int
	}{
		"the archive alone": {
			upload:  func(_ *testing.T, archive []byte) []byte { return archive },
			ended:   http.StatusUnauthorized,
			inForce: http.StatusOK,
		},
		"bytes after the tar end marker": {
			upload: func(t *testing.T, archive []byte) []byte {
				return gzipped(t, append(gunzipped(t, archive), extra...))
			},
			ended:   http.StatusUnauthorized,
			inForce: http.StatusOK,
		},
		"a second gzip stream": {
			upload: func(t *testing.T, archive []byte) []byte {
				return slices.Concat(archive, gzipped(t, extra))
			},
			ended:   http.StatusUnauthorized,
			inForce: http.StatusOK,
		},
		// Not an archive for anyone: refused before the body ends.
		"bytes after the gzip stream": {
			upload:  func(_ *testing.T, archive []byte) []byte { return slices.Concat(archive, extra) },
			ended:   http.StatusBadRequest,
			inForce: http.StatusBadRequest,
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, network := maintenanceHarness(t)
			upload := string(tt.upload(t, h.post("/api/v1/library/backup", "", false).Body.Bytes()))
			const edited = "devices: []\n"
			if err := os.WriteFile(network, []byte(edited), 0o600); err != nil {
				t.Fatal(err)
			}
			restore := func(before func()) int {
				bearer, claims := h.browser()
				req := h.heldRequest(http.MethodPost, "/api/v1/library/restore", bearer, upload, before)
				h.grant(req, claims)
				rec := httptest.NewRecorder()
				h.mux.ServeHTTP(rec, req)
				return rec.Code
			}
			before := libraryFiles(t, h)
			if code := restore(func() { h.recoverAccount("quite another long password") }); code != tt.ended {
				t.Errorf("status = %d, want %d", code, tt.ended)
			}
			if got, err := os.ReadFile(network); err != nil || string(got) != edited {
				t.Errorf("the library changed: %q, %v", got, err)
			}
			if after := libraryFiles(t, h); !slices.Equal(after, before) {
				t.Errorf("the refused restore left files: %v, want %v", after, before)
			}
			if code := restore(nil); code != tt.inForce {
				t.Errorf("from a session in force: %d, want %d", code, tt.inForce)
			}
		})
	}
}

func libraryFiles(t *testing.T, h *stepUpHarness) []string {
	t.Helper()
	var names []string
	if err := fs.WalkDir(os.DirFS(h.server.library.Root()), ".", func(path string, _ fs.DirEntry, err error) error {
		names = append(names, path)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return names
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	gz := gzip.NewWriter(&out)
	_, err := gz.Write(data)
	if err = errors.Join(err, gz.Close()); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func gunzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestTheSecondCheckIsNotASecondRequest: one write takes one place in the
// per-address limit.
func TestTheSecondCheckIsNotASecondRequest(t *testing.T) {
	h := newStepUpHarness(t)
	bearer, _ := h.browser()
	const writes = 4
	h.server.rateLimiter = ratelimit.New(1, writes)
	h.mux = h.server.apiHandler()
	for i := range writes {
		rec := httptest.NewRecorder()
		h.mux.ServeHTTP(rec, h.heldRequest(http.MethodPut, "/api/v1/alerts", bearer, "{}", nil))
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("write %d of %d is over a limit of %d", i+1, writes, writes)
		}
	}
}
