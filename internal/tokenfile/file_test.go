// SPDX-License-Identifier: BUSL-1.1

package tokenfile_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

const (
	keptToken    = "kept-token-0123456789-0123456789"
	removedToken = "removed-token-0123456789-0123456789"
)

func mustEntry(t *testing.T, name, token, scope string) tokenfile.Entry {
	t.Helper()
	entry, err := tokenfile.NewEntry(name, token, scope)
	if err != nil {
		t.Fatal(err)
	}

	return entry
}

func mustEncode(t *testing.T, entries ...tokenfile.Entry) []byte {
	t.Helper()
	raw, err := (&tokenfile.File{Tokens: entries}).Encode()
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

func TestParseFileRefuses(t *testing.T) {
	sum := sha256.Sum256([]byte(keptToken))
	digest := hex.EncodeToString(sum[:])
	for name, tt := range map[string]struct {
		body string
		want error
	}{
		"no name":        {`{"sha256":"` + digest + `","scope":"admin"}`, tokenfile.ErrTokenName},
		"a path as name": {`{"name":"../x","sha256":"` + digest + `","scope":"admin"}`, tokenfile.ErrTokenName},
		"a short digest": {`{"name":"a","sha256":"abcd","scope":"admin"}`, tokenfile.ErrTokenDigest},
		"no digest":      {`{"name":"a","scope":"admin"}`, tokenfile.ErrTokenDigest},
		"no scope":       {`{"name":"a","sha256":"` + digest + `"}`, tokenfile.ErrScope},
		"unknown scope":  {`{"name":"a","sha256":"` + digest + `","scope":"root"}`, tokenfile.ErrScope},
		"old, bad scope": {`{"value":"x","scope":"superuser"}`, tokenfile.ErrScope},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := tokenfile.ParseFile([]byte(`{"tokens":[` + tt.body + `]}`)); !errors.Is(err, tt.want) {
				t.Errorf("ParseFile = %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := tokenfile.ParseFile([]byte("{")); err == nil {
		t.Error("a damaged file was accepted")
	}
}

func TestAcceptedLeavesOutTheEarlierFormat(t *testing.T) {
	raw := mustEncode(t, mustEntry(t, "kept", keptToken, "RO"), tokenfile.Entry{Value: removedToken, Scope: "admin"})
	if strings.Contains(string(raw), keptToken) {
		t.Fatalf("the file holds the token itself: %s", raw)
	}
	file, err := tokenfile.ParseFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	tokens, old := file.Accepted()
	want := tokenfile.Token{Digest: sha256.Sum256([]byte(keptToken)), Scope: "read-only"}
	if old != 1 || !slices.Equal(tokens, []tokenfile.Token{want}) {
		t.Errorf("accepted = %+v, %d not; want %+v and 1", tokens, old, want)
	}
}

func TestAddConvertsAnOldEntryInPlace(t *testing.T) {
	file := tokenfile.File{Tokens: []tokenfile.Entry{
		{Value: keptToken, Scope: "read-write"}, {Value: removedToken, Scope: "admin"},
	}}
	if err := file.Add(mustEntry(t, "lab", keptToken, "read-write")); err != nil {
		t.Fatal(err)
	}
	if len(file.Tokens) != 2 || file.Tokens[0].Old() || !file.Tokens[1].Old() {
		t.Errorf("tokens = %+v, want the first converted and the second left", file.Tokens)
	}
	for name, entry := range map[string]tokenfile.Entry{
		"the name again":  mustEntry(t, "lab", "another-token-0123456789-0123456789", "admin"),
		"the token again": mustEntry(t, "other", keptToken, "admin"),
	} {
		if err := file.Add(entry); !errors.Is(err, tokenfile.ErrTokenExists) {
			t.Errorf("%s: Add = %v, want tokenfile.ErrTokenExists", name, err)
		}
	}
	if !file.Revoke("lab") || file.Revoke("lab") || len(file.Tokens) != 1 {
		t.Errorf("after revoking: %+v", file.Tokens)
	}
}

func TestShortTokensAreNotHashed(t *testing.T) {
	_, err := tokenfile.NewEntry("a", strings.Repeat("x", 31), "admin")
	if !errors.Is(err, tokenfile.ErrTokenTooShort) {
		t.Errorf("NewEntry = %v, want tokenfile.ErrTokenTooShort", err)
	}
	if first, second := tokenfile.NewToken(), tokenfile.NewToken(); first == second || len(first) < 40 {
		t.Errorf("tokens %q and %q", first, second)
	}
}

// readableByOlderReleases is the check of the releases before digests: each
// entry holds a token itself, and one that does not stops the daemon at start.
func readableByOlderReleases(t *testing.T, raw []byte) bool {
	t.Helper()
	var file struct {
		Tokens []struct{ Value string } `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	for _, entry := range file.Tokens {
		if entry.Value == "" {
			return false
		}
	}

	return true
}

// A rollback to a release from before digests must leave a file it can read,
// without the tokens that were removed or given another scope since.
func TestForRestored(t *testing.T) {
	keptOld := tokenfile.Entry{Value: keptToken, Scope: "admin"}
	removedOld := tokenfile.Entry{Value: removedToken, Scope: "admin"}
	kept := mustEntry(t, "kept", keptToken, "read-only")
	added := mustEntry(t, "added", "added-token-0123456789-0123456789", "admin")
	old := mustEncode(t, keptOld, removedOld)
	for name, tt := range map[string]struct {
		current, restored []byte
		want              []tokenfile.Entry
		lost              []string
		digests           bool
	}{
		"to the earlier format": {
			current: mustEncode(t, kept, added), restored: old,
			want: []tokenfile.Entry{{Value: keptToken, Scope: "read-only"}}, lost: []string{"added"},
		},
		"before converting":    {current: old, restored: old, want: []tokenfile.Entry{keptOld, removedOld}},
		"every token replaced": {current: mustEncode(t, added), restored: old, lost: []string{"added"}},
		"every token removed":  {current: mustEncode(t), restored: old},
		// Nothing here shows that the older release reads digests.
		"no file before":      {current: mustEncode(t, added), lost: []string{"added"}},
		"no tokens before":    {current: mustEncode(t, added), restored: mustEncode(t), lost: []string{"added"}},
		"a damaged file":      {current: mustEncode(t, added), restored: []byte("{"), lost: []string{"added"}},
		"an old one made new": {current: mustEncode(t, keptOld), lost: []string{"a token without a name"}},
		"between newer releases": {
			current: mustEncode(t, added), restored: mustEncode(t, kept, removedOld),
			want: []tokenfile.Entry{added}, digests: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw, lost, err := tokenfile.ForRestored(tt.current, tt.restored)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(lost, tt.lost) {
				t.Errorf("lost = %q, want %q", lost, tt.lost)
			}
			got, err := tokenfile.ParseFile(raw)
			if err != nil || !slices.Equal(got.Tokens, tt.want) {
				t.Errorf("tokens = %+v, %v; want %+v", got.Tokens, err, tt.want)
			}
			if !tt.digests && !readableByOlderReleases(t, raw) {
				t.Errorf("an older release cannot read %s", raw)
			}
		})
	}
	if _, _, err := tokenfile.ForRestored([]byte("{"), old); err == nil {
		t.Error("a damaged current file was accepted")
	}
}

// Narrowing only takes away, also when a hand-written file has a token twice.
func TestNarrow(t *testing.T) {
	admin, viewer := mustEntry(t, "a", keptToken, "admin"), mustEntry(t, "viewer", keptToken, "read-only")
	other := mustEntry(t, "b", removedToken, "admin")
	readOnly, readWrite := admin, admin
	readOnly.Scope, readWrite.Scope = "read-only", "read-write"
	for name, tt := range map[string]struct {
		file, by, want []tokenfile.Entry
		missing        []string
	}{
		"the same":         {file: []tokenfile.Entry{admin, other}, by: []tokenfile.Entry{other, admin}, want: []tokenfile.Entry{admin, other}},
		"a token fewer":    {file: []tokenfile.Entry{admin, other}, by: []tokenfile.Entry{admin}, want: []tokenfile.Entry{admin}},
		"a token more":     {file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{admin, other}, want: []tokenfile.Entry{admin}, missing: []string{"b"}},
		"a narrower scope": {file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{viewer}, want: []tokenfile.Entry{readOnly}},
		"a wider scope":    {file: []tokenfile.Entry{viewer}, by: []tokenfile.Entry{admin}, want: []tokenfile.Entry{viewer}},
		"an old one without a scope": {
			file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{{Value: keptToken}}, want: []tokenfile.Entry{readWrite},
		},
		"twice in the file": {file: []tokenfile.Entry{admin, viewer}, by: []tokenfile.Entry{admin}, want: []tokenfile.Entry{admin, viewer}},
		"twice in the other": {
			file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{viewer, admin}, want: []tokenfile.Entry{readOnly},
		},
	} {
		t.Run(name, func(t *testing.T) {
			raw, missing, err := tokenfile.Narrow(mustEncode(t, tt.file...), mustEncode(t, tt.by...))
			if err != nil {
				t.Fatal(err)
			}
			got, err := tokenfile.ParseFile(raw)
			if err != nil || !slices.Equal(got.Tokens, tt.want) || !slices.Equal(missing, tt.missing) {
				t.Errorf("tokens = %+v, missing %q, %v; want %+v, missing %q",
					got.Tokens, missing, err, tt.want, tt.missing)
			}
		})
	}
	for _, damaged := range [][2]string{{"{", `{"tokens":[]}`}, {`{"tokens":[]}`, "{"}} {
		if _, _, err := tokenfile.Narrow([]byte(damaged[0]), []byte(damaged[1])); err == nil {
			t.Errorf("Narrow(%q, %q) accepted a damaged file", damaged[0], damaged[1])
		}
	}
}
