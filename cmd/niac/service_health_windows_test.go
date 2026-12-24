//go:build windows

package main

import (
	"io"
	"os"
	"testing"
	"time"
)

// The updater keeps a new release only if it finds the service that runs it. Both
// sides are the real ones here: the installed service, which CI starts, and the
// question the update verb asks. Each had a data directory of its own
// (niac-go#3798), so on Windows the updater never found the service.
func TestTheUpdaterFindsTheRunningService(t *testing.T) {
	version := os.Getenv("NIAC_TEST_SERVICE_VERSION")
	if version == "" {
		t.Skip("set NIAC_TEST_SERVICE_VERSION to the version the installed service runs")
	}
	t.Setenv("NIAC_LIBRARY_ROOT", "") // TestMain sets it, and an updater does not have it
	dataDir := adminDataDir()
	trust, err := dataDirTrust(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	ask := updateCLI(io.Discard, versionInfo{version: version}, dataDir, trust).DaemonHealth
	for end := time.Now().Add(time.Minute); ; time.Sleep(time.Second) {
		if err = ask(t.Context(), version); err == nil {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the updater looks for the service in %s: %v", dataDir, err)
		}
	}
}
