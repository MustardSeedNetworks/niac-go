package daemon

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// The shortcut must say what loading the generated pack would say.
func TestPackAttachmentsMatchTheGeneratedPack(t *testing.T) {
	exampleTestHost(t)
	d := newExampleTestDaemon(t)
	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			req := api.SimulationRequest{ScenarioName: pack.ID, Interface: exampleTestInterface}
			fast, ok := packAttachments(req)
			if !ok {
				t.Fatalf("packAttachments(%s) did not answer", pack.ID)
			}
			cfg, _, err := loadValidSimulationConfig(d.resolveExampleRequest(req))
			if err != nil {
				t.Fatalf("load %s: %v", pack.ID, err)
			}
			var generated []string
			for _, attachment := range cfg.Attachments {
				generated = append(generated, attachment.Name)
			}
			if !slices.Equal(fast.Attachments, generated) || !fast.Routed {
				t.Errorf("shortcut = %+v, generated pack declares routed with %v", fast, generated)
			}
		})
	}
}

func TestPackAttachmentsLeaveEverythingElseToTheLoad(t *testing.T) {
	library := exampleTestHost(t)
	shadow := filepath.Join(library, "networks", "hospital.yaml")
	if err := os.WriteFile(shadow, []byte("devices: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for label, req := range map[string]api.SimulationRequest{
		"a template example":           {ScenarioName: "basic-network"},
		"a library file over the pack": {ScenarioName: "hospital"},
		"inline data":                  {ConfigData: "devices: []\n"},
		"a path":                       {ConfigPath: "/etc/hospital.yaml"},
	} {
		t.Run(label, func(t *testing.T) {
			if _, ok := packAttachments(req); ok {
				t.Errorf("packAttachments(%+v) answered; want the ordinary load", req)
			}
		})
	}
}
