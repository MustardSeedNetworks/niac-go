// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
)

// writePair writes a fresh self-signed pair for commonName to certFile and
// keyFile and returns its fingerprint.
func writePair(t *testing.T, certFile, keyFile, commonName string) string {
	t.Helper()
	pair, err := httpserver.SelfSignedCertificate(httpserver.CertOptions{
		CommonName: commonName, DNSNames: []string{"localhost"},
	})
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})
	if err = os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return httpserver.Fingerprint(pair.Certificate[0])
}

// serves reports whether a new TLS handshake to addr is served the
// certificate with fingerprint pin.
func serves(t *testing.T, addr, pin string) bool {
	t.Helper()
	dialer := &tls.Dialer{Config: httpserver.PinnedClientConfig(pin)}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// operatorPairDaemon is a running server on an operator pair, the pair's
// files and the fingerprint it started with.
type operatorPairDaemon struct {
	s                 *Server
	certFile, keyFile string
	first             string
}

// startOperatorPairDaemon starts a real listener on an operator pair with the
// administrator set up, so a CLI credential is published.
func startOperatorPairDaemon(t *testing.T) operatorPairDaemon {
	t.Helper()
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "op.crt"), filepath.Join(dir, "op.key")
	first := writePair(t, certFile, keyFile, "first.example")
	s := NewServer(ServerConfig{
		Addr: "127.0.0.1:0", CertFile: certFile, KeyFile: keyFile,
		CertDir: t.TempDir(), DataDir: t.TempDir(),
	})
	s.SetDaemonController(&nilDaemonController{})
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})
	status, err := s.account.SetupStatus()
	if err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(status.SetupCodeStep.File)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.account.Setup(t.Context(), "127.0.0.1", strings.TrimSpace(string(code)),
		"admin", accountTestPassword, setupcode.UpdatesOff); err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err = s.republishCLIToken(); err != nil {
		t.Fatal(err)
	}
	return operatorPairDaemon{s: s, certFile: certFile, keyFile: keyFile, first: first}
}

func publishedPin(t *testing.T, s *Server) string {
	t.Helper()
	cred, err := ReadCLICredential(s.cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	return cred.TLSFingerprint
}

// A certificate replaced on disk is served to the next handshake without a
// restart, and the CLI credential is republished to pin it.
func TestReplacedCertificateIsServedWithoutARestart(t *testing.T) {
	d := startOperatorPairDaemon(t)
	s, certFile, keyFile, first := d.s, d.certFile, d.keyFile, d.first
	addr := s.BoundAddr()
	if !serves(t, addr, first) {
		t.Fatal("the first certificate is not served")
	}
	if got := publishedPin(t, s); got != first {
		t.Fatalf("published pin %s, want %s", got, first)
	}

	second := writePair(t, certFile, keyFile, "second.example")
	if err := s.ReloadCertificate(t.Context()); err != nil {
		t.Fatalf("ReloadCertificate: %v", err)
	}
	if !serves(t, addr, second) || serves(t, addr, first) {
		t.Error("a new handshake after the reload is not served the renewed certificate")
	}
	if got := publishedPin(t, s); got != second {
		t.Errorf("published pin %s after the reload, want the renewed %s", got, second)
	}
	if got := s.tlsFingerprintForResponse(); got != second {
		t.Errorf("/__version fingerprint %s, want the renewed %s", got, second)
	}
}

// The lower version of a simulated service does not reach NIAC's own web server.
func TestWebServerSpeaksTLS13(t *testing.T) {
	d := startOperatorPairDaemon(t)
	client := httpserver.PinnedClientConfig(d.first)
	client.MaxVersion = tls.VersionTLS13
	conn, err := (&tls.Dialer{Config: client}).DialContext(t.Context(), "tcp", d.s.BoundAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	encrypted, ok := conn.(*tls.Conn)
	if !ok {
		t.Fatalf("connection is a %T", conn)
	}
	if got := encrypted.ConnectionState().Version; got != tls.VersionTLS13 {
		t.Errorf("%s, want TLS 1.3", tls.VersionName(got))
	}
}

// A pair the listener picks up on its own, from its file poll, moves the
// published pin too.
func TestCLIPinFollowsACertificateTheListenerReloadedItself(t *testing.T) {
	d := startOperatorPairDaemon(t)
	s, certFile, keyFile := d.s, d.certFile, d.keyFile
	second := writePair(t, certFile, keyFile, "second.example")
	// Stands in for the poll: the listener reloads without the server asking.
	if err := s.listener.Load().Reload(); err != nil {
		t.Fatal(err)
	}
	s.followServedCertificate(t.Context())
	if got := publishedPin(t, s); got != second {
		t.Errorf("published pin %s, want the reloaded %s", got, second)
	}
}

// A broken renewal keeps the previous pair serving and the pin on it.
func TestBrokenRenewalKeepsThePreviousCertificate(t *testing.T) {
	d := startOperatorPairDaemon(t)
	s, certFile, first := d.s, d.certFile, d.first
	if err := os.WriteFile(certFile, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.ReloadCertificate(t.Context()); err == nil {
		t.Fatal("ReloadCertificate accepted a broken pair")
	}
	if !serves(t, s.BoundAddr(), first) {
		t.Error("the previous certificate is not served after a broken renewal")
	}
	if got := publishedPin(t, s); got != first {
		t.Errorf("published pin %s after a broken renewal, want the previous %s", got, first)
	}
}

func TestReloadCertificateWithoutAListener(t *testing.T) {
	s := NewServer(ServerConfig{})
	if err := s.ReloadCertificate(t.Context()); err == nil {
		t.Fatal("ReloadCertificate succeeded with no listener")
	}
}
