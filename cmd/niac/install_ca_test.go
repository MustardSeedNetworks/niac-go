package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

// writeFixtureCert generates a self-signed PEM cert in a tempdir and
// returns the file path together with the expected SHA-256 fingerprint
// (uppercase colon-separated).
func writeFixtureCert(t *testing.T) (string, string) {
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
	sum := sha256.Sum256(der)
	return path, formatColonHex(sum[:])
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

func TestCertFingerprintMatchesSha256(t *testing.T) {
	t.Parallel()
	path, want := writeFixtureCert(t)
	got, err := certFingerprint(path)
	if err != nil {
		t.Fatalf("certFingerprint: %v", err)
	}
	if got != want {
		t.Errorf("certFingerprint mismatch:\n  got  %s\n  want %s", got, want)
	}
}

func TestFormatColonHexUppercase(t *testing.T) {
	t.Parallel()
	got := formatColonHex([]byte{0x00, 0x0f, 0xff, 0xab})
	const want = "00:0F:FF:AB"
	if got != want {
		t.Errorf("formatColonHex = %q, want %q", got, want)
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
	got, err := certFingerprint(staged)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("staged fingerprint %s, want the certificate that was read (%s)", got, want)
	}
}
