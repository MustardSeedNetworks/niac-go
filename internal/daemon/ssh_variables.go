package daemon

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/scenarioroots"
)

// warnSSHVariables names every saved scenario that takes an SSH password from a
// variable NIAC no longer reads. Such a scenario does not load, and NIAC cannot
// rename a variable of the host for it. The others are not affected.
func warnSSHVariables() {
	for _, root := range savedScenarioRoots() {
		for path, finding := range sshVariableFindings(root) {
			logging.Warningf("Scenario %s cannot start until it is changed: %s", path, finding)
		}
	}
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

func sshVariableFindings(root string) map[string]string {
	findings := map[string]string{}
	dir, err := os.OpenRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		return findings // most installs lack most of these directories
	}
	if err != nil {
		logUnchecked(root, err)
		return findings
	}
	defer func() { _ = dir.Close() }()

	for _, name := range scenarioFiles(root, dir) {
		path := filepath.Join(root, name)
		devices, checkErr := devicesWithOldSSHVariable(dir, name)
		if checkErr != nil {
			logUnchecked(path, checkErr)
		}
		if len(devices) > 0 {
			findings[path] = strings.Join(devices, "; ")
		}
	}

	return findings
}

func logUnchecked(path string, err error) {
	logging.Warningf("Could not check %s for SSH variables to change: %v", path, err)
}

// scenarioFiles lists the YAML files below root, logging what it cannot list.
func scenarioFiles(root string, dir *os.Root) []string {
	var names []string
	err := fs.WalkDir(dir.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			logUnchecked(filepath.Join(root, name), err)
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if entry.Type().IsRegular() && (ext == ".yaml" || ext == ".yml") {
			names = append(names, name)
		}
		return nil
	})
	if err != nil {
		logUnchecked(root, err)
	}

	return names
}

// devicesWithOldSSHVariable says, for each device of a scenario whose SSH
// variable is refused, what to change.
func devicesWithOldSSHVariable(dir *os.Root, name string) ([]string, error) {
	content, err := dir.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(content, []byte("password_env")) {
		return nil, nil
	}
	scenario, err := converter.ParseYAMLConfig(content)
	if err != nil {
		return nil, err
	}
	var devices []string
	eachScenarioDevice(scenario, func(device converter.Device) {
		if device.SSH == nil || device.SSH.PasswordEnv == "" {
			return
		}
		if checkErr := converter.CheckSSHEnv(device.SSH.PasswordEnv); checkErr != nil {
			devices = append(devices, "device "+device.Name+": "+checkErr.Error())
		}
	})

	return devices, nil
}

func eachScenarioDevice(scenario *converter.Config, visit func(converter.Device)) {
	for _, device := range scenario.Devices {
		visit(device)
	}
	for _, segment := range scenario.Segments {
		for _, device := range segment.Devices {
			visit(device)
		}
	}
}
