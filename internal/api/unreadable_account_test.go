// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"
)

// breakAccountStore leaves the account store unreadable: a directory where its
// files were makes the next write fail, and the reload after it.
func (h *accountHarness) breakAccountStore(cookies []*http.Cookie) {
	h.t.Helper()
	broken := 0
	err := filepath.WalkDir(h.server.cfg.DataDir, func(path string, _ os.DirEntry, err error) error {
		if err != nil || !slices.Contains(credstore.Files(), filepath.Base(path)) {
			return err
		}
		broken++
		if err = os.Remove(path); err != nil {
			return err
		}
		return os.Mkdir(path, 0o700)
	})
	if err != nil || broken != len(credstore.Files()) {
		h.t.Fatalf("replaced %d files, want %d: %v", broken, len(credstore.Files()), err)
	}
	rec := h.do(http.MethodPost, "/api/v1/auth/password",
		`{"currentPassword":"`+accountTestPassword+`","newPassword":"copper meadow thistle anchor drift 9"}`,
		cookies, map[string]string{csrf.HeaderName: h.csrfFor(cookies)})
	if rec.Code < http.StatusInternalServerError {
		h.t.Fatalf("the store still writes: %d %s", rec.Code, rec.Body)
	}
}

// TestAnUnreadableAccountIsNotTheEndOfASession: while the store cannot be
// read, a request and a renewal are answered 503 and leave the cookies alone,
// so the page does not show the sign-in. An API token goes on working.
func TestAnUnreadableAccountIsNotTheEndOfASession(t *testing.T) {
	h := newAccountHarness(t)
	cookies := h.setUp()
	h.breakAccountStore(cookies)

	for what, rec := range map[string]*httptest.ResponseRecorder{
		"request": h.do(http.MethodGet, "/api/v1/auth/scope", "", cookies, nil),
		"refresh": h.do(http.MethodPost, "/api/v1/auth/refresh", "", cookies, nil),
	} {
		if rec.Code != http.StatusServiceUnavailable ||
			!strings.Contains(rec.Body.String(), errAccountUnreadable.Message) {
			t.Errorf("%s = %d %s, want 503 naming the account", what, rec.Code, rec.Body)
		}
		// JSON doubles the backslashes of a Windows path.
		if strings.Contains(strings.ReplaceAll(rec.Body.String(), `\\`, `\`), h.server.cfg.DataDir) {
			t.Errorf("%s tells where the store is: %s", what, rec.Body)
		}
		if set := rec.Result().Cookies(); len(set) != 0 {
			t.Errorf("%s touched the cookies: %v", what, set)
		}
	}
	if rec := h.scopeWithBearer(h.bearer); rec.Code != http.StatusOK {
		t.Errorf("API token = %d, want 200: %s", rec.Code, rec.Body)
	}
}

func TestStepUpRefusalOfAnUnreadableAccount(t *testing.T) {
	h := newAccountHarness(t)
	for err, want := range map[error]int{
		session.ErrUnavailable: http.StatusServiceUnavailable,
		stepup.ErrRequired:     http.StatusForbidden,
		stepup.ErrBrowserOnly:  http.StatusForbidden,
	} {
		rec := httptest.NewRecorder()
		h.server.refuseStepUp(rec, httptest.NewRequest(http.MethodPost, "/api/v1/update", nil), err)
		if rec.Code != want {
			t.Errorf("refusing %v = %d, want %d: %s", err, rec.Code, want, rec.Body)
		}
	}
}
