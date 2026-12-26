// SPDX-License-Identifier: BUSL-1.1

package updatepolicy_test

import (
	"errors"
	"log/slog"
	"os"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// TestTheUpdaterOnThisHost asks the real system for what the package installs to
// start the updater. CI sets the answer to expect: "missing" or "ready".
func TestTheUpdaterOnThisHost(t *testing.T) {
	want := os.Getenv("NIAC_TEST_UPDATER")
	if want == "" {
		t.Skip("set NIAC_TEST_UPDATER to missing or ready")
	}
	err := update.NewStarter(updatepolicy.Product(), slog.New(slog.NewTextHandler(t.Output(), nil))).Check(t.Context())
	if want == "ready" {
		if err != nil {
			t.Fatalf("Check() = %v, want none", err)
		}
		return
	}
	name := map[string]string{
		"linux": "niac-update.path", "darwin": "com.niac.update", "windows": updatepolicy.WindowsUpdateTask,
	}[runtime.GOOS]
	down, ok := errors.AsType[*update.StarterError](err)
	if !ok || down.State != update.StarterMissing || down.Name != name {
		t.Fatalf("Check() = %v, want %s missing", err, name)
	}
}
