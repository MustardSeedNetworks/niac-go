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

// An entry that is none NIAC knows does not keep the others, or the daemon, from
// working. Changing the file drops it.
func TestParseFileSetsAsideWhatItCannotUse(t *testing.T) {
	pasted := tokenfile.NewToken()
	sum := sha256.Sum256([]byte(keptToken))
	digest := hex.EncodeToString(sum[:])
	good := `{"name":"good","sha256":"` + digest + `","scope":"admin"}`
	for name, tt := range map[string]struct {
		entry string
		want  string
	}{
		"no name":        {`{"sha256":"` + digest + `","scope":"admin"}`, "entry 1 (a token name"},
		"a path as name": {`{"name":"../x","sha256":"` + digest + `","scope":"admin"}`, `entry 1, "../x" (a token name`},
		"a short digest": {`{"name":"a","sha256":"abcd","scope":"admin"}`, `entry 1, "a" (sha256 must be`},
		"no scope":       {`{"name":"a","sha256":"` + digest + `"}`, `entry 1, "a" (a token's scope is`},
		"unknown scope":  {`{"name":"a","sha256":"` + digest + `","scope":"root"}`, `entry 1, "a" (a token's scope is`},
		"a token as name": {
			`{"name":"` + pasted + `","sha256":"` + digest + `","scope":"x"}`, "entry 1, with a token as its name (a token's scope",
		},
		"a token as scope": {`{"name":"a","sha256":"` + digest + `","scope":"` + pasted + `"}`, `entry 1, "a" (a token's scope`},
		"a long name":      {`{"name":"` + removedToken + `","sha256":"x","scope":"admin"}`, `entry 1, "` + removedToken[:8] + `..." (sha256`},
		"a number as name": {`{"name":7,"sha256":"` + digest + `","scope":"admin"}`, "entry 1 (a token entry is an object"},
		"a list as scope":  {`{"name":"a","sha256":"` + digest + `","scope":["admin"]}`, `entry 1, "a" (a token entry is an object`},
		"no digest":        {`{"name":"a","scope":"admin"}`, `entry 1, "a" (sha256`},
		"text":             {`"` + pasted + `"`, "entry 1 (a token entry is an object"},
		"null":             {`null`, "entry 1 (sha256"},
		"the token itself": {`{"value":"` + removedToken + `","scope":"admin"}`, "entry 1 (an entry with the token itself is the format from before 0.160.0"},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := tokenfile.ParseFile([]byte(`{"tokens":[` + tt.entry + `,` + good + `]}`))
			if err != nil {
				t.Fatal(err)
			}
			if len(file.Tokens) != 1 || file.Tokens[0].Name != "good" || len(file.Accepted()) != 1 {
				t.Errorf("tokens = %+v, want only the good one", file.Tokens)
			}
			if len(file.Unusable) != 1 || !strings.HasPrefix(file.Unusable[0].String(), tt.want) ||
				strings.Contains(file.Unusable[0].String(), removedToken) ||
				strings.Contains(file.Unusable[0].String(), pasted) {
				t.Errorf("unusable = %v, want %s", file.Unusable, tt.want)
			}
			raw, err := file.Encode()
			if err != nil || strings.Contains(string(raw), removedToken) || strings.Count(string(raw), "sha256") != 1 {
				t.Errorf("written back as %s, %v", raw, err)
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
	upper := strings.Replace(string(mustEncode(t, admin)), admin.SHA256, strings.ToUpper(admin.SHA256), 1)
	if raw, missing, err := tokenfile.Narrow([]byte(upper), mustEncode(t, admin)); err != nil || len(missing) != 0 ||
		string(raw) != string(mustEncode(t, admin)) {
		t.Errorf("a digest in upper case: %s, missing %q, %v", raw, missing, err)
	}
	const list = `"tokens": [`
	unknown := strings.Replace(string(mustEncode(t, admin)), list, list+`{"value":"x","scope":"admin"},`, 1)
	if _, missing, err := tokenfile.Narrow([]byte(unknown), mustEncode(t, admin)); err != nil || len(missing) != 1 {
		t.Errorf("an unusable entry left out: missing %q, %v; want it named", missing, err)
	}
	for _, damaged := range [][2]string{{"{", `{"tokens":[]}`}, {`{"tokens":[]}`, "{"}} {
		if _, _, err := tokenfile.Narrow([]byte(damaged[0]), []byte(damaged[1])); err == nil {
			t.Errorf("Narrow(%q, %q) accepted a damaged file", damaged[0], damaged[1])
		}
	}
}
