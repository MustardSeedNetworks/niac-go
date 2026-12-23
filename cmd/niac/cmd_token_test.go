// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"os"
	"path/filepath"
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

// Changing the file drops the entries NIAC cannot use, and one may only have a
// typo, so the command says which.
func TestTokenCreateNamesWhatItRemoves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	typo, err := tokenfile.NewEntry("backup", tokenfile.NewToken(), "read-only")
	if err != nil {
		t.Fatal(err)
	}
	typo.Scope = "raed-only"
	raw, err := (&tokenfile.File{Tokens: []tokenfile.Entry{typo}}).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	said, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = said
	_, err = runToken(t, "create", "--name", "lab", "--scope", "admin", "--token-file", path)
	os.Stderr = stderr
	_ = said.Close()
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(said.Name())
	if want := `Removed entry 1, "backup" (invalid token scope: "raed-only")`; err != nil ||
		!strings.Contains(string(out), want) {
		t.Errorf("the command says %q, %v; want %s", out, err, want)
	}
}
