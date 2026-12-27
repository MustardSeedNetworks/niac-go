//go:build !windows

package main

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestStatusNamesTheLogOfAStoppedService(t *testing.T) {
	down := statusResult{exitCode: exitCodeNotRunning, err: errors.New("no daemon answers"), noDaemon: true}
	if out := captureStdout(t, func() { outputResult(down, false) }); !strings.HasSuffix(out, whyNotRunning(true)) {
		t.Errorf("status = %q, want it to end with %q", out, whyNotRunning(true))
	}
	if out := captureStdout(t, func() { outputResult(down, true) }); strings.Contains(out, "sudo") {
		t.Errorf("--json = %q, with the text for people", out)
	}
	down.noDaemon = false
	if out := captureStdout(t, func() { outputResult(down, false) }); strings.Contains(out, whyNotRunning(true)) {
		t.Errorf("another host's daemon: %q sends the reader to this host's log", out)
	}
	unknown := statusResult{exitCode: exitCodeError, err: errors.New("no permission"), noDaemon: true}
	if out := captureStdout(t, func() { outputResult(unknown, false) }); out != "" {
		t.Errorf("a daemon that may be running: %q", out)
	}
}

func TestOnlyAnAnswerlessDaemonOnThisHostIsDown(t *testing.T) {
	t.Setenv("NIAC_API_URL", "")
	if result := checkStatus(t.Context(), &statusOptions{api: "https://127.0.0.1:1"}); result.noDaemon {
		t.Errorf("a daemon named with --api = %+v", result)
	}
}

func TestTheLogCommandShowsWhereTheServiceWrites(t *testing.T) {
	plist, err := os.ReadFile("../../deploy/launchd/com.niac.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(plist), "<key>StandardErrorPath</key>")
	_, after, _ = strings.Cut(after, "<string>")
	file, _, _ := strings.Cut(after, "</string>")
	if file == "" || !strings.Contains(logCommand("darwin"), " "+file+"`") {
		t.Errorf("on macOS %q, but launchd writes %q", logCommand("darwin"), file)
	}
	if got := logCommand("linux"); !strings.Contains(got, "`sudo journalctl -u niac -n 20 --no-pager`") {
		t.Errorf("on Linux %q", got)
	}
}
