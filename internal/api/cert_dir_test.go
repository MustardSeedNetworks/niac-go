package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
)

// roots' listener refuses a relative certificate directory, but "certs" under
// the working directory is the default off Windows, which a developer running
// the daemon from a checkout relies on. The test names it, so that it cannot
// reach an installed service's directory.
func TestStartTakesARelativeCertDir(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(CertDirEnv, "certs")
	s := NewServer(ServerConfig{Addr: "127.0.0.1:0", DataDir: t.TempDir()})
	s.SetDaemonController(&nilDaemonController{})

	if err := s.Start(); err != nil {
		t.Fatalf("Start() with a relative certificate directory: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.Shutdown(ctx)
	})

	if _, err := os.Stat(filepath.Join("certs", httpserver.DefaultCertFileName)); err != nil {
		t.Fatalf("the certificate was not written under ./certs: %v", err)
	}
}
