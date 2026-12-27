// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// removal is the package's removal script below a stand-in for this host's root, and
// the folder there in which the updater keeps its own.
type removal struct {
	root, script, updaterDir string
	keepData, purge          []string
}

func removalScript(t *testing.T) removal {
	t.Helper()
	if runtime.GOOS == "darwin" {
		root, script := macUninstall(t)
		must(t, os.Remove(filepath.Join(root, "bin/stat")))
		must(t, os.WriteFile(filepath.Join(root, "bin/security"), []byte("#!/bin/sh\nexit 0\n"), 0o700))
		return removal{root, script, filepath.Join(root, "usr/local"), nil, []string{"--purge"}}
	}
	root := t.TempDir()
	for _, dir := range []string{"bin", "var/lib/niac"} {
		must(t, os.MkdirAll(filepath.Join(root, dir), 0o700))
	}
	// The script deletes the account only if there is one.
	must(t, os.WriteFile(filepath.Join(root, "bin/getent"), []byte("#!/bin/sh\nexit 1\n"), 0o700))
	script := scriptBelow(t, root, "nfpm/postremove.sh", "/etc/", "/run/", "/usr/", "/var/")
	return removal{root, script, filepath.Join(root, "var/lib"), []string{"remove"}, []string{"purge"}}
}

// A purge deletes what the updater keeps beside the data, by its exact names, and
// nothing that is not root's own or not the updater's. A removal deletes none of it.
func TestRootCommandsPurgeDeletesWhatTheUpdaterKeeps(t *testing.T) {
	needRoot(t)
	r := removalScript(t)
	kept := []string{
		".niac-rollback", ".niac-updating", ".niac-update-ABCDEFGHIJKLMNOPQRSTUVWXYZ",
		".niac-update-replaced-data", ".niac-update-replaced-data.new",
	}
	const servicesOwn, link = ".niac-update-SERVICEZZZZZZZZZZZZZZZZZZZ", ".niac-update-LINKZZZZZZZZZZZZZZZZZZZZZZ"
	others := []string{".niac-update-mine", ".niac-rollback-mine", "niac-rollback", servicesOwn}
	for _, name := range slices.Concat(kept, others, []string{"linked"}) {
		must(t, os.Mkdir(filepath.Join(r.updaterDir, name), 0o700))
		must(t, os.WriteFile(filepath.Join(r.updaterDir, name, "niac.db"), nil, 0o600))
	}
	must(t, os.Lchown(filepath.Join(r.updaterDir, servicesOwn), testServiceUID, testServiceUID))
	must(t, os.Symlink("linked", filepath.Join(r.updaterDir, link)))
	others = append(others, "linked", link)

	for _, run := range []struct {
		args []string
		want []string
	}{{r.keepData, slices.Concat(kept, others)}, {r.purge, others}} {
		cmd := exec.CommandContext(t.Context(), r.script, run.args...)
		cmd.Env = []string{"PATH=" + filepath.Join(r.root, "bin") + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", run.args, err, out)
		}
		for _, name := range slices.Concat(kept, others) {
			_, err := os.Stat(filepath.Join(r.updaterDir, name, "niac.db"))
			if there, want := err == nil, slices.Contains(run.want, name); there != want {
				t.Errorf("after %q, %s is there: %v, want %v", strings.Join(run.args, " "), name, there, want)
			}
		}
	}
}
