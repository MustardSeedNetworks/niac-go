package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/instance"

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
	published := `{"token":"local-credential","tlsFingerprint":"AA:BB"}`
	if err := os.WriteFile(path, []byte(published), 0o600); err != nil {
		t.Fatal(err)
	}

	local := cliAuth{token: "local-credential", pin: "AA:BB", dir: filepath.Join(home, ".niac")}
	if got := resolveCLIAuth(""); got != local {
		t.Errorf("default loopback address: %+v, want the local credential with its pin", got)
	}
	if got := resolveCLIAuth("https://10.44.40.22:8445"); got != (cliAuth{}) {
		t.Errorf("remote address: %+v, want nothing", got)
	}
	t.Setenv("NIAC_API_URL", "https://niac.example.com:8445")
	if got := resolveCLIAuth(""); got != (cliAuth{}) {
		t.Errorf("remote NIAC_API_URL: %+v, want nothing", got)
	}
	t.Setenv("NIAC_API_TOKEN", "operator-token")
	if got := resolveCLIAuth(""); got != (cliAuth{token: "operator-token"}) {
		t.Errorf("NIAC_API_TOKEN set: %+v, want it alone", got)
	}
}

// A daemon may listen on one address of its own. The command line finds it there
// and sends its credential there, and only there.
func TestTheCLIFollowsADaemonOnItsOwnAddress(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(home, ".niac", "library"))
	t.Setenv("NIAC_API_TOKEN", "")
	t.Setenv("NIAC_API_URL", "")
	dir := filepath.Join(home, ".niac")
	path := api.CLITokenPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"token":"local-credential","tlsFingerprint":"AA:BB"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := instance.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })

	local := cliAuth{token: "local-credential", pin: "AA:BB", dir: dir}
	for listens, want := range map[string]string{
		"10.44.40.22:8445":   "https://10.44.40.22:8445",
		"[2001:db8::7]:8446": "https://[2001:db8::7]:8446",
		"[fe80::7%en0]:8445": "https://[fe80::7%25en0]:8445",
		"[::]:8447":          "https://127.0.0.1:8447",
	} {
		if err = lock.SetAddr(netip.MustParseAddrPort(listens)); err != nil {
			t.Fatal(err)
		}
		if got := daemonURL(""); got != want {
			t.Errorf("listening on %s: the CLI asks %q, want %q", listens, got, want)
		}
		for _, given := range []string{"", want} {
			if got := resolveCLIAuth(given); got != local {
				t.Errorf("listening on %s, --api %q: %+v, want the local credential with its pin", listens, given, got)
			}
		}
		for _, other := range []string{"https://10.44.40.23:8445", "https://niac.example.com:8445"} {
			if got := resolveCLIAuth(other); got != (cliAuth{}) {
				t.Errorf("listening on %s, --api %q: %+v, want nothing", listens, other, got)
			}
		}
	}

	if err = lock.SetAddr(netip.MustParseAddrPort("10.44.40.22:8445")); err != nil {
		t.Fatal(err)
	}
	if err = lock.Release(); err != nil {
		t.Fatal(err)
	}
	if got := resolveCLIAuth("https://10.44.40.22:8445"); got != (cliAuth{}) {
		t.Errorf("the daemon has stopped, and its address still gets %+v", got)
	}
}
