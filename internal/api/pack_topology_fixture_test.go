package api

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/topology"
)

// updatePackTopologiesFlag is registered by the package's TestMain.
const updatePackTopologiesFlag = "update-pack-topologies"

const packTopologyDir = "../../ui/e2e/fixtures/pack-topologies"

// The topology E2E spec opens every scenario pack on the canvas, from the
// response this package serves for it. `.generated.json` keeps Biome from
// reformatting them away from what this test writes. The fixtures are that response, so a
// pack or topology change that the canvas would see fails here until they are
// regenerated:
//
//	go test ./internal/api -run TestPackTopologyFixtures -update-pack-topologies
func TestPackTopologyFixtures(t *testing.T) {
	update, _ := flag.Lookup(updatePackTopologiesFlag).Value.(flag.Getter).Get().(bool)
	if update {
		if err := os.MkdirAll(packTopologyDir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]bool{}
	for _, pack := range scenario.Packs() {
		file := pack.ID + ".generated.json"
		want[file] = true
		t.Run(pack.ID, func(t *testing.T) {
			checkPackTopology(t, pack.Request, filepath.Join(packTopologyDir, file), update)
		})
	}

	// A pack that is gone must not leave its fixture behind for the spec to open.
	entries, err := os.ReadDir(packTopologyDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !want[entry.Name()] {
			t.Errorf("%s has no pack; delete it", entry.Name())
		}
	}
}

// checkPackTopology compares the topology response for one pack with its
// fixture, or rewrites the fixture when update is set.
func checkPackTopology(t *testing.T, request scenario.Request, path string, update bool) {
	t.Helper()
	result, err := scenario.Generate(request)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(newTopologyResponse(result.Config, topology.Build(result.Config)))
	if err != nil {
		t.Fatal(err)
	}
	body = append(body, '\n')
	if update {
		if err = os.WriteFile(path, body, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v; regenerate with -update-pack-topologies", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("%s is stale; regenerate with -update-pack-topologies", path)
	}
}
