package support_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// What an undone release logged is for an administrator on this host alone, and
// it lies in the data directory, beside the files a bundle is made from.
func TestBundleLeavesOutWhatAnUndoneReleaseLogged(t *testing.T) {
	const logged = "what an undone release logged"
	configPath, logPath := writeBundleFixture(t)
	for _, name := range update.NeverExported() {
		if err := os.WriteFile(filepath.Join(filepath.Dir(configPath), name), []byte(logged), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	var archive bytes.Buffer
	if err := support.WriteBundle(
		support.BundleOptions{Configs: []string{configPath}, LogFile: openLog(t, logPath)},
		&archive,
	); err != nil {
		t.Fatalf("WriteBundle: %v", err)
	}
	for name, content := range archiveEntries(t, archive.Bytes()) {
		if strings.Contains(content, logged) {
			t.Errorf("%s carries what an undone release logged", name)
		}
	}
}
