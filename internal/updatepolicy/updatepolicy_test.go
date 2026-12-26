// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// The service starts the task by name, and the update recognises an MSI install
// by its upgrade code and folder, so the MSI must be built with the same ones,
// in CI and in the release.
func TestInstallerMatchesThePolicy(t *testing.T) {
	pkg := updatepolicy.Product().WindowsPackage
	wants := []string{
		"update-task-name: " + updatepolicy.WindowsUpdateTask + "\n",
		"upgrade-code: " + pkg.UpgradeCode + "\n",
		"install-dir-name: " + pkg.InstallDir + "\n",
		"service-name: " + updatepolicy.Product().WindowsService + "\n",
	}
	for _, workflow := range []string{"ci.yml", "release.yml"} {
		raw, err := os.ReadFile("../../.github/workflows/" + workflow)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s does not build the MSI with %q", workflow, want)
			}
		}
	}
}

// An updater refuses a release without the provenance under the name roots
// gives, so the release workflow must upload it under that one.
func TestReleaseWorkflowNamesTheProvenance(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := updatepolicy.Product().Policy().ProvenanceAsset
	names := regexp.MustCompile(`[\w-]+\.intoto\.jsonl`).FindAllString(string(raw), -1)
	if len(names) == 0 {
		t.Error("release.yml uploads no provenance")
	}
	for _, name := range names {
		if name != want {
			t.Errorf("release.yml has the provenance as %s, and the updater looks for %s", name, want)
		}
	}
}
