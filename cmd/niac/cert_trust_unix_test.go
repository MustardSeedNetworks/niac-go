//go:build unix

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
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
		trust     func() certTrust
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
			wantParts: []string{"writable by group or others", "chmod go-w"},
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
			name: "link to a group-writable directory",
			spoil: func(t *testing.T, _, dir string) {
				elsewhere := filepath.Join(t.TempDir(), "elsewhere")
				if err := os.Rename(dir, elsewhere); err != nil {
					t.Fatal(err)
				}
				chmod(t, elsewhere, 0o770)
				if err := os.Symlink(elsewhere, dir); err != nil {
					t.Fatal(err)
				}
			},
			wantParts: []string{"writable by group or others", "elsewhere"},
		},
		{
			name:      "owner outside the trusted set",
			trust:     func() certTrust { return certTrust{owners: []int{0}} },
			wantParts: []string{"owned by uid " + strconv.Itoa(os.Geteuid())},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			high, low, cert := rankedCerts(t, server)
			if tt.spoil != nil {
				tt.spoil(t, cert, filepath.Dir(cert))
			}
			trust := localCertTrust()
			if tt.trust != nil {
				trust = tt.trust()
			}

			got, err := daemonCertSearch("", []string{high, low}, trust)
			if got != "" {
				t.Fatalf("pinned %q, want the search to stop at %s", got, cert)
			}
			if !errors.Is(err, errDaemonCertRefused) {
				t.Fatalf("err = %v, want a refusal", err)
			}
			assertErrorParts(t, err, append([]string{cert}, tt.wantParts...))
		})
	}
}

// rankedCerts lays out a valid certificate in a higher- and a lower-priority
// root and returns both roots and the higher one's certificate.
func rankedCerts(t *testing.T, server *httptest.Server) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	high := filepath.Join(root, "high")
	low := filepath.Join(root, "low")
	cert := filepath.Join(high, "certs", "server.crt")
	writeCert(t, cert, server)
	writeCert(t, filepath.Join(low, "certs", "server.crt"), server)

	return high, low, cert
}

// A sticky world-writable directory above the certificate's own, such as
// /tmp, does not let anyone replace what is below it.
func TestCertTrustAllowsStickyAncestor(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	shared := filepath.Join(t.TempDir(), "shared")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	chmod(t, shared, os.ModeSticky|0o777)
	cert := filepath.Join(shared, "mine", "certs", "server.crt")
	writeCert(t, cert, server)

	if err := localCertTrust().check(cert); err != nil {
		t.Fatalf("check(%s) = %v, want accepted", cert, err)
	}
}

// The packaged service account owns /var/lib/niac and the certificate in it,
// so it is trusted there, and only there.
func TestCertTrustServiceAccountOnlyInItsDirectory(t *testing.T) {
	const service = 990
	trust := certTrust{owners: []int{0, 1000}, serviceUID: service, hasService: true, serviceRoot: packagedDataDir}
	tests := []struct {
		uid  int
		path string
		want bool
	}{
		{0, "/anything", true},
		{1000, "/home/user/.niac/certs/server.crt", true},
		{service, packagedDataDir, true},
		{service, packagedDataDir + "/certs/server.crt", true},
		{service, packagedDataDir + "-other/certs/server.crt", false},
		{service, "/home/user/.niac/certs/server.crt", false},
		{4242, packagedDataDir + "/certs/server.crt", false},
	}
	for _, tt := range tests {
		if got := trust.trusts(tt.uid, tt.path); got != tt.want {
			t.Errorf("trusts(%d, %s) = %v, want %v", tt.uid, tt.path, got, tt.want)
		}
	}
	absent := certTrust{owners: []int{0}, serviceUID: service, serviceRoot: packagedDataDir}
	if absent.trusts(service, packagedDataDir) {
		t.Error("trusted a service account that does not exist on this host")
	}
}

func chmod(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) })
}
