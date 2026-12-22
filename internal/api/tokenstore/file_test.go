// SPDX-License-Identifier: BUSL-1.1

package tokenstore

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	keptToken    = "kept-token-0123456789"
	removedToken = "removed-token-0123456789"
)

func mustEntry(t *testing.T, name, token, scope string) Entry {
	t.Helper()
	entry, err := NewEntry(name, token, scope)
	if err != nil {
		t.Fatal(err)
	}

	return entry
}

func mustEncode(t *testing.T, entries ...Entry) []byte {
	t.Helper()
	raw, err := (&File{Tokens: entries}).Encode()
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func TestParseFileRefuses(t *testing.T) {
	digest := hash(keptToken)
	for name, tt := range map[string]struct {
		body string
		want error
	}{
		"no name":        {`{"sha256":"` + digest + `","scope":"admin"}`, ErrTokenName},
		"a path as name": {`{"name":"../x","sha256":"` + digest + `","scope":"admin"}`, ErrTokenName},
		"a short digest": {`{"name":"a","sha256":"abcd","scope":"admin"}`, errTokenDigest},
		"no digest":      {`{"name":"a","scope":"admin"}`, errTokenDigest},
		"no scope":       {`{"name":"a","sha256":"` + digest + `"}`, ErrInvalidTokenScope},
		"unknown scope":  {`{"name":"a","sha256":"` + digest + `","scope":"root"}`, ErrInvalidTokenScope},
		"old, bad scope": {`{"value":"x","scope":"superuser"}`, ErrInvalidTokenScope},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseFile([]byte(`{"tokens":[` + tt.body + `]}`)); !errors.Is(err, tt.want) {
				t.Errorf("ParseFile = %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := ParseFile([]byte("{")); err == nil {
		t.Error("a damaged file was accepted")
	}
}

func TestAcceptedTokensAuthenticateAndOldOnesDoNot(t *testing.T) {
	raw := mustEncode(t, mustEntry(t, "kept", keptToken, "read-only"), Entry{Value: removedToken, Scope: "admin"})
	if strings.Contains(string(raw), keptToken) {
		t.Fatalf("the file holds the token itself: %s", raw)
	}
	file, err := ParseFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	tokens, old := file.Accepted()
	if old != 1 {
		t.Errorf("entries not accepted = %d, want 1", old)
	}
	store := NewTokenStore(tokens)
	if scope, ok := store.Lookup(keptToken); !ok || scope != ScopeReadOnly {
		t.Errorf("Lookup(kept) = %v, %v", scope, ok)
	}
	for _, refused := range []string{removedToken, hash(keptToken), hash(removedToken), ""} {
		if _, ok := store.Lookup(refused); ok {
			t.Errorf("%q signs in", refused)
		}
	}
}

func TestAddConvertsAnOldEntryInPlace(t *testing.T) {
	file := File{Tokens: []Entry{{Value: keptToken, Scope: "read-write"}, {Value: removedToken, Scope: "admin"}}}
	if err := file.Add(mustEntry(t, "lab", keptToken, "read-write")); err != nil {
		t.Fatal(err)
	}
	if len(file.Tokens) != 2 || file.Tokens[0].Old() || !file.Tokens[1].Old() {
		t.Errorf("tokens = %+v, want the first converted and the second left", file.Tokens)
	}
	for name, entry := range map[string]Entry{
		"the name again":  mustEntry(t, "lab", "another-token-0123456789", "admin"),
		"the token again": mustEntry(t, "other", keptToken, "admin"),
	} {
		if err := file.Add(entry); !errors.Is(err, ErrTokenExists) {
			t.Errorf("%s: Add = %v, want ErrTokenExists", name, err)
		}
	}
	if !file.Revoke("lab") || file.Revoke("lab") || len(file.Tokens) != 1 {
		t.Errorf("after revoking: %+v", file.Tokens)
	}
}

func TestShortTokensAreNotHashed(t *testing.T) {
	if _, err := NewEntry("a", "short", "admin"); !errors.Is(err, ErrTokenTooShort) {
		t.Errorf("NewEntry = %v, want ErrTokenTooShort", err)
	}
	if first, second := NewToken(), NewToken(); first == second || len(first) < 40 {
		t.Errorf("tokens %q and %q", first, second)
	}
}

// A rollback to a release from before digests must leave a file it can read,
// without the tokens that were removed or given another scope since.
func TestForRestored(t *testing.T) {
	old := mustEncode(t, Entry{Value: keptToken, Scope: "admin"}, Entry{Value: removedToken, Scope: "admin"})
	converted := mustEncode(t, mustEntry(t, "kept", keptToken, "read-only"))
	added := mustEncode(t, mustEntry(t, "added", "added-token-0123456789", "admin"))
	for name, tt := range map[string]struct {
		current, restored []byte
		want              []Entry
	}{
		"to the earlier format":  {converted, old, []Entry{{Value: keptToken, Scope: "read-only"}}},
		"before converting":      {old, old, []Entry{{Value: keptToken, Scope: "admin"}, {Value: removedToken, Scope: "admin"}}},
		"every token replaced":   {added, old, []Entry{}},
		"between newer releases": {added, converted, []Entry{mustEntry(t, "added", "added-token-0123456789", "admin")}},
		"over a damaged file":    {added, []byte("{"), []Entry{mustEntry(t, "added", "added-token-0123456789", "admin")}},
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := ForRestored(tt.current, tt.restored)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ParseFile(raw)
			if err != nil || !slices.Equal(got.Tokens, tt.want) {
				t.Errorf("tokens = %+v, %v; want %+v", got.Tokens, err, tt.want)
			}
		})
	}
}
