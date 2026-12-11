package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/schemamigrate"
)

const (
	retiredRemoved = "no release ships it; start the hospital, campus, retail, manufacturing, " +
		"warehouse, service-provider or enterprise-scale pack instead"
	retiredFixture = "it is a test fixture now, not a shipped scenario"
)

// retiredNetworks are scenarios an earlier release shipped and copied into
// operators' libraries, mapped to why none ships now (D-NIAC-85). A library
// copy would keep offering one in the picker, so a start backs it up and
// removes it. A name here must never ship again: the step would delete the
// operator's copy of it on every start.
func retiredNetworks() map[string]string {
	return map[string]string{
		"home-network":      retiredRemoved,
		"small-office":      retiredRemoved,
		"iot-network":       retiredRemoved,
		"data-center":       retiredRemoved,
		"enterprise-campus": retiredRemoved,
		"test-lab":          retiredRemoved,
		"demo-multisite":    retiredRemoved,
		"modern-hospital":   "it was merged into the hospital pack",
		"captured-pair":     retiredFixture,
		"captured-switch":   retiredFixture,
		"resource-pressure": retiredFixture,
	}
}

// removeRetiredNetworks backs up and removes the library copy of each retired
// scenario. Only a regular file named exactly <name>.yaml or <name>.yml is
// touched; a failure is logged and leaves that file where it was.
func removeRetiredNetworks(backupDir string) {
	dir := filepath.Join(libraryroot.Default(), string(library.KindNetworks))
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		logging.Warningf("Could not check %s for retired scenarios: %v", dir, err)
		return
	}
	defer func() { _ = root.Close() }()

	for name, reason := range retiredNetworks() {
		for _, file := range []string{name + ".yaml", name + ".yml"} {
			removed, removeErr := removeRetiredNetwork(root, filepath.Join(dir, file), backupDir)
			switch {
			case removeErr != nil:
				logging.Warningf("Could not remove the retired scenario %s; it is unchanged: %v",
					filepath.Join(dir, file), removeErr)
			case removed:
				logging.Infof("Removed the retired scenario %s (%s); the original is under %s",
					filepath.Join(dir, file), reason, backupDir)
			}
		}
	}
}

// removeRetiredNetwork backs up and removes file in root, reporting whether
// there was one. path is file's full path, which names the backup.
func removeRetiredNetwork(root *os.Root, path, backupDir string) (bool, error) {
	file := filepath.Base(path)
	info, err := root.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("not a regular file (%s)", info.Mode().Type())
	}
	data, err := root.ReadFile(file)
	if err != nil {
		return false, err
	}
	if err = schemamigrate.Backup(path, data, info.Mode().Perm(), backupDir); err != nil {
		return false, err
	}
	return true, root.Remove(file)
}
