// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update/updatetest"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// An in-place update moves a real MSI install to the next version and back. CI
// builds the two packages (windows-service in ci.yml).
func TestUpdateReplacesTheInstalledPackage(t *testing.T) {
	older, newer := os.Getenv("NIAC_TEST_MSI_OLDER"), os.Getenv("NIAC_TEST_MSI_NEWER")
	if older == "" || newer == "" {
		t.Skip("set NIAC_TEST_MSI_OLDER (0.0.1) and NIAC_TEST_MSI_NEWER (0.0.2)")
	}
	updatetest.MSI{
		Product:      updatepolicy.Product(),
		ProductName:  "NiAC",
		Task:         updatepolicy.WindowsUpdateTask,
		Older:        older,
		OlderVersion: "0.0.1",
		Newer:        newer,
		NewerVersion: "0.0.2",
	}.Run(t)
}
