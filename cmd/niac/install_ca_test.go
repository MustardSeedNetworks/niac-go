package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
)

// writeFixtureCert generates a self-signed PEM cert in a tempdir and
// returns the file path together with the expected SHA-256 fingerprint
// (uppercase colon-separated).
func writeFixtureCert(t *testing.T) (string, string) {
	t.Helper()
	return writeFixtureCertWith(t, nil)
}

// writeFixtureCertWith is writeFixtureCert with the template adjusted by
// shape first.
func writeFixtureCertWith(t *testing.T, shape func(*x509.Certificate)) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := x509.Certificate{
		SerialNumber:          big.NewInt(99),
		Subject:               pkix.Name{CommonName: "niac-install-ca-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	if shape != nil {
		shape(&template)
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	var buf bytes.Buffer
	if encErr := pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: der}); encErr != nil {
		t.Fatalf("pem encode: %v", encErr)
	}
	path := filepath.Join(t.TempDir(), "server.crt")
	if writeErr := os.WriteFile(path, buf.Bytes(), 0o600); writeErr != nil {
		t.Fatalf("write cert: %v", writeErr)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return path, truststore.Fingerprint(cert)
}

// writeGeneratedCert writes a certificate the way the daemon generates it
// (api.ServerCertOptions through roots), the only kind install-ca
// trusts, and returns its path.
func writeGeneratedCert(t *testing.T) string {
	t.Helper()
	pair, err := httpserver.SelfSignedCertificate(api.ServerCertOptions())
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "server.crt")
	if err = os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// constrained gives a fixture the shape niac's self-signed certificate has:
// critical name constraints on its own names and loopback, path length zero.
func constrained(c *x509.Certificate) {
	c.DNSNames = []string{"localhost", "niac.local"}
	c.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	c.PermittedDNSDomains = c.DNSNames
	c.PermittedDNSDomainsCritical = true
	c.PermittedIPRanges = []*net.IPNet{
		{IP: net.IPv4(127, 0, 0, 1).To4(), Mask: net.CIDRMask(32, 32)},
		{IP: net.IPv6loopback, Mask: net.CIDRMask(128, 128)},
	}
	c.MaxPathLenZero = true
}

func TestInstallCACmdRegistered(t *testing.T) {
	root := &cobra.Command{Use: "niac"}
	addInstallCACommand(root)

	cmd, _, err := root.Find([]string{"install-ca"})
	if err != nil {
		t.Fatalf("install-ca subcommand not registered: %v", err)
	}
	for _, name := range []string{"cert", "uninstall", "print-fingerprint", "wait"} {
		if cmd.Flag(name) == nil {
			t.Errorf("install-ca missing --%s flag", name)
		}
	}
}

func TestInstallCAHelpRuns(t *testing.T) {
	root := &cobra.Command{Use: "niac"}
	addInstallCACommand(root)

	root.SetArgs([]string{"install-ca", "--help"})
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	if err := root.Execute(); err != nil {
		t.Fatalf("install-ca --help returned error: %v", err)
	}
}

// install-ca without --cert acts on what the CLI client would pin: the same
// search, the same refusals, and never a certificate from the working
// directory.
func TestInstallCADefaultUsesTheDaemonCertSearch(t *testing.T) {
	daemonCert, wantFingerprint := writeFixtureCert(t)
	planted, plantedFingerprint := writeFixtureCert(t)
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "certs"), 0o700); err != nil {
		t.Fatal(err)
	}
	pem, err := os.ReadFile(planted)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cwd, "certs", "server.crt"), pem, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)

	tests := []struct {
		name      string
		certDir   string
		args      []string
		want      string
		wantParts []string
	}{
		{name: "the daemon's certificate", certDir: filepath.Dir(daemonCert), want: wantFingerprint},
		{
			name: "nothing found ignores the working directory", certDir: filepath.Join(cwd, "absent"),
			wantParts: []string{"no certificate found", "working directory is never searched", "--cert"},
		},
		{
			name: "the working directory only via --cert", certDir: filepath.Join(cwd, "absent"),
			args: []string{"--cert", filepath.Join("certs", "server.crt")}, want: plantedFingerprint,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("NIAC_CERT_DIR", tt.certDir)
			want, searchErr := findDaemonCert()
			opts, optsErr := installCAOptions("")
			if optsErr != nil {
				t.Fatal(optsErr)
			}
			path, got, sourceErr := opts.Source()
			if path != want.path || !bytes.Equal(got, want.pem) || (searchErr == nil) != (sourceErr == nil) {
				t.Fatalf("install-ca default %q (%v) differs from the client search %q (%v)",
					path, sourceErr, want.path, searchErr)
			}

			out, runErr := runInstallCA(t, append([]string{"--print-fingerprint"}, tt.args...)...)
			if tt.want != "" {
				if runErr != nil || out != tt.want {
					t.Fatalf("fingerprint = %q (%v), want %s", out, runErr, tt.want)
				}
				return
			}
			assertErrorParts(t, runErr, tt.wantParts)
		})
	}
}

// No certificate yet is the Locator's NotFoundError, which roots reports as
// "not generated yet" and install-ca --wait polls for; the CLI client still
// sees errNoDaemonCert with the paths it looked at.
func TestInstallCANotFoundIsTheLocatorsNotFound(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent")
	t.Setenv("NIAC_CERT_DIR", absent)
	opts, err := installCAOptions("")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = opts.Source()
	if _, ok := errors.AsType[*httpserver.NotFoundError](err); !ok {
		t.Fatalf("Source() error %v is not an *httpserver.NotFoundError", err)
	}
	if !errors.Is(err, errNoDaemonCert) || !strings.Contains(err.Error(), filepath.Join(absent, "server.crt")) {
		t.Fatalf("Source() error %q does not name errNoDaemonCert and the path it tried", err)
	}
}

// --wait covers an installer that has just started the service: install-ca acts
// on the certificate once it appears. The one that appears here is not the
// daemon's, so it is refused and the trust store is left alone.
func TestInstallCAWaitsForTheServiceCertificate(t *testing.T) {
	cert, _ := writeFixtureCert(t)
	dir := filepath.Join(t.TempDir(), "certs")
	t.Setenv("NIAC_CERT_DIR", dir)
	appear := time.AfterFunc(100*time.Millisecond, func() {
		if err := os.Rename(filepath.Dir(cert), dir); err != nil {
			t.Error(err)
		}
	})
	defer appear.Stop()

	_, err := runInstallCA(t, "--wait", "30s")
	assertErrorParts(t, err, []string{"refusing to trust", filepath.Join(dir, "server.crt")})
}

// Only the service's own certificate is recorded. A certificate named with --cert is read as given, through
// the Locator, and leaves no record.
func TestInstallCAOptionsRecordOnlyTheServiceCertificate(t *testing.T) {
	own, err := installCAOptions("")
	if err != nil {
		t.Fatal(err)
	}
	if own.Source == nil || own.Record.Dir != truststore.RecordDir(api.ServiceDirNames()) {
		t.Fatalf("service certificate: Source set %t, Record.Dir %q", own.Source != nil, own.Record.Dir)
	}
	named, err := installCAOptions("server.crt")
	if err != nil {
		t.Fatal(err)
	}
	if named.Source != nil || named.Record.Dir != "" || !filepath.IsAbs(named.Locator.CertFile) {
		t.Fatalf("--cert: Source set %t, Record.Dir %q, Locator.CertFile %q",
			named.Source != nil, named.Record.Dir, named.Locator.CertFile)
	}
}

// A certificate found where someone other than root or the niac service could
// have written it is refused with one next step, before the trust store is
// touched.
func TestInstallCARefusesAnUntrustedServiceCertificate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits")
	}
	cert := writeGeneratedCert(t)
	if err := os.Chmod(filepath.Dir(cert), 0o777); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NIAC_CERT_DIR", filepath.Dir(cert))

	_, err := runInstallCA(t, "--print-fingerprint")
	assertErrorParts(t, err, []string{
		cert, "only root or the niac service", "Next: run as root (sudo niac install-ca)",
	})
	if strings.Count(err.Error(), "Next:") != 1 {
		t.Fatalf("error %q gives more than one next step", err)
	}
}

// Two actions at once is a usage error, which niac exits 2 on.
func TestInstallCAConflictingActionsIsAUsageError(t *testing.T) {
	cert := writeGeneratedCert(t)
	_, err := runInstallCA(t, "--cert", cert, "--uninstall", "--print-fingerprint")
	if code := exitCodeForError(err); code != exitUsage {
		t.Fatalf("exit code = %d for %v, want %d", code, err, exitUsage)
	}
}

// Only the certificate the daemon generates for this host is trusted:
// anything else (a leaf, an unconstrained or foreign root, an expired one)
// could vouch for sites it was never meant to, or would change nothing. Each
// is refused before the trust store is touched.
func TestInstallCATrustsOnlyTheGeneratedCertificate(t *testing.T) {
	tests := []struct {
		name      string
		shape     func(*x509.Certificate)
		wantParts []string
	}{
		{name: "a leaf", shape: func(c *x509.Certificate) {
			c.IsCA, c.KeyUsage = false, x509.KeyUsageDigitalSignature
		}, wantParts: []string{"refusing to trust", "restart the niac service"}},
		{
			name: "an unconstrained root", shape: func(*x509.Certificate) {},
			wantParts: []string{"refusing to trust", "is not safe to trust as a root"},
		},
		{
			name: "a constrained root that is not niac's", shape: constrained,
			wantParts: []string{"refusing to trust", "only the certificate niac generates"},
		},
		{name: "expired", shape: func(c *x509.Certificate) {
			constrained(c)
			c.NotBefore, c.NotAfter = time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)
		}, wantParts: []string{"expired", "the niac service"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cert, _ := writeFixtureCertWith(t, tt.shape)
			_, err := runInstallCA(t, "--cert", cert)
			assertErrorParts(t, err, tt.wantParts)
		})
	}
}

// The certificate the daemon generates (server.go's options) is one install-ca
// accepts: roots constrains it to its own names.
func TestInstallCAAcceptsTheGeneratedCertificate(t *testing.T) {
	pair, err := httpserver.SelfSignedCertificate(api.ServerCertOptions())
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = httpserver.CheckTrustAnchor(cert, api.ServerCertOptions()); err != nil {
		t.Fatalf("install-ca refuses the daemon's own certificate: %v", err)
	}
}

// runInstallCA runs `niac install-ca` with args and returns what it printed.
func runInstallCA(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	addInstallCACommand(root)
	root.SetArgs(append([]string{"install-ca"}, args...))
	var out bytes.Buffer
	root.SetOut(&out)
	err := root.Execute()

	return strings.TrimSpace(out.String()), err
}

func assertErrorParts(t *testing.T, err error, parts []string) {
	t.Helper()
	if err == nil {
		t.Fatal("succeeded, want a refusal")
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("error %q missing %q", err, part)
		}
	}
}
