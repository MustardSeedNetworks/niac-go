// SPDX-License-Identifier: BUSL-1.1

package tokenfile_test

import (
	"crypto/sha256"
	"encoding/hex"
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
		"no name":          {`{"sha256":"` + digest + `","scope":"admin"}`, tokenfile.ErrTokenName},
		"a path as name":   {`{"name":"../x","sha256":"` + digest + `","scope":"admin"}`, tokenfile.ErrTokenName},
		"a short digest":   {`{"name":"a","sha256":"abcd","scope":"admin"}`, tokenfile.ErrTokenDigest},
		"no digest":        {`{"name":"a","scope":"admin"}`, tokenfile.ErrTokenDigest},
		"no scope":         {`{"name":"a","sha256":"` + digest + `"}`, tokenfile.ErrScope},
		"unknown scope":    {`{"name":"a","sha256":"` + digest + `","scope":"root"}`, tokenfile.ErrScope},
		"the token itself": {`{"value":"` + keptToken + `","scope":"admin"}`, tokenfile.ErrTokenName},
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

func TestAcceptedReadsWhatEncodeWrote(t *testing.T) {
	raw := mustEncode(t, mustEntry(t, "kept", keptToken, "RO"))
	if strings.Contains(string(raw), keptToken) {
		t.Fatalf("the file holds the token itself: %s", raw)
	}
	file, err := tokenfile.ParseFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := tokenfile.Token{Digest: sha256.Sum256([]byte(keptToken)), Scope: "read-only"}
	if tokens := file.Accepted(); !slices.Equal(tokens, []tokenfile.Token{want}) {
		t.Errorf("accepted = %+v, want %+v", tokens, want)
	}
}

func TestAddAndRevoke(t *testing.T) {
	var file tokenfile.File
	if err := file.Add(mustEntry(t, "lab", keptToken, "read-write")); err != nil {
		t.Fatal(err)
	}
	if err := file.Add(mustEntry(t, "lab", removedToken, "admin")); !errors.Is(err, tokenfile.ErrTokenExists) {
		t.Errorf("the name again: Add = %v, want ErrTokenExists", err)
	}
	if !file.Revoke("lab") || file.Revoke("lab") || len(file.Tokens) != 0 {
		t.Errorf("after revoking: %+v", file.Tokens)
	}
}

func TestNewTokensAreLongAndDiffer(t *testing.T) {
	if first, second := tokenfile.NewToken(), tokenfile.NewToken(); first == second || len(first) < 40 {
		t.Errorf("tokens %q and %q", first, second)
	}
}

// Narrowing only takes away, also when a hand-written file has a token twice.
func TestNarrow(t *testing.T) {
	admin, viewer := mustEntry(t, "a", keptToken, "admin"), mustEntry(t, "viewer", keptToken, "read-only")
	other := mustEntry(t, "b", removedToken, "admin")
	readOnly := admin
	readOnly.Scope = "read-only"
	for name, tt := range map[string]struct {
		file, by, want []tokenfile.Entry
		missing        []string
	}{
		"the same":          {file: []tokenfile.Entry{admin, other}, by: []tokenfile.Entry{other, admin}, want: []tokenfile.Entry{admin, other}},
		"a token fewer":     {file: []tokenfile.Entry{admin, other}, by: []tokenfile.Entry{admin}, want: []tokenfile.Entry{admin}},
		"a token more":      {file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{admin, other}, want: []tokenfile.Entry{admin}, missing: []string{"b"}},
		"a narrower scope":  {file: []tokenfile.Entry{admin}, by: []tokenfile.Entry{viewer}, want: []tokenfile.Entry{readOnly}},
		"a wider scope":     {file: []tokenfile.Entry{viewer}, by: []tokenfile.Entry{admin}, want: []tokenfile.Entry{viewer}},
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
