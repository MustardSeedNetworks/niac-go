// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

func runToken(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	addTokenCommand(root)
	var out bytes.Buffer
	root.SetArgs(append([]string{"token"}, args...))
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	err := root.Execute()

	return out.String(), err
}

func TestTokenCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	run := func(args ...string) string {
		t.Helper()
		out, err := runToken(t, append(args, "--token-file", path)...)
		if err != nil {
			t.Fatalf("niac token %v: %v", args, err)
		}
		return out
	}

	run("create", "--name", "lab", "--scope", "read-write")
	created := strings.TrimSpace(run("create", "--name", "dashboard", "--scope", "read-only"))

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), created) {
		t.Errorf("the file holds a token itself: %s", raw)
	}
	file, err := tokenfile.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store := tokenstore.NewTokenStore(tokenstore.FromFile(file))
	if scope, ok := store.Lookup(created); !ok || scope != tokenstore.ScopeReadOnly {
		t.Errorf("the new token: %v %v", scope, ok)
	}

	run("revoke", "--name", "lab")
	if out := run("list"); strings.Contains(out, "lab") || !strings.Contains(out, "dashboard") {
		t.Errorf("list after revoking:\n%s", out)
	}
	for name, args := range map[string][]string{
		"revoke an unknown name": {"revoke", "--name", "lab", "--token-file", path},
		"a name taken":           {"create", "--name", "dashboard", "--scope", "admin", "--token-file", path},
		"an unknown scope":       {"create", "--name", "x", "--scope", "root", "--token-file", path},
	} {
		if out, runErr := runToken(t, args...); runErr == nil {
			t.Errorf("%s was accepted: %s", name, out)
		}
	}
}

func TestTokenCommandsFindTheDaemonsFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(root, "library"))
	t.Setenv("NIAC_API_TOKEN_FILE", "")
	if _, err := tokenFilePath(""); err == nil {
		t.Error("a file was found where none is configured")
	}
	record := filepath.Join(root, "api-token-file.json")
	if err := os.WriteFile(record, []byte(`{"path":"tokens.json"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := tokenFilePath(""); err != nil || got != filepath.Join(root, "tokens.json") {
		t.Errorf("tokenFilePath = %q, %v", got, err)
	}
	// The service account can write the record; it must not send root elsewhere.
	for _, path := range []string{"sub/tokens.json", "../tokens.json", "/etc/passwd"} {
		if err := os.WriteFile(record, []byte(`{"path":"`+path+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := tokenFilePath(""); err == nil {
			t.Errorf("record %s was followed to %s", path, got)
		}
	}
}

// An entry NIAC cannot use may only have a typo: a command leaves it for the
// operator to correct, unless it is about that name.
func TestTokenCommandsKeepWhatTheyWereNotAskedAbout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	entry := func(name string) tokenfile.Entry {
		entry, err := tokenfile.NewEntry(name, tokenfile.NewToken(), "read-only")
		if err != nil {
			t.Fatal(err)
		}
		entry.Scope = "raed-only"
		return entry
	}
	typo := entry("typo")
	raw, err := (&tokenfile.File{Tokens: []tokenfile.Entry{entry("again"), typo, entry("gone")}}).Encode()
	if err == nil {
		err = os.WriteFile(path, raw, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"create", "--name", "lab", "--scope", "admin"},
		{"create", "--name", "again", "--scope", "admin"},
		{"revoke", "--name", "gone"},
	} {
		if _, err = runToken(t, append(args, "--token-file", path)...); err != nil {
			t.Fatalf("niac token %v: %v", args, err)
		}
	}
	out, err := runToken(t, "list", "--token-file", path)
	if err != nil || strings.Count(out, "Does not work") != 1 || !strings.Contains(out, `"typo"`) {
		t.Errorf("list = %s, %v; want only typo not to work", out, err)
	}
	if raw, err = os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	mended, err := tokenfile.ParseFile(bytes.Replace(raw, []byte("raed-only"), []byte("read-only"), 1))
	typo.Scope = "read-only"
	if err != nil || len(mended.Tokens) != 3 || !slices.Contains(mended.Tokens, typo) {
		t.Errorf("with the typo corrected: %+v, %v; want the token back", mended.Tokens, err)
	}
}

// A token in the old format cannot be used or repaired, and must not stay readable.
func TestTokenCommandsRemoveTheOldFormat(t *testing.T) {
	const value = "old-secret-0123456789-0123456789"
	for name, args := range map[string][]string{
		"create": {"create", "--name", "lab", "--scope", "admin"},
		"revoke": {"revoke", "--name", "good"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tokens.json")
			good, err := tokenfile.NewEntry("good", tokenfile.NewToken(), "admin")
			if err != nil {
				t.Fatal(err)
			}
			raw, err := (&tokenfile.File{Tokens: []tokenfile.Entry{good}}).Encode()
			if err != nil {
				t.Fatal(err)
			}
			const list = `"tokens": [`
			old := strings.Replace(string(raw), list,
				list+`{"value":"`+value+`","scope":"admin"},{"name":"typo","scope":"admin"},`, 1)
			if err = os.WriteFile(path, []byte(old), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err = runToken(t, append(args, "--token-file", path)...); err != nil {
				t.Fatal(err)
			}
			raw, err = os.ReadFile(path)
			if err != nil || strings.Contains(string(raw), value) || !strings.Contains(string(raw), `"typo"`) {
				t.Errorf("token file = %s, %v; want the old token gone and the typo left", raw, err)
			}
		})
	}
}

// The path that is judged is the one that is changed: a link before ".." leads
// nowhere else.
func TestTokenFilePathGoesByName(t *testing.T) {
	base := t.TempDir()
	here, elsewhere := filepath.Join(base, "here"), filepath.Join(base, "elsewhere", "deep")
	for _, dir := range []string{here, elsewhere} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(here, "link")
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	named := link + "/../tokens.json"
	if _, err := runToken(t, "create", "--name", "a", "--scope", "admin", "--token-file", named); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(here, "tokens.json")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(base, "elsewhere", "tokens.json")); err == nil {
		t.Error("the change went where the link leads")
	}
}
