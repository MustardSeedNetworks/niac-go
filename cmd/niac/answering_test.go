package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

const (
	// unansweredMark is the updater's word that the installed release has not
	// answered yet, and answeredMark the name that release gives it.
	unansweredMark = "update-unanswered.json"
	answeredMark   = "update-answered.json"
)

// markedDaemon is the real program over a data directory that an updater marked.
type markedDaemon struct {
	dataDir, sessions string
	cmd               *exec.Cmd
	out               bytes.Buffer
}

func newMarkedDaemon(t *testing.T) *markedDaemon {
	t.Helper()
	isolateDataDir(t)
	d := &markedDaemon{dataDir: daemon.DefaultDataDir(), sessions: daemon.DefaultRecoveryPath()}
	writeUnder(t, filepath.Join(d.dataDir, unansweredMark), `{"version":"0.0.0"}`)
	// Restarting the saved sessions sets a file aside that it cannot read.
	writeUnder(t, d.sessions, "{")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	d.cmd = exec.CommandContext(ctx, os.Args[0], "daemon", "--listen", "127.0.0.1:0",
		"--storage", "disabled", "--cert-dir", t.TempDir())
	d.cmd.Env = append(os.Environ(), commandEnv+"=1")
	d.cmd.Stdout, d.cmd.Stderr = &d.out, &d.out
	return d
}

func writeUnder(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func isGone(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// While a release has not answered, an update that was cut off may replace its data
// without a copy. So the daemon takes the updater's mark back before it serves or
// restarts anything.
func TestTheDaemonTakesTheMarkBackOnceItAnswers(t *testing.T) {
	d := newMarkedDaemon(t)
	if err := d.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- d.cmd.Wait() }()
	for {
		// The lock names the address once the daemon serves.
		if info, err := instance.Published(d.dataDir); err == nil && info.Port != 0 {
			break
		}
		select {
		case err := <-ended:
			t.Fatalf("the daemon ended: %v\n%s", err, d.out.String())
		case <-time.After(50 * time.Millisecond):
		}
	}
	for _, name := range []string{unansweredMark, answeredMark} {
		if !isGone(filepath.Join(d.dataDir, name)) {
			t.Errorf("%s is there while the daemon serves", name)
		}
	}
	if !isGone(d.sessions) {
		t.Error("the daemon did not look at the saved sessions, so the other test shows nothing")
	}
	if err := d.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-ended
}

func TestTheDaemonStartsNothingWhileTheMarkStays(t *testing.T) {
	d := newMarkedDaemon(t)
	// The mark cannot be given a name that a directory has.
	writeUnder(t, filepath.Join(d.dataDir, answeredMark, "full"), "")
	// Before setup the daemon removes a credential that an earlier run left.
	credential := api.CLITokenPath(d.dataDir)
	writeUnder(t, credential, "{}")
	if err := d.cmd.Run(); err == nil || !strings.Contains(d.out.String(), "has not answered yet") {
		t.Errorf("the daemon ended with %v, want a start that fails over the mark:\n%s", err, d.out.String())
	}
	if isGone(filepath.Join(d.dataDir, unansweredMark)) {
		t.Error("the mark is gone")
	}
	if isGone(credential) {
		t.Error("the daemon touched the command line's credential although the mark stayed")
	}
	if isGone(d.sessions) {
		t.Error("the daemon restarted the saved sessions although the mark stayed")
	}
}
