// SPDX-License-Identifier: BUSL-1.1

//go:build !race

// The largest scenario takes minutes to generate under the race detector, which
// has nothing to add to a time limit.

package api

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// largestPack saves the shipped scenario with the most devices as a network and runs it.
func largestPack(t *testing.T, server *Server) string {
	t.Helper()
	entries, err := server.library.ListNetworks()
	if err != nil {
		t.Fatal(err)
	}
	largest := slices.MaxFunc(entries, func(a, b library.NetworkEntry) int {
		return cmp.Compare(a.DeviceCount, b.DeviceCount)
	})
	shipped, err := server.library.ReadNetwork(largest.Name)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("the largest shipped scenario is %s: %d devices, %d bytes",
		largest.Name, largest.DeviceCount, len(shipped.Content))
	cfg, err := config.LoadYAMLBytes([]byte(shipped.Content))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(server.library.SubDir(library.KindNetworks), "largest.yaml")
	if err = os.WriteFile(path, []byte(shipped.Content), 0o600); err != nil {
		t.Fatal(err)
	}
	server.UpdateSimulation(protocols.NewStack(nil, cfg, logging.NewDebugConfig(0)), cfg, path, "lo0", nil)

	return "/api/v1/library/networks/largest"
}

func within(t *testing.T, limit time.Duration, what string, do func()) time.Duration {
	t.Helper()
	start := time.Now()
	do()
	took := time.Since(start)
	t.Logf("%s took %v", what, took)
	if took > limit {
		t.Errorf("%s took %v, want at most %v", what, took, limit)
	}

	return took
}

// The limits are wide enough for a busy runner. Reading a page again is measured
// against the first read, because it must not hide the credentials again.
func TestReadOnlyTokenIsNotKeptWaiting(t *testing.T) {
	server := credentialServer(t)
	network := largestPack(t, server)
	handler := server.apiHandler()

	for _, path := range []string{network, "/api/v1/config"} {
		first := within(t, time.Minute, "the first read of "+path, func() { readAs(t, handler, viewerToken, path) })
		within(t, first, "three more", func() {
			for range 3 {
				readAs(t, handler, viewerToken, path)
			}
		})
	}
	within(t, 20*time.Second, "the device list", func() {
		readAs(t, handler, viewerToken, "/api/v1/config/devices?details=true")
	})

	mask := server.streamMask()
	frames := plantedFrames(t)
	const packets = 1000
	within(t, 10*time.Second, fmt.Sprintf("masking %d packets and log lines", packets), func() {
		for i := range packets {
			mask.Frame(frames[i%len(frames)], layers.LinkTypeEthernet)
			mask.Text("auth failed for plantedcommunity")
		}
	})
}
