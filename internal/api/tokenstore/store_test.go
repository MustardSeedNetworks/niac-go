package tokenstore

import (
	"net/http"
	"strconv"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// TestTokenStore_LookupAndReplace exercises both the lock-free read
// path and the serialised Replace path, with concurrent readers
// running across a Replace. The test passes if (a) every lookup either
// returns the old scope, the new scope, or false (no torn reads) and
// (b) after Replace settles, the old token is gone and the new one
// resolves to its declared scope.
// TestTokenStore_InitialLookups covers the lock-free read path with a
// static token set — both hits and misses.
func TestTokenStore_InitialLookups(t *testing.T) {
	store := NewTokenStore([]ScopedToken{
		{Value: "old-ro", Scope: ScopeReadOnly},
		{Value: "old-rw", Scope: ScopeReadWrite},
	})
	if _, ok := store.Lookup("old-ro"); !ok {
		t.Fatalf("old-ro not in initial store")
	}
	if _, ok := store.Lookup("old-rw"); !ok {
		t.Fatalf("old-rw not in initial store")
	}
	if _, ok := store.Lookup("never-set"); ok {
		t.Fatalf("never-set unexpectedly present")
	}
}

// readerLoop hammers Lookup on three keys and reports any torn read
// (a lookup that returns ok=true but with an inconsistent scope).
// Extracted from the main test body so gocognit can see the inner
// goroutine as a single thunk rather than nested control flow.
func readerLoop(t *testing.T, store *TokenStore, iterations int) {
	t.Helper()
	for range iterations {
		if scope, ok := store.Lookup("old-ro"); ok && scope != ScopeReadOnly {
			t.Errorf("old-ro lookup returned wrong scope: %v", scope)
		}
		if scope, ok := store.Lookup("old-rw"); ok && scope != ScopeReadWrite {
			t.Errorf("old-rw lookup returned wrong scope: %v", scope)
		}
		if scope, ok := store.Lookup("new-rw"); ok && scope != ScopeReadWrite {
			t.Errorf("new-rw lookup returned wrong scope: %v", scope)
		}
	}
}

// TestTokenStore_LookupAndReplace exercises both the lock-free read
// path and the serialised Replace path, with concurrent readers
// running across a Replace. The test passes if (a) every lookup either
// returns the old scope, the new scope, or false (no torn reads) and
// (b) after Replace settles, the old token is gone and the new one
// resolves to its declared scope.
func TestTokenStore_LookupAndReplace(t *testing.T) {
	store := NewTokenStore([]ScopedToken{
		{Value: "old-ro", Scope: ScopeReadOnly},
		{Value: "old-rw", Scope: ScopeReadWrite},
	})

	const readers = 16
	const iterations = 1000

	var wg sync.WaitGroup
	wg.Add(readers + 1)

	// Writer: half-way through, swap the entire token set.
	go func() {
		defer wg.Done()
		store.Replace([]ScopedToken{
			{Value: "new-rw", Scope: ScopeReadWrite},
		})
	}()

	for range readers {
		go func() {
			defer wg.Done()
			readerLoop(t, store, iterations)
		}()
	}

	wg.Wait()

	// Post-Replace: old tokens must be gone, new token must be present.
	if _, ok := store.Lookup("old-ro"); ok {
		t.Errorf("old-ro still present after Replace")
	}
	if _, ok := store.Lookup("old-rw"); ok {
		t.Errorf("old-rw still present after Replace")
	}
	scope, ok := store.Lookup("new-rw")
	if !ok {
		t.Fatalf("new-rw missing after Replace")
	}
	if scope != ScopeReadWrite {
		t.Errorf("new-rw scope = %v, want ScopeReadWrite", scope)
	}
	if got := store.Len(); got != 1 {
		t.Errorf("store size after Replace = %d, want 1", got)
	}
	ro, rw, admin := store.ScopeCounts()
	if ro != 0 || rw != 1 || admin != 0 {
		t.Errorf("ScopeCounts after Replace = (ro=%d, rw=%d, admin=%d), want (0, 1, 0)", ro, rw, admin)
	}
}

// TestTokenStore_EmptyStore covers the unauth-default path. An empty
// store must report Len() == 0 and refuse any Lookup, so the auth
// middleware short-circuits to the unauthed branch only when the store
// is truly empty.
func TestTokenStore_EmptyStore(t *testing.T) {
	store := NewTokenStore(nil)
	if store.Len() != 0 {
		t.Errorf("empty store: Len = %d, want 0", store.Len())
	}
	if _, ok := store.Lookup("anything"); ok {
		t.Errorf("empty store accepted lookup")
	}
}

// TestRequiredScopeForMethod covers the HTTP-method-to-scope mapping
// so a future change to the safety table is caught by CI before it
// reaches the middleware.
func TestRequiredScopeForMethod(t *testing.T) {
	cases := []struct {
		method string
		want   TokenScope
	}{
		{http.MethodGet, ScopeReadOnly},
		{http.MethodHead, ScopeReadOnly},
		{http.MethodOptions, ScopeReadOnly},
		{"TRACE", ScopeReadOnly},
		{http.MethodPost, ScopeReadWrite},
		{http.MethodPut, ScopeReadWrite},
		{http.MethodPatch, ScopeReadWrite},
		{http.MethodDelete, ScopeReadWrite},
		{"CONNECT", ScopeReadWrite},           // unknown -> fail closed
		{"PROPFIND", ScopeReadWrite},          // WebDAV: unknown -> fail closed
		{"" + "lowercaseget", ScopeReadWrite}, // genuinely unknown
	}
	for _, c := range cases {
		t.Run(c.method+"_"+strconv.Itoa(int(c.want)), func(t *testing.T) {
			if got := RequiredScopeForMethod(c.method); got != c.want {
				t.Errorf("RequiredScopeForMethod(%q) = %v, want %v", c.method, got, c.want)
			}
		})
	}
}

// Every scope of the file must reach the store as itself, and a digest must not
// work as a token.
func TestFromFile(t *testing.T) {
	t.Parallel()
	const old = "old-format-token-0123456789-0123456789"
	file := tokenfile.File{Tokens: []tokenfile.Entry{{Value: old, Scope: "admin"}}}
	want := map[string]TokenScope{}
	for _, scope := range []TokenScope{ScopeReadOnly, ScopeReadWrite, ScopeAdmin} {
		token := tokenfile.NewToken()
		entry, err := tokenfile.NewEntry(scope.String(), token, scope.String())
		if err == nil {
			err = file.Add(entry)
		}
		if err != nil {
			t.Fatal(err)
		}
		want[token] = scope
	}
	tokens, notAccepted := FromFile(file)
	if notAccepted != 1 {
		t.Errorf("not accepted = %d, want 1", notAccepted)
	}
	store := NewTokenStore(tokens)
	for token, scope := range want {
		if got, ok := store.Lookup(token); !ok || got != scope {
			t.Errorf("Lookup = %v, %v; want %v", got, ok, scope)
		}
	}
	for _, refused := range []string{old, file.Tokens[0].SHA256, file.Tokens[1].SHA256, ""} {
		if _, ok := store.Lookup(refused); ok {
			t.Errorf("%q signs in", refused)
		}
	}
}
