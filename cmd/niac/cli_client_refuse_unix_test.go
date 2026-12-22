//go:build unix

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// A higher-priority location that holds a certificate it cannot vouch for ends
// the search: falling through would pin whatever a less authoritative location
// holds, which is where a planted certificate sits.
func TestDaemonCertSearchRefusesAndStops(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	tests := []struct {
		name string
		// spoil makes the higher-priority candidate unacceptable; cert is its
		// path, dir the certs/ directory holding it.
		spoil     func(t *testing.T, cert, dir string)
		wantParts []string
	}{
		{
			name: "unreadable directory",
			spoil: func(t *testing.T, _, dir string) {
				if os.Geteuid() == 0 {
					t.Skip("root reads through file modes")
				}
				chmod(t, dir, 0o000)
			},
			wantParts: []string{"permission denied"},
		},
		{
			name:      "group-writable directory",
			spoil:     func(t *testing.T, _, dir string) { chmod(t, dir, 0o770) },
			wantParts: []string{"writable by group or others"},
		},
		{
			name:      "world-writable sticky directory holding the certificate",
			spoil:     func(t *testing.T, _, dir string) { chmod(t, dir, os.ModeSticky|0o777) },
			wantParts: []string{"writable by group or others"},
		},
		{
			name:      "other-writable certificate",
			spoil:     func(t *testing.T, cert, _ string) { chmod(t, cert, 0o606) },
			wantParts: []string{"writable by group or others"},
		},
		{
			// Even to a directory that would pass on its own: only root's links
			// are followed.
			name: "directory component is a link",
			spoil: func(t *testing.T, _, dir string) {
				moveBehindLink(t, dir)
			},
			wantParts: []string{"is a link not owned by root"},
		},
		{
			name:      "certificate is a link",
			spoil:     func(t *testing.T, cert, _ string) { moveBehindLink(t, cert) },
			wantParts: []string{"is a link"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			high, low, cert := rankedCerts(t, server)
			if tt.spoil != nil {
				tt.spoil(t, cert, filepath.Dir(cert))
			}

			got, err := daemonCertSearch(installedLocator(high, low))
			if got.path != "" || got.pem != nil {
				t.Fatalf("pinned %q, want the search to stop at %s", got.path, cert)
			}
			if !errors.Is(err, errDaemonCertRefused) {
				t.Fatalf("err = %v, want a refusal", err)
			}
			assertErrorParts(t, err, append([]string{cert}, tt.wantParts...))
		})
	}
}

// rankedCerts lays out a valid certificate in a higher- and a lower-priority
// certificate directory and returns both and the higher one's certificate.
func rankedCerts(t *testing.T, server *httptest.Server) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	high := filepath.Join(root, "high", "certs")
	low := filepath.Join(root, "low", "certs")
	cert := filepath.Join(high, "server.crt")
	writeCert(t, cert, server)
	writeCert(t, filepath.Join(low, "server.crt"), server)

	return high, low, cert
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}

// moveBehindLink moves path aside and leaves a link to it in its place, made by
// this (non-root) user.
func moveBehindLink(t *testing.T, path string) {
	t.Helper()
	elsewhere := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.Rename(path, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, path); err != nil {
		t.Fatal(err)
	}
}
