// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

func TestRequestRestartIsOneRequestUntilTaken(t *testing.T) {
	d, err := NewDaemon(Config{})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.RestartRequested():
		t.Fatal("a new daemon has no restart pending")
	default:
	}
	// A second click while the first is pending must neither block the
	// handler nor queue a second restart.
	d.RequestRestart()
	d.RequestRestart()
	<-d.RestartRequested()
	select {
	case <-d.RestartRequested():
		t.Fatal("two requests made two restarts")
	default:
	}
}

// A request that outlives the grace is cut and reported, and the storage still
// closes: a restart in the same process opens it again.
func TestShutdownPastItsGraceStillClosesTheStorage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "niac.db")
	d, err := NewDaemon(Config{
		ListenAddr:  "127.0.0.1:0",
		DataDir:     t.TempDir(),
		StoragePath: path,
		Version:     "test",
		CertDir:     filepath.Join(dir, "certs"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Start(); err != nil {
		t.Fatal(err)
	}

	certFile, _ := api.DefaultCertPaths(filepath.Join(dir, "certs"))
	certPEM, err := os.ReadFile(certFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(certPEM)
	dialer := tls.Dialer{Config: &tls.Config{
		MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "localhost",
	}}
	conn, err := dialer.DialContext(t.Context(), "tcp", d.BoundAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err = io.WriteString(conn, "POST /api/v1/auth/login HTTP/1.1\r\nHost: "+d.BoundAddr()+
		"\r\nContent-Type: application/json\r\nContent-Length: 100\r\nExpect: 100-continue\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	// The server answers 100 once the handler reads the body, which never comes.
	if line, readErr := bufio.NewReader(conn).ReadString('\n'); readErr != nil || line != "HTTP/1.1 100 Continue\r\n" {
		t.Fatalf("interim answer = %q, %v; want 100 Continue", line, readErr)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if err = d.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Shutdown = %v, want the grace's deadline", err)
	}
	reopened, err := storage.Open(path, 0)
	if err != nil {
		t.Fatalf("the storage is still held: %v", err)
	}
	_ = reopened.Close()
}
