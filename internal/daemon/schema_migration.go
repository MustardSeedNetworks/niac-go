package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/scenarioroots"
	"github.com/MustardSeedNetworks/niac-go/internal/schemamigrate"
)

// migrateSavedScenarios brings every scenario the operator saved under an
// earlier release up to the current schema before anything loads one: the
// library and the configs directories, which also hold the inline scenario
// each saved running session restarts from. Originals go below
// <data dir>/migration-backup/<UTC time>, as do the library copies of
// scenarios no release ships any more, which it removes first.
//
// Start runs it before the library opens or recovery restarts anything from
// disk, and keeps each file's failure in unmigrated for the recovery
// card. A failure is logged, not fatal: the daemon still serves, and the file that
// could not be migrated reports its own load error where the operator uses it.
func (d *Daemon) migrateSavedScenarios() {
	dataDir := d.cfg.DataDir
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	backupDir := filepath.Join(dataDir, "migration-backup", time.Now().UTC().Format("20060102T150405Z"))

	removeRetiredNetworks(backupDir)

	failures := map[string]error{}
	for _, root := range savedScenarioRoots() {
		result, err := schemamigrate.Tree(root, backupDir)
		for _, path := range result.Migrated {
			logging.Infof("Migrated %s to the current scenario schema; the original is under %s", path, backupDir)
		}
		for path, failure := range result.Failed {
			logging.Warningf("Could not migrate %s to the current scenario schema; it is unchanged: %v", path, failure)
			failures[canonicalPath(path)] = failure
		}
		if err != nil {
			logging.Warningf("Could not read the saved scenarios under %s: %v", root, err)
		}
	}
	d.mu.Lock()
	d.unmigrated = failures
	d.mu.Unlock()
}

// migrationHint explains a saved session that did not restart because the
// upgrade could not migrate its scenario, and what to do about it.
func (d *Daemon) migrationHint(configPath string) string {
	failure, ok := d.unmigrated[canonicalPath(configPath)]
	if !ok {
		return ""
	}
	return fmt.Sprintf(" The upgrade could not migrate this saved scenario (%v), so the file is as the "+
		"earlier release left it. Edit %s to the current schema (docs/BREAKING_CHANGES.md lists each "+
		"change), then start it again.", failure, configPath)
}

// savedScenarioRoots is every directory a saved scenario can be in. The
// working-directory-relative "configs" and the binary's own examples are not
// the operator's files.
func savedScenarioRoots() []string {
	roots := []string{libraryroot.Default()}
	if custom := os.Getenv("NIAC_CONFIGS_DIR"); custom != "" {
		return append(roots, custom)
	}
	roots = append(roots, "/var/lib/niac/configs")
	if home, ok := scenarioroots.HomeConfigs(); ok {
		roots = append(roots, home)
	}
	return roots
}

// canonicalPath is path with symbolic links resolved, so a session's recorded
// config path matches the path the migration walked to.
func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	if absolute, err := filepath.Abs(path); err == nil {
		return absolute
	}
	return path
}
