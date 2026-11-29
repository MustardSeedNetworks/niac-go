package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

// The local credential is an admin bearer for this host's daemon; it must
// never be attached to a request for another host.
func TestIsLoopbackURL(t *testing.T) {
	tests := []struct {
		url  string
		want bool
	}{
		{"https://127.0.0.1:8445", true},
		{"https://localhost:8445", true},
		{"https://LOCALHOST:8445", true},
		{"https://[::1]:8445", true},
		{"https://127.0.0.2:8445", true},
		{"https://10.44.40.22:8445", false},
		{"https://niac.example.com:8445", false},
		{"https://localhost.example.com:8445", false},
		{"https://[2001:db8::1]:8445", false},
		{"://bad", false},
	}
	for _, tt := range tests {
		if got := isLoopbackURL(tt.url); got != tt.want {
			t.Errorf("isLoopbackURL(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestCLITokenAttachesTheLocalCredentialOnlyForThisHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(home, ".niac", "library"))
	t.Setenv("NIAC_API_TOKEN", "")
	t.Setenv("NIAC_API_URL", "")
	path := api.CLITokenPath(filepath.Join(home, ".niac"))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("local-credential\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := cliToken(""); got != "local-credential" {
		t.Errorf("default loopback address: token = %q, want the local credential", got)
	}
	if got := cliToken("https://10.44.40.22:8445"); got != "" {
		t.Errorf("remote address: token = %q, want none", got)
	}
	t.Setenv("NIAC_API_URL", "https://niac.example.com:8445")
	if got := cliToken(""); got != "" {
		t.Errorf("remote NIAC_API_URL: token = %q, want none", got)
	}
	t.Setenv("NIAC_API_TOKEN", "operator-token")
	if got := cliToken(""); got != "operator-token" {
		t.Errorf("NIAC_API_TOKEN set: token = %q, want it", got)
	}
}
