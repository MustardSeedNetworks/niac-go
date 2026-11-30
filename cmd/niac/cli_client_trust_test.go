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

func TestDaemonCertSearch(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	tests := []struct {
		name string
		// layout lists cert locations relative to the temp root to create.
		layout   []string
		roots    []string
		wantRel  string
		wantNote string
	}{
		{
			name:   "macOS pkg install root",
			layout: []string{"usr/local/niac/certs/server.crt"},
			roots: []string{
				"var/lib/niac",
				"usr/local/niac",
				"usr/local/niac/.niac",
			},
			wantRel: "usr/local/niac/certs/server.crt",
		},
		{
			name:   "macOS pkg data dir",
			layout: []string{"usr/local/niac/.niac/certs/server.crt"},
			roots: []string{
				"var/lib/niac",
				"usr/local/niac",
				"usr/local/niac/.niac",
			},
			wantRel: "usr/local/niac/.niac/certs/server.crt",
		},
		{
			name:    "linux service dir wins over user dir",
			layout:  []string{"var/lib/niac/certs/server.crt", "home/.niac/certs/server.crt"},
			roots:   []string{"var/lib/niac", "home/.niac"},
			wantRel: "var/lib/niac/certs/server.crt",
		},
		{
			name: "user dir", layout: []string{"home/.niac/certs/server.crt"},
			roots: []string{"var/lib/niac", "home/.niac"}, wantRel: "home/.niac/certs/server.crt",
		},
		{
			name: "nothing found names every place tried", roots: []string{"a", "b"},
			wantNote: "no daemon certificate was found in",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, rel := range tt.layout {
				writeCert(t, filepath.Join(root, rel), server)
			}
			roots := make([]string, len(tt.roots))
			for i, r := range tt.roots {
				roots[i] = filepath.Join(root, r)
			}
			got := daemonCertSearch("", roots)
			want := ""
			if tt.wantRel != "" {
				want = filepath.Join(root, tt.wantRel)
			}
			if got.path != want {
				t.Fatalf("path = %q, want %q", got.path, want)
			}
			if !strings.Contains(got.note, tt.wantNote) {
				t.Fatalf("note = %q, want it to contain %q", got.note, tt.wantNote)
			}
			if tt.wantNote != "" && !strings.Contains(got.note, filepath.Join(roots[0], "certs", "server.crt")) {
				t.Fatalf("note %q does not name the paths tried", got.note)
			}
		})
	}
}

func TestDaemonCertSearchReportsUnreadableCert(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("file modes do not restrict this account")
	}
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	root := t.TempDir()
	path := filepath.Join(root, "install", "certs", "server.crt")
	writeCert(t, path, server)
	if err := os.Chmod(filepath.Dir(path), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o700) })

	got := daemonCertSearch("", []string{filepath.Join(root, "install")})
	if got.path != "" {
		t.Fatalf("path = %q, want none", got.path)
	}
	if !strings.Contains(got.note, "cannot read") || !strings.Contains(got.note, path) {
		t.Fatalf("note = %q, want it to name the unreadable %s", got.note, path)
	}
}

func TestDaemonCertSearchHonorsAbsoluteCertDir(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	dir := t.TempDir()
	writeCert(t, filepath.Join(dir, "server.crt"), server)

	got := daemonCertSearch(dir, []string{t.TempDir()})
	if got.path != filepath.Join(dir, "server.crt") {
		t.Fatalf("path = %q", got.path)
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

	tests := []struct {
		name      string
		caCert    string
		certDir   string
		insecure  bool
		wantErr   bool
		wantParts []string
	}{
		{name: "explicit cacert verifies", caCert: trusted},
		{name: "default certificate verifies", certDir: defaultDir},
		{
			name:    "no certificate found",
			certDir: filepath.Join(dir, "absent"),
			wantErr: true,
			wantParts: []string{
				"cannot verify the daemon",
				"no daemon certificate was found",
				"sudo niac install-ca",
				"--cacert",
			},
		},
		{
			name: "mismatched cacert names the file", caCert: mismatched, wantErr: true,
			wantParts: []string{mismatched, "does not match", "sudo niac install-ca", "--cacert"},
		},
		{name: "insecure is the only way to skip", insecure: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NIAC_CERT_DIR", tt.certDir)
			client, err := newCLIClient(server.URL, tt.caCert, tt.insecure)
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
