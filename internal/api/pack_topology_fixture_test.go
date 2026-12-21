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

var updatePackTopologies = flag.Bool("update-pack-topologies", false,
	"rewrite the pack topologies the browser E2E suite lays out")

const packTopologyDir = "../../ui/e2e/fixtures/pack-topologies"

// The topology E2E spec opens every scenario pack on the canvas, from the
// response this package serves for it. `.generated.json` keeps Biome from
// reformatting them away from what this test writes. The fixtures are that response, so a
// pack or topology change that the canvas would see fails here until they are
// regenerated:
//
//	go test ./internal/api -run TestPackTopologyFixtures -update-pack-topologies
func TestPackTopologyFixtures(t *testing.T) {
	packs := scenario.Packs()
	if *updatePackTopologies {
		if err := os.MkdirAll(packTopologyDir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]bool{}
	for _, pack := range packs {
		file := pack.ID + ".generated.json"
		want[file] = true
		t.Run(pack.ID, func(t *testing.T) {
			result, err := scenario.Generate(pack.Request)
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(newTopologyResponse(result.Config, topology.Build(result.Config)))
			if err != nil {
				t.Fatal(err)
			}
			body = append(body, '\n')
			path := filepath.Join(packTopologyDir, file)
			if *updatePackTopologies {
				if err := os.WriteFile(path, body, 0o600); err != nil {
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
