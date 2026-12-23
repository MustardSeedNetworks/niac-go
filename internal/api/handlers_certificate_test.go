// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"
)

func certificateServer(t *testing.T) (*Server, *x509.Certificate) {
	t.Helper()
	dir := t.TempDir()
	certPath, keyPath := DefaultCertPaths(dir)
	_, err := httpserver.EnsureCertificate(slog.New(slog.DiscardHandler), certPath, keyPath, ServerCertOptions())
	if err != nil {
		t.Fatal(err)
	}
	cert, err := truststore.ValidateCertFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := newTestServer(t)
	server.cfg.CertDir = dir
	return server, cert
}

func downloadCertificate(t *testing.T, server *Server, query string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	server.handleCertificateDownload(rec, httptest.NewRequest(http.MethodGet, "/api/v1/certificate"+query, nil))
	return rec
}

func TestCertificateDownload(t *testing.T) {
	server, cert := certificateServer(t)
	tests := []struct {
		query, contentType, fileName string
		holds                        func([]byte) bool
	}{
		{"?format=crt", "application/x-x509-ca-cert", "niac.crt", func(b []byte) bool {
			block, _ := pem.Decode(b)
			return block != nil && bytes.Equal(block.Bytes, cert.Raw)
		}},
		{"?format=macos", "application/x-apple-aspen-config", "niac.mobileconfig", func(b []byte) bool {
			return bytes.Contains(b, []byte("com.apple.security.root"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			rec := downloadCertificate(t, server, tt.query)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d: %s", rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Content-Type"); got != tt.contentType {
				t.Errorf("Content-Type = %q, want %q", got, tt.contentType)
			}
			if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, tt.fileName) {
				t.Errorf("Content-Disposition = %q, want attachment %s", got, tt.fileName)
			}
			if !tt.holds(rec.Body.Bytes()) {
				t.Errorf("body does not hold the certificate to trust:\n%s", rec.Body)
			}
		})
	}
}

func TestCertificateDownloadRefusals(t *testing.T) {
	t.Run("unknown format", func(t *testing.T) {
		server, _ := certificateServer(t)
		rec := downloadCertificate(t, server, "?format=pfx")
		if body := decodeAPIError(t, rec); rec.Code != http.StatusBadRequest || body.Code != apierr.InvalidInput {
			t.Fatalf("%d %+v", rec.Code, body)
		}
	})
	t.Run("an operator's own certificate is not offered as a root", func(t *testing.T) {
		server, _ := certificateServer(t)
		pair, err := httpserver.SelfSignedCertificate(httpserver.CertOptions{CommonName: "intranet.example"})
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		server.cfg.CertFile, server.cfg.KeyFile = filepath.Join(dir, "op.crt"), filepath.Join(dir, "op.key")
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})
		if err = os.WriteFile(server.cfg.CertFile, pemBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		rec := downloadCertificate(t, server, "?format=crt")
		body := decodeAPIError(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || body.Code != apierr.Precondition || body.Hint == "" {
			t.Fatalf("%d %+v", rec.Code, body)
		}
	})
}

func TestCertificateRoutePolicy(t *testing.T) {
	policy := fetchRouteManifest(t)["/api/v1/certificate"]
	if policy.Auth || !policy.RateLimited {
		t.Fatalf("route policy = %+v, want public and rate limited", policy)
	}
}
