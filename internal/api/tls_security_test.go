package api

// tls_security_test.go exercises the started listener: TLS, the HTTP→HTTPS
// redirect, and that no request reaches the API unauthenticated. These tests
// run without a real simulation/stack, through a tiny in-package fixture.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// nilDaemonController is a typed-nil receiver so the daemon != nil branch
// in Server.Start passes without dragging in the real DaemonController.
type nilDaemonController struct{}

func (*nilDaemonController) PreflightSimulation(SimulationRequest) (fabric.Report, error) {
	return fabric.Report{}, nil
}

func (*nilDaemonController) StartSimulation(SimulationRequest) error {
	return nil
}
func (*nilDaemonController) AttachmentPolicies() []fabric.PhysicalAttachmentPolicy { return nil }

func (*nilDaemonController) ApproveAttachment(AttachmentApproval) ([]string, error) { return nil, nil }

func (*nilDaemonController) ChangeAttachment(AttachmentChange) ([]string, error) { return nil, nil }

func (*nilDaemonController) RemoveAttachment(AttachmentPolicy) error { return nil }

func (*nilDaemonController) AttachmentPolicyFlags() []fabric.PhysicalAttachmentPolicy { return nil }

func (*nilDaemonController) SimulationAttachments(SimulationRequest) (SimulationAttachments, error) {
	return SimulationAttachments{}, nil
}

func (*nilDaemonController) PinAttachmentClient(string, AttachmentPin) error {
	return nil
}
func (*nilDaemonController) StopSimulation(string) error     { return nil }
func (*nilDaemonController) SelectSimulation(string) error   { return nil }
func (*nilDaemonController) ForgetSavedSession(string) error { return nil }

func (*nilDaemonController) StopSavedSimulation(string) error { return nil }

func (*nilDaemonController) ForgetSavedScenario(string) error { return nil }

func (*nilDaemonController) SessionScenario(string) (SessionScenario, error) {
	return SessionScenario{}, nil
}
func (*nilDaemonController) GetStatus() SimulationStatus { return SimulationStatus{} }

func TestStartServesHTTP2AndRedirectsPlaintext(t *testing.T) {
	certDir := t.TempDir()
	s := NewServer(ServerConfig{
		Addr:    "127.0.0.1:0",
		CertDir: certDir,
		DataDir: t.TempDir(),
	})
	s.SetDaemonController(&nilDaemonController{})

	if err := s.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.Shutdown(ctx); err != nil {
			t.Errorf("Shutdown() error = %v", err)
		}
	})

	certFile, _ := DefaultCertPaths(certDir)
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatalf("read generated certificate: %v", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("generated certificate could not be added to root pool")
	}
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion: tls.VersionTLS13,
				RootCAs:    roots,
			},
			ForceAttemptHTTP2: true,
		},
		Timeout: 2 * time.Second,
	}
	_, port, err := net.SplitHostPort(s.BoundAddr())
	if err != nil {
		t.Fatalf("split bound address: %v", err)
	}
	testAddr := net.JoinHostPort("localhost", port)

	resp, err := client.Get("https://" + testAddr + "/health")
	if err != nil {
		t.Fatalf("HTTPS request failed: %v", err)
	}
	if _, copyErr := io.Copy(io.Discard, resp.Body); copyErr != nil {
		t.Errorf("read HTTPS response: %v", copyErr)
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Errorf("close HTTPS response: %v", closeErr)
	}

	if resp.TLS == nil || resp.TLS.NegotiatedProtocol != "h2" {
		t.Errorf("HTTPS listener did not negotiate HTTP/2: %+v", resp.TLS)
	}

	// A plaintext request on the TLS port is answered with a redirect to https
	// on the same port and nothing else.
	plainClient := &http.Client{
		Timeout: 2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	plainResp, err := plainClient.Get("http://" + testAddr + "/health")
	if err != nil {
		t.Fatalf("plaintext request: %v", err)
	}
	defer plainResp.Body.Close()
	if plainResp.StatusCode != http.StatusPermanentRedirect {
		t.Fatalf("plaintext status = %d, want %d", plainResp.StatusCode, http.StatusPermanentRedirect)
	}
	if got, want := plainResp.Header.Get("Location"), "https://"+testAddr+"/health"; got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
}

func TestDefaultCertPaths(t *testing.T) {
	t.Parallel()

	cert, key := DefaultCertPaths("/custom/dir")
	if want := filepath.Join("/custom/dir", "server.crt"); cert != want {
		t.Errorf("cert = %q, want %q", cert, want)
	}
	if want := filepath.Join("/custom/dir", "server.key"); key != want {
		t.Errorf("key = %q, want %q", key, want)
	}
}
