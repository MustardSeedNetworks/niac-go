// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// StartTrigger runs the task by name, and the update recognises an MSI install
// by its upgrade code and folder, so the MSI must be built with the same ones,
// in CI and in the release.
func TestInstallerMatchesThePolicy(t *testing.T) {
	pkg := updatepolicy.Product().WindowsPackage
	wants := []string{
		"update-task-name: " + updatepolicy.WindowsUpdateTask + "\n",
		"upgrade-code: " + pkg.UpgradeCode + "\n",
		"install-dir-name: " + pkg.InstallDir + "\n",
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
