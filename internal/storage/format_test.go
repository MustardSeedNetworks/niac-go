package storage_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// historyWith is a run history with more runs than Open keeps here, which change made
// into what another version left.
func historyWith(t *testing.T, options *bbolt.Options, change func(*bbolt.Tx) error) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "niac.db")
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	addRuns(t, store, 5)
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := bbolt.Open(path, 0o600, options)
	if err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(db.Update(change), db.Close()); err != nil {
		t.Fatal(err)
	}
	return path
}

func number(value string) func(*bbolt.Tx) error {
	return func(tx *bbolt.Tx) error {
		return tx.Bucket([]byte("about")).Put([]byte("format"), []byte(value))
	}
}

func TestARefusedHistoryStaysAsItIs(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		options *bbolt.Options
		change  func(*bbolt.Tx) error
		want    error
	}{
		"a later version": {change: number(`{"format":2}`), want: fileformat.ErrNewer},
		// Opened to write, bbolt would add the list of free pages to this one.
		"a later version that keeps no list of free pages": {
			options: &bbolt.Options{NoFreelistSync: true}, change: number(`{"format":2}`), want: fileformat.ErrNewer,
		},
		"no number": {
			change: func(tx *bbolt.Tx) error { return tx.DeleteBucket([]byte("about")) }, want: fileformat.ErrUnreadable,
		},
		"a damaged number": {change: number(`{"format":`), want: fileformat.ErrUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := historyWith(t, tc.options, tc.change)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = storage.Open(path, 1); !errors.Is(err, tc.want) {
				t.Errorf("Open = %v, want %v", err, tc.want)
			}
			if after, readErr := os.ReadFile(path); readErr != nil || string(after) != string(before) {
				t.Errorf("the refused run history was changed (%v)", readErr)
			}
		})
	}
}

// A later version that this one can still read says so in its second number.
func TestALaterHistoryThatIsStillReadableOpens(t *testing.T) {
	t.Parallel()
	path := historyWith(t, nil, number(`{"format":2,"readable_from":1}`))
	if err := storage.Check(path); err != nil {
		t.Errorf("Check = %v", err)
	}
}

func TestANewHistoryIsNotRefused(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// NIAC was cut short after bbolt made the file.
	bare := filepath.Join(dir, "bare.db")
	db, err := bbolt.Open(bare, 0o600, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{empty, bare, filepath.Join(dir, "missing.db")} {
		for range 2 {
			store, openErr := storage.Open(path, 1)
			if openErr != nil {
				t.Fatalf("Open(%s) = %v", path, openErr)
			}
			addRuns(t, store, 1)
			if err = store.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = storage.Check(filepath.Join(dir, "gone", "niac.db")); err != nil {
		t.Errorf("Check of a missing history = %v", err)
	}
	if err = storage.Check(dir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Errorf("Check of a directory = %v", err)
	}
}
