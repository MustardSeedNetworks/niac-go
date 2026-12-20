//go:build unix

package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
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
			wantParts: []string{"is a link not owned by root"},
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

			got, err := daemonCertSearch(installedLocator(high, low), trust)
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

	if _, err := localCertTrust().read(cert); err != nil {
		t.Fatalf("read(%s) = %v, want accepted", cert, err)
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

// The certificate is read through the descriptor that was judged: a link
// swapped in at the file's name after the walk is refused by the open itself,
// and the bytes returned are the file's, so a later change on disk does not
// reach what the caller trusts.
func TestCertTrustReadsTheJudgedFile(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	dir := t.TempDir()
	cert := filepath.Join(dir, "server.crt")
	writeCert(t, cert, server)
	trust := localCertTrust()

	got, err := trust.read(cert)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, pemOf(server)) {
		t.Fatal("read returned bytes other than the certificate's")
	}

	planted, _ := writeFixtureCert(t)
	if err = os.Remove(cert); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(planted, cert); err != nil {
		t.Fatal(err)
	}
	if pem, openErr := trust.readFile(cert); openErr == nil {
		t.Fatalf("readFile followed a link swapped in at %s and read %d bytes", cert, len(pem))
	}
	if !bytes.Equal(got, pemOf(server)) {
		t.Fatal("bytes already read changed with the file on disk")
	}
}

// securedir does not know the service account, so only a refusal inside that
// account's directory, on a host where it exists, is left to certTrust.
func TestCertTrustVouchesOnlyForTheServiceDirectory(t *testing.T) {
	present := certTrust{owners: []int{0}, serviceUID: 990, hasService: true, serviceRoot: packagedDataDir}
	absent := certTrust{owners: []int{0}, serviceUID: 990, serviceRoot: packagedDataDir}
	tests := []struct {
		trust certTrust
		path  string
		want  bool
	}{
		{present, packagedDataDir + "/certs/server.crt", true},
		{present, packagedDataDir + "-other/certs/server.crt", false},
		{present, "/usr/local/niac/certs/server.crt", false},
		{absent, packagedDataDir + "/certs/server.crt", false},
	}
	for _, tt := range tests {
		if got := tt.trust.vouchesFor(tt.path); got != tt.want {
			t.Errorf("vouchesFor(%s) with service=%v = %v, want %v", tt.path, tt.trust.hasService, got, tt.want)
		}
	}
}

func TestReaderTrustAddsTheServiceAccountForItsDirectoryOnly(t *testing.T) {
	service := certTrust{serviceUID: 990, hasService: true, serviceRoot: "/var/lib/niac"}
	tests := []struct {
		name    string
		trust   certTrust
		dataDir string
		want    []int
	}{
		{"packaged data directory", service, "/var/lib/niac/.niac", []int{990}},
		{"the state directory itself", service, "/var/lib/niac", []int{990}},
		{"a sibling with the same prefix", service, "/var/lib/niacx", nil},
		{"a user's data directory", service, "/home/op/.niac", nil},
		{"no service account", certTrust{serviceRoot: "/var/lib/niac"}, "/var/lib/niac/.niac", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.trust.reader(tt.dataDir, securedir.Options{}).ExtraTrustedUIDs; !slices.Equal(got, tt.want) {
				t.Errorf("reader(%q) trusts %v, want %v", tt.dataDir, got, tt.want)
			}
		})
	}
}
