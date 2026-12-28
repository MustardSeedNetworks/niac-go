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
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

const labToken = "lab-token-0123456789-0123456789"

// An update onto a file with a token this release does not know has to come up, or
// it would be undone every time.
func TestServerStartsBesideAnUnusableToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	good, err := (&tokenfile.File{Tokens: []tokenfile.Entry{labEntry(t)}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	const unknown = "unknown-token-0123456789-0123456789"
	mixed := strings.Replace(string(good), `"tokens": [`, `"tokens": [{"value":"`+unknown+`","scope":"admin"},`, 1)
	if err = os.WriteFile(path, []byte(mixed), 0o600); err != nil {
		t.Fatal(err)
	}
	server := NewServer(ServerConfig{
		DataDir: t.TempDir(), CertDir: t.TempDir(), LibraryRoot: t.TempDir(), TokenFile: path,
	})
	t.Cleanup(server.csrf.Stop)
	if server.tokenFileErr != nil {
		t.Fatalf("Start would refuse: %v", server.tokenFileErr)
	}
	handler := server.apiHandler()
	if code := getWith(handler, "/api/v1/stats", unknown).Code; code != http.StatusUnauthorized {
		t.Errorf("the unusable token = %d, want 401", code)
	}
	if code := getWith(handler, "/api/v1/stats", labToken).Code; code == http.StatusUnauthorized {
		t.Error("the good token beside it does not work")
	}
	server.SetTokens([]tokenstore.ScopedToken{{Value: "admin-token", Scope: tokenstore.ScopeAdmin}})
	body := getWith(handler, "/api/v1/api-tokens", "admin-token").Body.String()
	if !containsAll(body, "entry 1 (sha256 must be 64", "tokens.json") || strings.Contains(body, unknown) {
		t.Errorf("api-tokens = %s", body)
	}
}

// A file from before it had a number, or of a later version, must not keep an update
// from coming up. It accepts nobody, stays as it is, and works again once it is mended.
func TestServerStartsBesideATokenFileItCannotUse(t *testing.T) {
	good, err := (&tokenfile.File{Tokens: []tokenfile.Entry{labEntry(t)}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"no number":       strings.Replace(string(good), `"format": 1,`, "", 1),
		"a later version": strings.Replace(string(good), `"format": 1,`, `"format": 2,`, 1),
		"damaged":         "{",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokens.json")
			editTokens(t, path, func(*tokenfile.File) error { return nil })
			putTokenFile(t, path, content)
			server := NewServer(ServerConfig{
				DataDir:     t.TempDir(),
				CertDir:     t.TempDir(),
				LibraryRoot: t.TempDir(),
				TokenFile:   path,
				Token:       "other-token",
			})
			t.Cleanup(server.csrf.Stop)
			if server.tokenFileErr != nil {
				t.Fatalf("Start would refuse: %v", server.tokenFileErr)
			}
			handler := server.apiHandler()
			codes := []int{
				getWith(handler, "/api/v1/stats", labToken).Code, getWith(handler, "/api/v1/stats", "other-token").Code,
			}
			if want := []int{http.StatusUnauthorized, http.StatusUnauthorized}; !slices.Equal(codes, want) {
				t.Errorf("the tokens = %v, want %v", codes, want)
			}
			if !containsAll(server.tokenFile.problem, path, "move the file", "niac token create") {
				t.Errorf("Settings says %q", server.tokenFile.problem)
			}
			server.checkTokenFile()
			server.checkTokenFile()
			if held, readErr := os.ReadFile(path); readErr != nil || string(held) != content {
				t.Errorf("the file is now %q, %v", held, readErr)
			}
			putTokenFile(t, path, string(good))
			server.checkTokenFile()
			if code := getWith(handler, "/api/v1/stats", labToken).Code; code == http.StatusUnauthorized {
				t.Error("the token does not work in the mended file")
			}
		})
	}
}

func putTokenFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// While one read waits for the disk, Settings still answers, and what that read gives
// does not replace what a later one found.
func TestASlowTokenFileHoldsNobodyUp(t *testing.T) {
	older := tokenfile.File{Tokens: []tokenfile.Entry{labEntry(t)}, Version: [32]byte{1}}
	newer := tokenfile.File{Version: [32]byte{2}}
	reading, disk := make(chan struct{}), make(chan struct{})
	reads := 0
	server := NewServer(ServerConfig{DataDir: t.TempDir(), CertDir: t.TempDir(), LibraryRoot: t.TempDir()})
	t.Cleanup(server.csrf.Stop)
	server.cfg.TokenFile = "tokens.json"
	server.tokenFile.read = func(string) (tokenfile.File, error) {
		if reads++; reads > 1 {
			return newer, nil
		}
		close(reading)
		<-disk
		return older, nil
	}
	var checks sync.WaitGroup
	checks.Go(server.checkTokenFile)
	<-reading
	checks.Go(func() {
		if _, err := server.ReloadTokensFromFile(); err != nil {
			t.Error(err)
		}
	})

	answered := make(chan struct{})
	go func() {
		defer close(answered)
		server.handleAPITokens(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/api-tokens", nil))
	}()
	select {
	case <-answered:
	case <-time.After(5 * time.Second):
		t.Error("Settings waits for the disk")
	}
	close(disk)
	checks.Wait()
	if server.tokenFile.version != newer.Version {
		t.Errorf("content %v is in use, want the newer one", server.tokenFile.version)
	}
}

// Only an administrator is told why the token file does not load.
func TestTokenFileProblemIsForAdministrators(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	editTokens(t, path, func(f *tokenfile.File) error { return f.Add(labEntry(t)) })
	server := NewServer(ServerConfig{
		DataDir: t.TempDir(), CertDir: t.TempDir(), LibraryRoot: t.TempDir(), TokenFile: path,
	})
	t.Cleanup(server.csrf.Stop)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := server.ReloadTokensFromFile(); err == nil {
		t.Fatal("a missing token file loaded")
	}
	handler := server.apiHandler()
	if code := getWith(handler, "/api/v1/stats", labToken).Code; code != http.StatusUnauthorized {
		t.Errorf("a token of the missing file = %d, want 401", code)
	}
	server.SetTokens([]tokenstore.ScopedToken{
		{Value: "writer-token", Scope: tokenstore.ScopeReadWrite}, {Value: "admin-token", Scope: tokenstore.ScopeAdmin},
	})
	if code := getWith(handler, "/api/v1/api-tokens", "writer-token").Code; code != http.StatusForbidden {
		t.Errorf("a read-write token reads the problem: %d, want 403", code)
	}
	body := getWith(handler, "/api/v1/api-tokens", "admin-token").Body.String()
	if !containsAll(body, `"problem":`, "tokens.json") {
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

// watchedServer is a server that has loaded the token file at path and checks it
// every few milliseconds until the test ends.
func watchedServer(t *testing.T, path string, logs *syncBuffer) *Server {
	t.Helper()
	server := &Server{cfg: ServerConfig{TokenFile: path}, logger: slog.New(slog.NewTextHandler(logs, nil))}
	if _, err := server.ReloadTokensFromFile(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- server.tokenFileLoop(ctx, 5*time.Millisecond) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	return server
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (s *Server) tokenFileProblem() string {
	s.tokenFile.mu.Lock()
	defer s.tokenFile.mu.Unlock()
	return s.tokenFile.problem
}

func editTokens(t *testing.T, path string, change func(*tokenfile.File) error) {
	t.Helper()
	if err := tokenfile.EditFile(path, change); err != nil {
		t.Fatal(err)
	}
}

func labEntry(t *testing.T) tokenfile.Entry {
	t.Helper()
	entry, err := tokenfile.NewEntry("lab", labToken, "read-write")
	if err != nil {
		t.Fatal(err)
	}

	return entry
}

// restoreTokenFile puts a good file with the lab token at path, however it was
// spoiled.
func restoreTokenFile(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	editTokens(t, path, func(f *tokenfile.File) error { return f.Add(labEntry(t)) })
}

// A file that is deleted, damaged or open to others while the server runs stops
// working, and works again once it loads.
func TestTokenFileChangesApplyWithoutARestart(t *testing.T) {
	for name, spoil := range map[string]func(path string) error{
		"deleted":        os.Remove,
		"damaged":        func(path string) error { return os.WriteFile(path, []byte("{"), 0o600) },
		"open to others": func(path string) error { return os.Chmod(path, 0o644) },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokens.json")
			editTokens(t, path, func(*tokenfile.File) error { return nil })
			var logs syncBuffer
			server := watchedServer(t, path, &logs)
			accepts := func() bool { _, ok := server.tokens.Lookup(labToken); return ok }

			editTokens(t, path, func(f *tokenfile.File) error { return f.Add(labEntry(t)) })
			eventually(t, "the added token signs in", accepts)

			if err := spoil(path); err != nil {
				t.Fatal(err)
			}
			eventually(t, "the token stops working", func() bool { return !accepts() })
			if server.tokenFileProblem() == "" {
				t.Error("Settings does not say why")
			}

			restoreTokenFile(t, path)
			eventually(t, "the token works again", accepts)
			if problem := server.tokenFileProblem(); problem != "" {
				t.Errorf("Settings still says %q", problem)
			}
			editTokens(t, path, func(f *tokenfile.File) error { f.Revoke("lab"); return nil })
			eventually(t, "the revoked token stops working", func() bool { return !accepts() })

			got := logs.String()
			if !strings.Contains(got, "auth.token_file.refused") || strings.Contains(got, labToken) {
				t.Errorf("logs = %s", got)
			}
		})
	}
}

// Replacing the file, however often, is never taken for deleting it, and
// neither is one check that finds it missing.
func TestReplacingTheTokenFileKeepsItsTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	editTokens(t, path, func(f *tokenfile.File) error { return f.Add(labEntry(t)) })
	var logs syncBuffer
	server := watchedServer(t, path, &logs)
	for i := range 100 {
		editTokens(t, path, func(f *tokenfile.File) error {
			entry, err := tokenfile.NewEntry("t"+strconv.Itoa(i), tokenfile.NewToken(), "read-only")
			if err != nil {
				return err
			}
			return f.Add(entry)
		})
		if _, ok := server.tokens.Lookup(labToken); !ok {
			t.Fatalf("the token stopped working at edit %d: %s", i, logs.String())
		}
	}

	still := &Server{cfg: ServerConfig{TokenFile: path}, logger: slog.New(slog.DiscardHandler)}
	if _, err := still.ReloadTokensFromFile(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	still.checkTokenFile()
	if _, ok := still.tokens.Lookup(labToken); !ok {
		t.Error("one check that missed the file revoked its tokens")
	}
	still.checkTokenFile()
	if _, ok := still.tokens.Lookup(labToken); ok {
		t.Error("the tokens of a file that is gone still work")
	}
}

// A change with the size and time of the file before it, or made before the
// loop starts, still counts.
func TestTokenFileChangeIsSeenByItsContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	editTokens(t, path, func(f *tokenfile.File) error { return f.Add(labEntry(t)) })
	server := &Server{cfg: ServerConfig{TokenFile: path}, logger: slog.New(slog.DiscardHandler)}
	if _, err := server.ReloadTokensFromFile(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	editTokens(t, path, func(f *tokenfile.File) error { f.Tokens[0].Scope = "read-only "; return nil })
	if err = os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if after, statErr := os.Stat(path); statErr != nil || after.Size() != info.Size() {
		t.Fatalf("the test's edit changed the size: %v", statErr)
	}
	server.checkTokenFile()
	if scope, ok := server.tokens.Lookup(labToken); !ok || scope != tokenstore.ScopeReadOnly {
		t.Errorf("scope = %v, %v; want the new one", scope, ok)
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
