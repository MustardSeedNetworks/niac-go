package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

// An upgrade from a release that shipped home-network, modern-hospital or
// captured-pair finds the library copies it made (D-NIAC-85). Those copies
// are backed up and removed; the operator's own scenarios, a current
// built-in's copy and a link are left alone.
func TestStartRemovesRetiredLibraryCopies(t *testing.T) {
	libraryRoot, dataDir := t.TempDir(), t.TempDir()
	t.Setenv("NIAC_LIBRARY_ROOT", libraryRoot)
	t.Setenv("NIAC_CONFIGS_DIR", t.TempDir())
	networks := filepath.Join(libraryRoot, string(library.KindNetworks))

	retired := []string{"home-network.yaml", "modern-hospital.yaml", "captured-pair.yml"}
	kept := []string{"clinic.yaml", "hospital.yaml", "home-network-copy.yaml"}
	for _, name := range append(append([]string{}, retired...), kept...) {
		writeScenario(t, filepath.Join(networks, name), "devices: []\n")
	}
	target := filepath.Join(t.TempDir(), "elsewhere.yaml")
	writeScenario(t, target, "devices: []\n")
	link := filepath.Join(networks, "test-lab.yaml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	d := &Daemon{cfg: Config{DataDir: dataDir}}
	d.migrateSavedScenarios()

	for _, name := range retired {
		if _, err := os.Lstat(filepath.Join(networks, name)); !os.IsNotExist(err) {
			t.Errorf("retired library copy %s is still there (err %v)", name, err)
		}
	}
	for _, name := range kept {
		if _, err := os.Stat(filepath.Join(networks, name)); err != nil {
			t.Errorf("%s was removed: %v", name, err)
		}
	}
	if _, err := os.Lstat(link); err != nil {
		t.Errorf("a link named like a retired scenario was removed: %v", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("the link's target was removed: %v", err)
	}

	backups, err := filepath.Glob(filepath.Join(dataDir, "migration-backup", "*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %v, %v; want one", backups, err)
	}
	for _, name := range retired {
		absolute, _ := filepath.Abs(filepath.Join(networks, name))
		saved := filepath.Join(backups[0], strings.TrimLeft(absolute, `/\`))
		if data, readErr := os.ReadFile(saved); readErr != nil || string(data) != "devices: []\n" {
			t.Errorf("backup of %s = %q, %v", name, data, readErr)
		}
	}

	// Nothing is left to remove, so a second start backs nothing up.
	d.migrateSavedScenarios()
	if again, _ := filepath.Glob(filepath.Join(dataDir, "migration-backup", "*")); len(again) != 1 {
		t.Fatalf("a second start wrote another backup: %v", again)
	}
}
