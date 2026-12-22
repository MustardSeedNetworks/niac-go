// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

const oldFormatToken = "old-format-token-0123456789"

func oldFormatFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tokens.json")
	old := `{"tokens":[{"value":"` + oldFormatToken + `","scope":"admin"}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// An update onto a file from an earlier release must come up, or it would roll
// back every time. It comes up without that token, never without protection.
func TestOldTokenFileStartsWithoutItsTokens(t *testing.T) {
	path := oldFormatFile(t)
	server := NewServer(ServerConfig{
		DataDir: t.TempDir(), CertDir: t.TempDir(), LibraryRoot: t.TempDir(),
		TokenFile: path, Token: "env-token-0123456789",
	})
	t.Cleanup(server.csrf.Stop)
	if server.tokenFileErr != nil {
		t.Fatalf("Start would refuse: %v", server.tokenFileErr)
	}
	handler := server.apiHandler()
	for _, token := range []string{oldFormatToken, "env-token-0123456789", "", "niac"} {
		if code := getWith(handler, "/api/v1/stats", token).Code; code != http.StatusUnauthorized {
			t.Errorf("a request with %q = %d, want 401", token, code)
		}
	}
	server.SetTokens([]tokenstore.ScopedToken{{Value: "reader-token", Scope: tokenstore.ScopeReadOnly}})
	body := getWith(handler, "/api/v1/api-tokens", "reader-token").Body.String()
	if !containsAll(body, `"notAccepted":1`, "tokens.json") || strings.Contains(body, oldFormatToken) {
		t.Errorf("api-tokens = %s", body)
	}
}

func getWith(handler http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func TestTokenFileChangesApplyWithoutARestart(t *testing.T) {
	path := oldFormatFile(t)
	var logs bytes.Buffer
	server := &Server{cfg: ServerConfig{TokenFile: path}, logger: slog.New(slog.NewTextHandler(&logs, nil))}
	if _, err := server.ReloadTokensFromFile(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.tokenFileLoop(ctx, 5*time.Millisecond) }()
	accepts := func(token string) bool { _, ok := server.tokens.Lookup(token); return ok }
	edit := func(change func(*tokenstore.File) error) {
		t.Helper()
		if err := tokenstore.EditFile(path, change); err != nil {
			t.Fatal(err)
		}
	}

	entry, err := tokenstore.NewEntry("lab", oldFormatToken, "read-write")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond) // the loop has seen the file as it is
	edit(func(f *tokenstore.File) error { return f.Add(entry) })
	eventually(t, "the converted token signs in", func() bool { return accepts(oldFormatToken) })
	if server.oldTokens.Load() != 0 {
		t.Error("Settings still asks to convert the file")
	}

	if err = os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if !accepts(oldFormatToken) {
		t.Error("a damaged file took away the tokens in use")
	}
	if err = os.WriteFile(path, []byte(`{"tokens":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a removed token stops working", func() bool { return !accepts(oldFormatToken) })

	cancel()
	if err = <-done; err != nil {
		t.Error(err)
	}
	if !strings.Contains(logs.String(), "auth.token_file.refused") || strings.Contains(logs.String(), oldFormatToken) {
		t.Errorf("logs = %s", logs.String())
	}
}

func eventually(t *testing.T, what string, ready func() bool) {
	t.Helper()
	for range 1000 {
		if ready() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting: %s", what)
}
