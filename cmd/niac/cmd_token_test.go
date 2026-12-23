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

func runToken(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	addTokenCommand(root)
	var out bytes.Buffer
	root.SetArgs(append([]string{"token"}, args...))
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	err := root.Execute()

	return out.String(), err
}

func TestTokenCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	const existing = "existing-token-0123456789-0123456789"
	old := `{"tokens":[{"value":"` + existing + `","scope":"read-write"}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(stdin string, args ...string) string {
		t.Helper()
		out, err := runToken(t, stdin, append(args, "--token-file", path)...)
		if err != nil {
			t.Fatalf("niac token %v: %v", args, err)
		}
		return out
	}

	if out := run("", "list"); !strings.Contains(out, "not accepted") || strings.Contains(out, existing) {
		t.Errorf("list before converting:\n%s", out)
	}
	if out := run(existing+"\n", "hash", "--name", "lab", "--scope", "read-write"); strings.Contains(out, existing) ||
		!strings.Contains(out, `"sha256"`) {
		t.Errorf("hash = %s", out)
	}
	run(existing+"\n", "hash", "--name", "lab", "--scope", "read-write", "--save")
	created := strings.TrimSpace(run("", "create", "--name", "dashboard", "--scope", "read-only"))

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), existing) || strings.Contains(string(raw), created) {
		t.Errorf("the file holds a token itself: %s", raw)
	}
	file, err := tokenfile.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tokens, refused := tokenstore.FromFile(file)
	store := tokenstore.NewTokenStore(tokens)
	if scope, ok := store.Lookup(existing); !ok || scope != tokenstore.ScopeReadWrite || refused != 0 {
		t.Errorf("the existing token: %v %v, %d not accepted", scope, ok, refused)
	}
	if scope, ok := store.Lookup(created); !ok || scope != tokenstore.ScopeReadOnly {
		t.Errorf("the new token: %v %v", scope, ok)
	}

	run("", "revoke", "--name", "lab")
	if out := run("", "list"); strings.Contains(out, "lab") || !strings.Contains(out, "dashboard") {
		t.Errorf("list after revoking:\n%s", out)
	}
	for name, args := range map[string][]string{
		"revoke an unknown name": {"revoke", "--name", "lab", "--token-file", path},
		"hash nothing":           {"hash", "--name", "x", "--scope", "admin", "--token-file", path},
		"a name taken":           {"create", "--name", "dashboard", "--scope", "admin", "--token-file", path},
		"an unknown scope":       {"create", "--name", "x", "--scope", "root", "--token-file", path},
	} {
		if out, runErr := runToken(t, "", args...); runErr == nil {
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
