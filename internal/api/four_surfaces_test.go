package api

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// TestFourSurfacesAgreeOnConfigDefects is P1b-4's acceptance in one place: the
// authoring surfaces (`niac validate`, library upload) and the runtime
// surfaces (preflight, start) reach the same compiler over the same file and
// therefore report the same findings.
//
// The surfaces are exercised through the one function each of them calls, not
// through four transports, because the transports are covered separately --
// what this pins is that they cannot drift apart again by calling different
// validators.
func TestFourSurfacesAgreeOnConfigDefects(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(routedScenarioWithFabricDefects))
	if err != nil {
		t.Fatalf("fixture no longer parses: %v", err)
	}

	// Authoring: no binding to speak of.
	authoring := detailFields(validateScenarioConfig(cfg))

	// Runtime: preflight and start both compile with the deployment binding.
	approved := fabric.Binding{
		Attachment: "tester", Interface: "eth0",
		Mode: fabric.ModeAccess, AccessVLAN: 100, PolicyApproved: true,
	}
	// A binding finding is about the deployment, which authoring never sees.
	var configDiagnostics []fabric.Diagnostic
	for _, diagnostic := range fabric.Compile(cfg, approved).Diagnostics {
		if !diagnostic.Code.IsBinding() {
			configDiagnostics = append(configDiagnostics, diagnostic)
		}
	}
	runtime := detailFields(diagnosticDetails(configDiagnostics))

	if len(authoring) == 0 {
		t.Fatal("fixture produced no findings; it no longer proves anything")
	}
	for _, field := range authoring {
		if !slices.Contains(runtime, field) {
			t.Fatalf("authoring reported %q, runtime did not (authoring %v, runtime %v)",
				field, authoring, runtime)
		}
	}
	for _, field := range runtime {
		if !slices.Contains(authoring, field) {
			t.Fatalf("runtime reported config finding %q, authoring did not (authoring %v, runtime %v)",
				field, authoring, runtime)
		}
	}
}
