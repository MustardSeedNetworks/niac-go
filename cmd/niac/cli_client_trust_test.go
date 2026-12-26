package main

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

func writeCert(t *testing.T, path string, server *httptest.Server) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pemOf(server), 0o600); err != nil {
		t.Fatal(err)
	}
}

func pemOf(server *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
}

// installedLocator is api.CertLocator's shape with test candidates and no
// environment.
func installedLocator(candidates ...string) httpserver.Locator {
	return httpserver.Locator{
		EnvVar: api.CertDirEnv, Candidates: candidates, Getenv: func(string) string { return "" },
	}
}

func TestDaemonCertSearch(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	tests := []struct {
		name string
		// layout lists cert locations relative to the temp root to create.
		layout []string
		// candidates are installed certificate directories, relative to the
		// temp root, most authoritative first.
		candidates []string
		// cwdCert plants certs/server.crt in the working directory.
		cwdCert bool
		wantRel string
		wantErr error
	}{
		{
			name:       "installed service directory",
			layout:     []string{"usr/local/niac/certs/server.crt"},
			candidates: []string{"usr/local/niac/certs"},
			wantRel:    "usr/local/niac/certs/server.crt",
		},
		{
			name:       "first candidate wins",
			layout:     []string{"var/lib/niac/certs/server.crt", "other/certs/server.crt"},
			candidates: []string{"var/lib/niac/certs", "other/certs"},
			wantRel:    "var/lib/niac/certs/server.crt",
		},
		{
			name: "an absent candidate falls through", layout: []string{"other/certs/server.crt"},
			candidates: []string{"var/lib/niac/certs", "other/certs"}, wantRel: "other/certs/server.crt",
		},
		{
			name: "nothing found names every place tried", candidates: []string{"a/certs", "b/certs"},
			wantErr: errNoDaemonCert,
		},
		{
			name: "current directory is never searched", candidates: []string{"a/certs", "b/certs"},
			cwdCert: true, wantErr: errNoDaemonCert,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range tt.layout {
				writeCert(t, filepath.Join(root, rel), server)
			}
			if tt.cwdCert {
				cwd := t.TempDir()
				writeCert(t, filepath.Join(cwd, "certs", "server.crt"), server)
				t.Chdir(cwd)
			}
			candidates := make([]string, len(tt.candidates))
			for i, c := range tt.candidates {
				candidates[i] = filepath.Join(root, c)
			}
			got, err := daemonCertSearch(installedLocator(candidates...))
			want := ""
			if tt.wantRel != "" {
				want = filepath.Join(root, tt.wantRel)
			}
			assertCertSearch(t, got.path, err, want, tt.wantErr, candidates)
		})
	}
}

// assertCertSearch checks a search outcome. A failed search must name every
// place it tried, and every one of them must be absolute: a relative candidate
// would resolve against the working directory.
func assertCertSearch(t *testing.T, got string, err error, want string, wantErr error, candidates []string) {
	t.Helper()
	if got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	if wantErr == nil {
		return
	}
	for _, dir := range candidates {
		if !strings.Contains(err.Error(), filepath.Join(dir, "server.crt")) {
			t.Fatalf("error %q does not name %s", err, dir)
		}
	}
	_, tried, _ := strings.Cut(err.Error(), " in ")
	for path := range strings.SplitSeq(tried, ", ") {
		if !filepath.IsAbs(path) {
			t.Fatalf("searched %q, which resolves against the working directory", path)
		}
	}
}

func TestDaemonCertSearchHonorsCertDir(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	dir := t.TempDir()
	writeCert(t, filepath.Join(dir, "server.crt"), server)
	installed := t.TempDir()
	writeCert(t, filepath.Join(installed, "server.crt"), server)

	locator := installedLocator(installed)
	locator.Getenv = func(string) string { return dir }
	got, err := daemonCertSearch(locator)
	if err != nil || got.path != filepath.Join(dir, "server.crt") {
		t.Fatalf("path = %q, err = %v", got.path, err)
	}
}

// The daemon and the CLI use one Locator: NIAC_CERT_DIR, then the installed
// service's directory for this OS, and on Windows the service directory for a
// first run.
func TestCertLocator(t *testing.T) {
	want := map[string]string{
		"darwin": "/usr/local/niac/certs",
		"linux":  "/var/lib/niac/certs",
	}[runtime.GOOS]
	locator := api.CertLocator("/flag")
	if locator.Dir != "/flag" || locator.EnvVar != "NIAC_CERT_DIR" {
		t.Fatalf("locator = %+v, want Dir /flag and EnvVar NIAC_CERT_DIR", locator)
	}
	if locator.ServiceAccount != "niac" {
		t.Errorf("service account = %q, want niac", locator.ServiceAccount)
	}
	switch runtime.GOOS {
	case "windows":
		if len(locator.Candidates) != 1 || !strings.HasSuffix(locator.Candidates[0], `\NiAC\certs`) ||
			locator.FirstRun != locator.Candidates[0] {
			t.Fatalf("locator = %+v, want the NiAC service directory as candidate and first run", locator)
		}
	default:
		if len(locator.Candidates) != 1 || locator.Candidates[0] != want || locator.FirstRun != "" {
			t.Fatalf("locator = %+v, want candidate %s and no first-run directory", locator, want)
		}
	}
}

// A certificate found on this host is pinned only for a daemon on this host;
// a remote address gets the system trust store, whatever this host holds.
func TestLocalTrustAnchorPinsOnlyForLoopback(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	dir := t.TempDir()
	cert := filepath.Join(dir, "server.crt")
	writeCert(t, cert, server)
	t.Setenv("NIAC_CERT_DIR", dir)

	tests := []struct {
		name     string
		flag     string
		env      string
		wantPin  bool
		wantNote string
	}{
		{name: "default address", wantPin: true},
		{name: "loopback flag", flag: "https://127.0.0.1:8445", wantPin: true},
		{name: "localhost flag", flag: "https://localhost:8445", wantPin: true},
		{name: "ipv6 loopback flag", flag: "https://[::1]:8445", wantPin: true},
		{name: "remote flag", flag: "https://10.44.40.22:8445", wantNote: "not on this host"},
		{name: "remote NIAC_API_URL", env: "https://niac.example.com:8445", wantNote: "not on this host"},
		{
			name: "flag overrides a remote NIAC_API_URL", flag: "https://127.0.0.1:8445",
			env: "https://niac.example.com:8445", wantPin: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NIAC_API_URL", tt.env)
			got, note := localTrustAnchor(tt.flag)
			if tt.wantPin {
				if got.path != cert || len(got.pem) == 0 || note != "" {
					t.Fatalf("path = %q, note = %q, want %s pinned", got.path, note, cert)
				}
				return
			}
			if got.path != "" || got.pem != nil {
				t.Fatalf("pinned %q for a remote daemon", got.path)
			}
			if !strings.Contains(note, tt.wantNote) {
				t.Fatalf("note = %q, want it to contain %q", note, tt.wantNote)
			}
		})
	}
}

func TestCLIClientTrustErrors(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	trusted := filepath.Join(dir, "trusted.crt")
	writeCert(t, trusted, server)
	// httptest servers all share one certificate, so a different one has to be
	// generated to stand in for a daemon that regenerated its own.
	mismatched, _ := writeFixtureCert(t)

	defaultDir := filepath.Join(dir, "default")
	writeCert(t, filepath.Join(defaultDir, "server.crt"), server)

	// A certificate in the working directory is trusted only when --cacert
	// names it.
	cwd := t.TempDir()
	writeCert(t, filepath.Join(cwd, "certs", "server.crt"), server)
	t.Chdir(cwd)

	tests := []struct {
		name      string
		caCert    string
		certDir   string
		wantErr   bool
		wantParts []string
	}{
		{name: "explicit cacert verifies", caCert: trusted},
		{
			name: "working directory certificate needs --cacert", certDir: filepath.Join(dir, "absent"),
			wantErr: true, wantParts: []string{"no daemon certificate was found", "--cacert"},
		},
		{
			name: "working directory certificate via --cacert verifies", certDir: filepath.Join(dir, "absent"),
			caCert: filepath.Join("certs", "server.crt"),
		},
		{name: "default certificate verifies", certDir: defaultDir},
		{
			name:    "no certificate found",
			certDir: filepath.Join(dir, "absent"),
			wantErr: true,
			wantParts: []string{
				"cannot verify the daemon",
				"no daemon certificate was found",
				cliclient.AdminCommand(runtime.GOOS, "install-ca"),
				"--cacert",
			},
		},
		{
			name:    "mismatched cacert names the file",
			caCert:  mismatched,
			wantErr: true,
			wantParts: []string{
				mismatched,
				"does not match",
				cliclient.AdminCommand(runtime.GOOS, "install-ca"),
				"--cacert",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NIAC_CERT_DIR", tt.certDir)
			client, err := newCLIClient(server.URL, tt.caCert)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Version(context.Background())
			assertTrustOutcome(t, err, tt.wantErr, tt.wantParts)
		})
	}
}

func assertTrustOutcome(t *testing.T, err error, wantErr bool, wantParts []string) {
	t.Helper()
	if !wantErr {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatal("expected a verification error")
	}
	if !errors.Is(err, cliclient.ErrRequestFailed) {
		t.Fatalf("error %v is not ErrRequestFailed", err)
	}
	for _, part := range wantParts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("error %q missing %q", err, part)
		}
	}
}
