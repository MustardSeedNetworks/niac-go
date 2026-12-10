package daemon

import (
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/schemamigrate"
)

// migrateSavedScenarios brings every scenario the operator saved under an
// earlier release up to the current schema before anything loads one: the
// library and the configs directories, which also hold the inline scenario
// each saved running session restarts from. Originals go below
// <data dir>/migration-backup/<UTC time>.
//
// A failure is logged, not fatal: the daemon still serves, and the file that
// could not be migrated reports its own load error where the operator uses it.
func (d *Daemon) migrateSavedScenarios() {
	dataDir := d.cfg.DataDir
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	backupDir := filepath.Join(dataDir, "migration-backup", time.Now().UTC().Format("20060102T150405Z"))

	for _, root := range savedScenarioRoots() {
		migrated, err := schemamigrate.Tree(root, backupDir)
		for _, path := range migrated {
			logging.Infof("Migrated %s to the current scenario schema; the original is under %s", path, backupDir)
		}
		if err != nil {
			logging.Warningf("Could not migrate the scenarios under %s: %v", root, err)
		}
	}
}

// savedScenarioRoots is every directory a saved scenario can be in. The
// working-directory-relative "configs" and the binary's own examples are not
// the operator's files.
func savedScenarioRoots() []string {
	roots := []string{library.DefaultRoot()}
	if custom := os.Getenv("NIAC_CONFIGS_DIR"); custom != "" {
		return append(roots, custom)
	}
	return append(roots, "/var/lib/niac/configs", os.ExpandEnv("$HOME/.niac/configs"))
}
