// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// scriptCommand matches a call of the installed binary in a package script or a
// systemd unit, outside comments, with its first two arguments.
var scriptCommand = regexp.MustCompile(
	`(?m)^[^#\n]*(?:"\$\{?BINARY\}?"|"?(?:\$\{?INSTALL_DIR\}?|/usr/bin|/usr/local/niac)/niac"?) +([a-z][a-z-]*)(?: +([a-z-]+))?`,
)

// An update holds the data while the package manager runs these, so a command
// that takes the same hold would be refused and fail the update.
func TestPackageScriptsNeedNoHold(t *testing.T) {
	free := []string{
		"daemon", "update", "install-ca", "open", "attachment-policy record-approval", "setup link", "setup reset",
	}
	calls := 0
	err := filepath.WalkDir(filepath.Join("..", "..", "deploy"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		script, err := os.ReadFile(path)
		for _, call := range scriptCommand.FindAllStringSubmatch(string(script), -1) {
			if strings.Contains(call[0], "echo ") {
				continue // tells the person at the terminal what to run
			}
			calls++
			if !slices.Contains(free, call[1]) && !slices.Contains(free, call[1]+" "+call[2]) {
				t.Errorf("%s runs %q: if it takes no hold on the data, add it to the list here", path, call[0])
			}
		}

		return err
	})
	if err != nil || calls < 10 {
		t.Errorf("%d calls found, %v: does the pattern still match them?", calls, err)
	}
}
