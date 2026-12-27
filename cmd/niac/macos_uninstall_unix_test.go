// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// hostReach finds a path of the host, a PATH without the stand-ins and a command
// that is named by its path, in a script where the test folder's own name is cut out.
var hostReach = regexp.MustCompile(
	`(?m)(^|[^\w.}*])/(usr/local|Library|Applications|System|Users|var|etc|opt|private|tmp)\b.*` +
		`|PATH=["']?[/$].*|(^|[\s(])/(usr/)?s?bin/\w.*`)

// macUninstall is the macOS uninstall script in a folder that stands in for a Mac's
// file system: a copy that names only paths below it, with a stand-in for every command
// that would reach the host itself. It returns the folder and the script.
func macUninstall(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"bin", "usr/local/bin", "usr/local/niac", "Library/LaunchDaemons", "Applications"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	program := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"id":        "echo 0",
		"launchctl": "exit 0",
		"pkgutil":   "exit 0",
		"pgrep":     "exit 1",
		"sleep":     "exit 0",
		"security":  "exit 1",
		// The purge passes over a folder it cannot look into.
		"stat": "exit 1",
	} {
		program("bin/"+name, "#!/bin/sh\n"+body+"\n")
	}
	program("usr/local/niac/niac", "#!/bin/sh\nexit 0\n")

	return root, scriptBelow(t, root, "launchd/uninstall.sh", "/usr/local", "/Library", "/Applications", "/var/db")
}

// scriptBelow copies a package script to root, with the host's folders it names moved
// below root and the stand-ins in root/bin before the commands of the host.
func scriptBelow(t *testing.T, root, script string, hostDirs ...string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("../../deploy", script))
	if err != nil {
		t.Fatal(err)
	}
	moved := []string{"export PATH=", "export PATH=" + filepath.Join(root, "bin") + ":"}
	for _, dir := range hostDirs {
		moved = append(moved, dir, root+dir)
	}
	inRoot := strings.NewReplacer(moved...).Replace(string(body))
	if left := hostReach.FindString(strings.ReplaceAll(inRoot, root+"/", "")); left != "" {
		t.Fatalf("the script would reach this host, so it was not run: %q", left)
	}
	path := filepath.Join(root, filepath.Base(script))
	if err = os.WriteFile(path, []byte(inRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// When macOS does not say which certificates it has, the uninstall removes NIAC, and
// fails with what is left to do.
func TestMacOSUninstallSaysWhenTheCertificateMayStillBeTrusted(t *testing.T) {
	for _, args := range [][]string{nil, {"--purge"}} {
		root, script := macUninstall(t)
		cmd := exec.CommandContext(t.Context(), "bash", append([]string{script}, args...)...)
		cmd.Env = []string{"PATH=" + filepath.Join(root, "bin") + ":/usr/bin:/bin"}
		out, err := cmd.CombinedOutput()
		exit, failed := errors.AsType[*exec.ExitError](err)
		if !failed || exit.ExitCode() != 1 || !strings.Contains(string(out), "may still trust its certificate") ||
			!strings.Contains(string(out), "open Keychain Access") {
			t.Errorf("uninstall.sh %v = %v, want exit status 1 and what to do:\n%s", args, err, out)
		}
		if _, statErr := os.Lstat(filepath.Join(root, "usr/local/niac/niac")); !os.IsNotExist(statErr) {
			t.Errorf("uninstall.sh %v left the program: %v", args, statErr)
		}
	}
}
