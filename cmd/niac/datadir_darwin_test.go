package main

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/hostservice"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

// Only the job in com.niac.plist is held to the package's data directory.
func TestTheLaunchdJobKeepsToThePackagesDataDirectory(t *testing.T) {
	isolateDataDir(t)
	t.Setenv("XPC_SERVICE_NAME", "com.niac")
	installed := func(string) bool { return true } // not on a machine that only runs tests
	err := needsOperator(packagedService(installed).CheckDataDir(daemon.DefaultDataDir()))
	if !errors.Is(err, hostservice.ErrMovedData) || exitCodeForError(err) != 0 {
		t.Errorf("the service on a directory of its own = %v, status %d, want it refused with 0",
			err, exitCodeForError(err))
	}
	t.Setenv("XPC_SERVICE_NAME", "application.com.apple.Terminal.1")
	if err = packagedService(installed).CheckDataDir(daemon.DefaultDataDir()); err != nil {
		t.Errorf("run by hand: %v", err)
	}
}
