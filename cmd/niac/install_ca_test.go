package main

import (
	"bytes"
	"context"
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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"
	"github.com/MustardSeedNetworks/foundation/pkg/truststore"
	"github.com/spf13/cobra"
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

// fingerprintOf is the fingerprint of the certificate in the file at path.
func fingerprintOf(t *testing.T, path string) string {
	t.Helper()
	cert, err := truststore.ValidateCertFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return truststore.Fingerprint(cert)
}

func TestInstallCACmdRegistered(t *testing.T) {
	root := &cobra.Command{Use: "niac"}
	addInstallCACommand(root)

	cmd, _, err := root.Find([]string{"install-ca"})
	if err != nil {
		t.Fatalf("install-ca subcommand not registered: %v", err)
	}
	if cmd.Name() != "install-ca" {
		t.Errorf("expected install-ca, got %q", cmd.Name())
	}

	// Required flags must exist.
	for _, name := range []string{"cert", "uninstall", "print-fingerprint"} {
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

func TestResolveCertPath_OK(t *testing.T) {
	t.Parallel()
	path, _ := writeFixtureCert(t)
	got, err := resolveCertPath(path)
	if err != nil {
		t.Fatalf("resolveCertPath(%q): %v", path, err)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("expected absolute path, got %q", got)
	}
}

func TestResolveCertPath_Missing(t *testing.T) {
	t.Parallel()
	_, err := resolveCertPath(filepath.Join(t.TempDir(), "missing.crt"))
	if err == nil {
		t.Fatal("expected error for missing path, got nil")
	}
	if !strings.Contains(err.Error(), "niac daemon") {
		t.Errorf("expected hint about starting niac daemon, got: %v", err)
	}
}

func TestResolveCertPath_Empty(t *testing.T) {
	t.Parallel()
	_, err := resolveCertPath("")
	if err == nil {
		t.Fatal("expected error for empty path, got nil")
	}
}

func TestInstallCAFlagsDefaults(t *testing.T) {
	flags := installCAFlags{}
	if flags.certPath != "" {
		t.Errorf("certPath default should be empty in zero value, got %q", flags.certPath)
	}
	if flags.uninstall {
		t.Error("uninstall default should be false")
	}
	if flags.printFingerprint {
		t.Error("printFingerprint default should be false")
	}
}

func TestInstallCATimeoutPositive(t *testing.T) {
	if installCATimeoutSeconds <= 0 {
		t.Error("installCATimeoutSeconds should be positive")
	}
}

// install-ca without --cert installs what the CLI client would pin: the same
// search, the same refusals, and never a certificate from the working directory.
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
			wantParts: []string{"no daemon certificate was found", "--cert"},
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
			got, defaultErr := installCACert("")
			if got.path != want.path || !bytes.Equal(got.pem, want.pem) || (searchErr == nil) != (defaultErr == nil) {
				t.Fatalf("install-ca default %q (%v) differs from the client search %q (%v)",
					got.path, defaultErr, want.path, searchErr)
			}

			out, runErr := runInstallCAFingerprint(t, tt.args)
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

// runInstallCAFingerprint runs `niac install-ca --print-fingerprint` with args
// and returns what it printed.
func runInstallCAFingerprint(t *testing.T, args []string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	addInstallCACommand(root)
	root.SetArgs(append([]string{"install-ca", "--print-fingerprint"}, args...))
	var err error
	out := captureStdout(t, func() { err = root.Execute() })

	return strings.TrimSpace(out), err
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

// install-ca hands the trust store a private copy of the bytes it read, so a
// certificate replaced on disk after the read is not the one installed.
func TestInstallCAStagesTheBytesItRead(t *testing.T) {
	path, want := writeFixtureCert(t)
	cert, err := installCACert(path)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := writeFixtureCert(t)
	replacement, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, replacement, 0o600); err != nil {
		t.Fatal(err)
	}

	staged, cleanup, err := stageCert(cert.pem)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	info, err := os.Stat(staged)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("staged copy mode = %04o, want 0600", info.Mode().Perm())
	}
	if got := fingerprintOf(t, staged); got != want {
		t.Fatalf("staged fingerprint %s, want the certificate that was read (%s)", got, want)
	}
}

// stubTrustStore stands in for the host trust store and records the staged
// file each call was given.
func stubTrustStore(t *testing.T) (trustStoreOps, *[]string) {
	t.Helper()
	var calls []string
	record := func(_ context.Context, name, certPath string) (truststore.Result, error) {
		if name != "niac" {
			t.Errorf("trust store name = %q, want niac", name)
		}
		pem, err := os.ReadFile(certPath)
		if err != nil {
			t.Errorf("read staged copy: %v", err)
		}
		calls = append(calls, certPath+"\n"+string(pem))
		return truststore.Result{Stores: []string{"test store"}}, nil
	}
	return trustStoreOps{install: record, uninstall: record, recordDir: realTempDir(t)}, &calls
}

func runInstallCAArgs(t *testing.T, store trustStoreOps, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "niac", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newInstallCACommand(store))
	root.SetArgs(append([]string{"install-ca"}, args...))
	var out bytes.Buffer
	root.SetOut(&out)
	err := root.Execute()
	return out.String(), err
}

// Run from an unrelated directory that holds a certificate of its own,
// install-ca trusts the service's certificate, hands the store a private copy
// of exactly those bytes, and prints what it trusted.
func TestInstallCATrustsTheServiceCertificateFromAnyDirectory(t *testing.T) {
	cert, fingerprint := writeFixtureCertWith(t, constrained)
	t.Setenv("NIAC_CERT_DIR", filepath.Dir(cert))
	cwd := t.TempDir()
	planted, _ := writeFixtureCertWith(t, constrained)
	plantedPEM, err := os.ReadFile(planted)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Join(cwd, "certs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cwd, "certs", "server.crt"), plantedPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	store, calls := stubTrustStore(t)

	out, err := runInstallCAArgs(t, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"Trusted " + cert, "Subject:     niac-install-ca-test", "SANs:        localhost, niac.local, 127.0.0.1, ::1",
		"SHA-256:     " + fingerprint, "Trust store: test store", "https://localhost:8445/__version",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("output missing %q:\n%s", part, out)
		}
	}
	want, err := os.ReadFile(cert)
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("trust store called %d times, want once", len(*calls))
	}
	staged, pem, _ := strings.Cut((*calls)[0], "\n")
	if staged == cert || pem != string(want) {
		t.Fatalf("store was given %s holding other bytes, want a staged copy of %s", staged, cert)
	}
}

// Only a leaf or a name-constrained root is trusted; an unconstrained root's
// key could vouch for any site.
func TestInstallCATrustsOnlyConstrainedCertificates(t *testing.T) {
	tests := []struct {
		name      string
		shape     func(*x509.Certificate)
		wantParts []string
	}{
		{name: "name-constrained root", shape: constrained},
		{name: "leaf", shape: func(c *x509.Certificate) {
			c.IsCA, c.KeyUsage = false, x509.KeyUsageDigitalSignature
		}},
		{name: "unconstrained root", wantParts: []string{"without name constraints", "restart the niac service"}},
		{
			name: "non-critical constraints",
			shape: func(c *x509.Certificate) {
				constrained(c)
				c.PermittedDNSDomainsCritical = false
			},
			wantParts: []string{"without name constraints"},
		},
		{
			name: "expired",
			shape: func(c *x509.Certificate) {
				constrained(c)
				c.NotBefore, c.NotAfter = time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)
			},
			wantParts: []string{"expired", "restart the niac service"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cert, _ := writeFixtureCertWith(t, tt.shape)
			store, calls := stubTrustStore(t)
			_, err := runInstallCAArgs(t, store, "--cert", cert)
			if tt.wantParts == nil {
				if err != nil || len(*calls) != 1 {
					t.Fatalf("err = %v, store calls = %d; want it trusted", err, len(*calls))
				}
				return
			}
			assertErrorParts(t, err, tt.wantParts)
			if len(*calls) != 0 {
				t.Fatal("the trust store was changed for a refused certificate")
			}
		})
	}
}

// With nothing installed, install-ca names every path it tried and the next
// step.
func TestInstallCANotFoundSaysWhatToDo(t *testing.T) {
	absent := filepath.Join(t.TempDir(), "absent")
	t.Setenv("NIAC_CERT_DIR", absent)
	store, _ := stubTrustStore(t)
	_, err := runInstallCAArgs(t, store)
	assertErrorParts(t, err, []string{
		filepath.Join(absent, "server.crt"), "working directory is never searched",
		"Next: start the niac service once", "--cert",
	})
}

// The certificate the daemon generates (server.go's options) is one install-ca
// accepts: foundation constrains it to its own names.
func TestInstallCAAcceptsTheGeneratedCertificate(t *testing.T) {
	pair, err := httpserver.SelfSignedCertificate(httpserver.CertOptions{
		CommonName: "NIAC Self-Signed",
		DNSNames:   []string{"localhost", "niac.local"},
	})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if err = checkTrustable("generated", cert, time.Now()); err != nil {
		t.Fatalf("install-ca refuses the daemon's own certificate: %v", err)
	}
}

// install-ca removes what it trusted, not only what is served now. The daemon
// replaces its pair (expiry, or a CA from before name constraints), and the
// old root must not stay trusted after a re-trust or an uninstall.
func TestInstallCARemovesWhatItTrusted(t *testing.T) {
	cert, _ := writeFixtureCertWith(t, constrained)
	dir := filepath.Dir(cert)
	t.Setenv("NIAC_CERT_DIR", dir)
	first, err := os.ReadFile(cert)
	if err != nil {
		t.Fatal(err)
	}

	calls := func(store trustStoreOps, args ...string) []string {
		t.Helper()
		var got []string
		wrap := func(kind string, f func(context.Context, string, string) (truststore.Result, error)) func(context.Context, string, string) (truststore.Result, error) {
			return func(ctx context.Context, name, path string) (truststore.Result, error) {
				pem, readErr := os.ReadFile(path)
				if readErr != nil {
					t.Fatal(readErr)
				}
				got = append(got, kind+":"+string(pem))
				return f(ctx, name, path)
			}
		}
		if _, runErr := runInstallCAArgs(t, trustStoreOps{
			install: wrap("install", store.install), uninstall: wrap("uninstall", store.uninstall),
			recordDir: store.recordDir,
		}, args...); runErr != nil {
			t.Fatal(runErr)
		}
		return got
	}
	store, _ := stubTrustStore(t)
	record := filepath.Join(store.recordDir, "trusted-root.crt")

	if got := calls(store); !slices.Equal(got, []string{"install:" + string(first)}) {
		t.Fatalf("first trust = %q", got)
	}
	if kept, _ := os.ReadFile(record); !bytes.Equal(kept, first) {
		t.Fatal("the trusted certificate was not recorded")
	}
	if _, err = os.Stat(filepath.Join(dir, "trusted-root.crt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the record was written beside the service-writable certificate")
	}

	// The daemon replaces its pair.
	replacement, _ := writeFixtureCertWith(t, constrained)
	second, err := os.ReadFile(replacement)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cert, second, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := calls(store); !slices.Equal(got, []string{"uninstall:" + string(first), "install:" + string(second)}) {
		t.Fatalf("re-trust after a replaced pair = %q, want the old root removed first", got)
	}

	// Replaced again, then uninstalled: both the recorded and the served
	// certificate go, and so does the record.
	third, _ := writeFixtureCertWith(t, constrained)
	thirdPEM, err := os.ReadFile(third)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cert, thirdPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := calls(
		store,
		"--uninstall",
	); !slices.Equal(
		got,
		[]string{"uninstall:" + string(second), "uninstall:" + string(thirdPEM)},
	) {
		t.Fatalf("uninstall = %q, want the trusted root then the served one", got)
	}
	if _, statErr := os.Stat(record); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the record survived uninstall: %v", statErr)
	}
}

// A certificate named with --cert is not the service's, so it is not recorded.
func TestInstallCARecordsNothingForAnExplicitCert(t *testing.T) {
	cert, _ := writeFixtureCertWith(t, constrained)
	store, _ := stubTrustStore(t)

	if _, err := runInstallCAArgs(t, store, "--cert", cert); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Dir(cert), store.recordDir} {
		if _, err := os.Stat(filepath.Join(dir, "trusted-root.crt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a record was written for an explicit --cert in %s: %v", dir, err)
		}
	}
}

// A record that is not niac's certificate is reported and never removed from
// the store on its say-so.
func TestInstallCAIgnoresARecordThatIsNotNiacs(t *testing.T) {
	cert, _ := writeFixtureCertWith(t, constrained)
	t.Setenv("NIAC_CERT_DIR", filepath.Dir(cert))
	store, calls := stubTrustStore(t)
	other, _ := writeFixtureCertWith(t, func(c *x509.Certificate) {
		constrained(c)
		c.Subject.CommonName = "someone-else"
	})
	otherPEM, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err = (truststore.Record{Dir: store.recordDir}).Write(otherPEM); err != nil {
		t.Fatal(err)
	}

	out, err := runInstallCAArgs(t, store, "--uninstall")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range *calls {
		if strings.Contains(call, string(otherPEM)) {
			t.Fatal("uninstall acted on a record that is not niac's certificate")
		}
	}
	if !strings.Contains(out, "Ignoring the trust record") {
		t.Errorf("the refused record was not reported:\n%s", out)
	}
}

// realTempDir is a temp directory with its links resolved: foundation's
// securedir refuses a link anywhere on a path, and macOS temp is under /var.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "trust")
}
