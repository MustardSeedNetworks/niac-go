// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// A history that is cut off after whole pages opens without an error, and then
// bbolt panics or reads what is no longer there. NIAC still names the file, and
// starts once it is moved away. Each start is a process of its own, because the
// file stays open in the one that failed.
func TestACutOffHistoryIsNamedAtStart(t *testing.T) {
	const history = "NIAC_TEST_HISTORY"
	if path := os.Getenv(history); path != "" {
		d, err := NewDaemon(Config{StoragePath: path})
		if err == nil {
			err = d.storage.Close()
		}
		if err != nil {
			_, _ = os.Stdout.WriteString(err.Error())
			os.Exit(1)
		}
		return
	}
	start := func(path string) (string, error) {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), history+"="+path)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	path := filepath.Join(t.TempDir(), "niac.db")
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddRun(storage.RunRecord{Interface: "en0"}); err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(path, int64(2*os.Getpagesize())); err != nil {
		t.Fatal(err)
	}

	out, err := start(path)
	if err == nil || !strings.HasPrefix(out, "open the run history "+path+": "+storage.ErrUnreadable.Error()) ||
		!strings.Contains(out, "move it to another folder and start NIAC again") {
		t.Errorf("start on the damaged history: %v\n%s", err, out)
	}
	if err = os.Rename(path, path+".damaged"); err != nil {
		t.Fatal(err)
	}
	if out, err = start(path); err != nil {
		t.Errorf("start without the damaged history: %v\n%s", err, out)
	}
}

// A run that cannot be added is in the log with the file's name.
func TestARunThatIsNotAddedIsLogged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "niac.db")
	d, err := NewDaemon(Config{StoragePath: path})
	if err != nil {
		t.Fatal(err)
	}
	if err = d.storage.Close(); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	logging.SetErrorOutput(&log)
	t.Cleanup(func() { logging.SetErrorOutput(nil) })
	cfg := &config.Config{}
	d.stopSimulation(&Simulation{cfg: cfg, stack: protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))})
	if !strings.Contains(log.String(), path) {
		t.Errorf("log = %q; want %s named", log.String(), path)
	}
}
