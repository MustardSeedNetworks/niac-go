// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// startLoopbackDaemon starts a real listener with no API token configured and
// returns it with a client that trusts its certificate.
func startLoopbackDaemon(t *testing.T, addr string) (*Server, string, *http.Client) {
	t.Helper()
	certDir, dataDir := t.TempDir(), t.TempDir()
	s := NewServer(ServerConfig{Addr: addr, CertDir: certDir, DataDir: dataDir})
	s.SetDaemonController(&nilDaemonController{})
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	certFile, _ := DefaultCertPaths(certDir)
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(certPEM)
	client := &http.Client{
		Timeout: 2 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "localhost"},
		},
	}
	return s, dataDir, client
}

func getStatus(t *testing.T, client *http.Client, url, bearer string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// There is no tokenless mode any more: a loopback daemon with no API token
// refuses every unauthenticated API request, and the local CLI credential it
// publishes is admin.
func TestLoopbackDaemonHasNoUnauthenticatedAccess(t *testing.T) {
	s, dataDir, client := startLoopbackDaemon(t, "127.0.0.1:0")
	base := "https://" + s.BoundAddr()

	if got := getStatus(t, client, base+"/api/v1/auth/scope", ""); got != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /api/v1/auth/scope = %d, want 401", got)
	}
	if got := getStatus(t, client, base+"/api/v1/setup/status", ""); got != http.StatusOK {
		t.Fatalf("setup status = %d, want 200 (public)", got)
	}

	path := CLITokenPath(dataDir)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the CLI credential: %v", err)
	}
	if runtime.GOOS != "windows" {
		if fi, statErr := os.Stat(path); statErr != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("CLI credential mode = %v, %v; want 0600", fi, statErr)
		}
	}
	if got := getStatus(t, client, base+"/api/v1/auth/scope", strings.TrimSpace(string(b))); got != http.StatusOK {
		t.Fatalf("CLI credential = %d, want 200", got)
	}
	if got := getStatus(t, client, base+"/api/v1/auth/scope", "not-the-credential"); got != http.StatusUnauthorized {
		t.Fatalf("wrong bearer = %d, want 401", got)
	}

	client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("CLI credential survived shutdown: %v", err)
	}
}

// A routable bind no longer needs an API token to start: the unclaimed daemon
// is protected by the setup code, and every API route by a sign-in or a token.
// Its loopback side still refuses a rebinding Host: the guard keys on the
// address the connection reached, not on the bind address.
func TestWildcardDaemonGuardsItsLoopbackSide(t *testing.T) {
	s, _, client := startLoopbackDaemon(t, "0.0.0.0:0")
	_, port, err := net.SplitHostPort(s.BoundAddr())
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]int{
		net.JoinHostPort("localhost", port):        http.StatusOK,
		net.JoinHostPort("attacker.example", port): http.StatusForbidden,
	} {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet,
			"https://"+net.JoinHostPort("127.0.0.1", port)+"/health/live", nil)
		if reqErr != nil {
			t.Fatal(reqErr)
		}
		req.Host = host
		resp, doErr := client.Do(req)
		if doErr != nil {
			t.Fatal(doErr)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Host %q on 127.0.0.1: got %d, want %d", host, resp.StatusCode, want)
		}
	}
	client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = s.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

// A configured token file that does not load stops the daemon on any bind;
// it never starts without the tokens the operator asked for.
func TestStartRefusesAnUnloadableTokenFile(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "0.0.0.0:0"} {
		t.Run(addr, func(t *testing.T) {
			s := NewServer(ServerConfig{
				Addr:      addr,
				CertDir:   t.TempDir(),
				DataDir:   t.TempDir(),
				TokenFile: filepath.Join(t.TempDir(), "missing-tokens.json"),
			})
			s.SetDaemonController(&nilDaemonController{})
			err := s.Start()
			if err == nil || !strings.Contains(err.Error(), "API token file") {
				t.Fatalf("Start = %v, want the token file error", err)
			}
			if s.BoundAddr() != "" {
				t.Fatalf("a listener was bound at %s despite the error", s.BoundAddr())
			}
		})
	}
}
