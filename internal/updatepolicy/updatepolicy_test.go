// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// StartTrigger runs the task by name, so the MSI must register that same
// name, in CI and in the release.
func TestInstallerRegistersTheUpdateTask(t *testing.T) {
	want := "update-task-name: " + updatepolicy.WindowsUpdateTask + "\n"
	for _, workflow := range []string{"ci.yml", "release.yml"} {
		raw, err := os.ReadFile("../../.github/workflows/" + workflow)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), want) {
			t.Fatalf("%s does not build the MSI with %q", workflow, want)
		}
	}
}
