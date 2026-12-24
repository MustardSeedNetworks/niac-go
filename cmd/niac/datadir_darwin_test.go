package main

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/hostservice"
)

// Only the job in com.niac.plist is held to the package's data directory.
func TestTheLaunchdJobKeepsToThePackagesDataDirectory(t *testing.T) {
	isolateDataDir(t)
	t.Setenv("XPC_SERVICE_NAME", "com.niac")
	err := runDaemon(&daemonOptions{}, versionInfo{})
	if !errors.Is(err, hostservice.ErrMovedData) || exitCodeForError(err) != 0 {
		t.Errorf(
			"the service on a directory of its own = %v, status %d, want it refused with 0",
			err,
			exitCodeForError(err),
		)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(t.TempDir()), "*", "*")); len(left) != 0 {
		t.Errorf("the refusal left %q", left)
	}
	t.Setenv("XPC_SERVICE_NAME", "application.com.apple.Terminal.1")
	if err = checkServiceDataDir(); err != nil {
		t.Errorf("run by hand: %v", err)
	}
}
