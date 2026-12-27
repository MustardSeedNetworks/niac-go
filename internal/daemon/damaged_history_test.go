// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// A history that is damaged or from before it had a number does not keep NIAC from
// starting. It is still there under another name, and NIAC says so until it is gone.
func TestAHistoryThatCannotBeUsedIsSetAside(t *testing.T) {
	for name, change := range map[string]func(*testing.T, string){
		// It opens without an error, and then bbolt panics or reads what is no longer there.
		"cut off after whole pages": cutOff(int64(2 * os.Getpagesize())),
		"cut off after one page":    cutOff(int64(os.Getpagesize() + 1)),
		"cut off in the first page": cutOff(100),
		"no database": func(t *testing.T, path string) {
			if err := os.WriteFile(path, bytes.Repeat([]byte("x"), 1<<16), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"without a number": func(t *testing.T, path string) {
			changeHistory(t, path, func(tx *bbolt.Tx) error { return tx.DeleteBucket([]byte("about")) })
		},
		"with a damaged number": func(t *testing.T, path string) { numberHistory(t, path, `{"format":`) },
		// Only opening it to write reads the list of free pages.
		"with a damaged list of free pages": damageFreeList,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "niac.db")
			storeRun(t, path)
			change(t, path)
			old := readHistory(t, path)
			var log bytes.Buffer
			logging.SetErrorOutput(&log)
			t.Cleanup(func() { logging.SetErrorOutput(nil) })

			startBesideAside(t, path, 0)
			d, aside := startBesideAside(t, path, 1)
			if !bytes.Equal(readHistory(t, aside), old) {
				t.Error("the old history was changed")
			}
			if !strings.Contains(log.String(), aside) {
				t.Errorf("log = %q; want %s named", log.String(), aside)
			}
			if err := os.Remove(aside); err != nil {
				t.Fatal(err)
			}
			d.historyAside.look(d.historyAside.names())
			if got := d.GetStatus().HistoryAside; len(got) != 0 {
				t.Errorf("status still names %v", got)
			}
		})
	}
}

func cutOff(size int64) func(*testing.T, string) {
	return func(t *testing.T, path string) {
		t.Helper()
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
	}
}

func readHistory(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// storeRun begins a history at path with one run in it.
func storeRun(t *testing.T, path string) {
	t.Helper()
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(store.AddRun(storage.RunRecord{Interface: "en0"}), store.Close()); err != nil {
		t.Fatal(err)
	}
}

// startBesideAside starts a daemon whose new history has runs in it and which names the
// one set aside, then adds a run and closes the history.
func startBesideAside(t *testing.T, path string, runs int) (*Daemon, string) {
	t.Helper()
	d, err := NewDaemon(Config{StoragePath: path})
	if err != nil {
		t.Fatalf("start with %d new runs: %v", runs, err)
	}
	if got, listErr := d.storage.ListRuns(10); listErr != nil || len(got) != runs {
		t.Errorf("%d runs, %v; want %d", len(got), listErr, runs)
	}
	aside := setAside(t, path)
	if got := d.GetStatus().HistoryAside; !slices.Equal(got, []string{aside}) {
		t.Errorf("status names %v, want %s", got, aside)
	}
	if err = errors.Join(d.storage.AddRun(storage.RunRecord{}), d.storage.Close()); err != nil {
		t.Fatal(err)
	}
	return d, aside
}

// What keeps NIAC from opening a sound history is no reason to begin another.
func TestAHistoryThatCannotBeOpenedKeepsItsName(t *testing.T) {
	for name, block := range map[string]func(*testing.T, string){
		"another process holds it": func(t *testing.T, path string) {
			db, err := bbolt.Open(path, 0o600, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
		},
		"this account may not read it": func(t *testing.T, path string) {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("no file mode keeps this account out")
			}
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
		},
		"this account may not write it": func(t *testing.T, path string) {
			if os.Geteuid() == 0 {
				t.Skip("root writes it")
			}
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "niac.db")
			storeRun(t, path)
			block(t, path)
			if _, err := NewDaemon(Config{StoragePath: path}); err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("NewDaemon = %v, want an error that names %s", err, path)
			}
			if aside := storage.Aside(path); len(aside) != 0 {
				t.Errorf("set aside as %v", aside)
			}
		})
	}
}

func damageFreeList(t *testing.T, path string) {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	size := int64(os.Getpagesize())
	for _, page := range []int64{0, 1} { // the newer of the two says where the list is
		const freeList = 48
		at := make([]byte, 8)
		if _, err = file.ReadAt(at, page*size+freeList); err != nil {
			t.Fatal(err)
		}
		if _, err = file.WriteAt(make([]byte, 16), int64(binary.NativeEndian.Uint64(at))*size); err != nil {
			t.Fatal(err)
		}
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
}

// changeHistory makes the run history at path into what another version left.
func changeHistory(t *testing.T, path string, change func(*bbolt.Tx) error) {
	t.Helper()
	db, err := bbolt.Open(path, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(db.Update(change), db.Close()); err != nil {
		t.Fatal(err)
	}
}

func numberHistory(t *testing.T, path, number string) {
	t.Helper()
	changeHistory(t, path, func(tx *bbolt.Tx) error {
		return tx.Bucket([]byte("about")).Put([]byte("format"), []byte(number))
	})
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
