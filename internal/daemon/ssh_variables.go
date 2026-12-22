package daemon

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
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

func sshVariableFindings(root string) map[string]string {
	findings := map[string]string{}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return findings // most installs lack most of these directories
	}
	defer func() { _ = dir.Close() }()
	_ = fs.WalkDir(dir.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		ext := strings.ToLower(filepath.Ext(path))
		if err != nil || !entry.Type().IsRegular() || (ext != ".yaml" && ext != ".yml") {
			return nil //nolint:nilerr // the migration has already reported what cannot be read
		}
		content, readErr := dir.ReadFile(path)
		if readErr != nil || !bytes.Contains(content, []byte("password_env")) {
			return nil //nolint:nilerr // as above
		}
		scenario, parseErr := converter.ParseYAMLConfig(content)
		if parseErr != nil {
			return nil //nolint:nilerr // a scenario that does not parse says so where it is used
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
		if len(devices) > 0 {
			findings[filepath.Join(root, path)] = strings.Join(devices, "; ")
		}

		return nil
	})

	return findings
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
