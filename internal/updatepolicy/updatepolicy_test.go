// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// StartTrigger runs the task by name, so the installer must register that
// same name.
func TestInstallerRegistersTheUpdateTask(t *testing.T) {
	script, err := os.ReadFile("../../deploy/windows/install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	want := `$UpdateTaskName = "` + updatepolicy.WindowsUpdateTask + `"`
	if !strings.Contains(string(script), want) {
		t.Fatalf("install.ps1 does not set %s", want)
	}
}
