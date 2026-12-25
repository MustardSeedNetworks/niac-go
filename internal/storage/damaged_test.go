package storage_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/MustardSeedNetworks/niac-go/internal/storage"
)

// A stack that has to grow is moved. So if a call that needs 64 KiB leaves the
// caller where it was, that much was free.
func TestReadDamagedLeavesRoomOnTheStack(t *testing.T) {
	t.Parallel()

	plain := make(chan bool)
	go func() { plain <- hasRoom() }()
	if <-plain {
		t.Fatal("a new goroutine already has 64 KiB of stack, so this shows nothing")
	}
	for range 20 {
		if err := storage.ReadDamaged(func() error {
			runtime.GC() // which makes stacks smaller
			if !hasRoom() {
				return errors.New("less than 64 KiB of stack was free")
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

//go:noinline
func hasRoom() bool {
	var here byte
	before := uintptr(unsafe.Pointer(&here))
	need64KiB()
	return uintptr(unsafe.Pointer(&here)) == before
}

//go:noinline
func need64KiB() {
	var room [64 << 10]byte
	runtime.KeepAlive(&room)
}

func TestReadDamagedReportsAPanicAsDamage(t *testing.T) {
	t.Parallel()

	err := storage.ReadDamaged(func() error { panic("invalid freelist page: 0") })
	if !errors.Is(err, storage.ErrUnreadable) {
		t.Errorf("after a panic: %v; want %v", err, storage.ErrUnreadable)
	}
	own := errors.New("its own")
	err = storage.ReadDamaged(func() error { return own })
	if !errors.Is(err, own) || errors.Is(err, storage.ErrUnreadable) {
		t.Errorf("after an error: %v; want %v alone", err, own)
	}
}

// The history opens, and the pages that hold the runs are damaged.
func TestADamagedPageIsAnErrorWhereItIsUsed(t *testing.T) {
	t.Parallel()

	const leaf, header = 2, 16
	path := filepath.Join(t.TempDir(), "runs.db")
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if err = store.AddRun(storage.RunRecord{ConfigName: strings.Repeat("a", 4000)}); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	size := os.Getpagesize()
	for at := 2 * size; at < len(data); at += size {
		page := data[at : at+size]
		if binary.NativeEndian.Uint16(page[8:]) == leaf && bytes.Contains(page, []byte(`"interface"`)) {
			copy(page, bytes.Repeat([]byte{0xff}, header))
		}
	}
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if store, err = storage.Open(path, storage.RetainAll); err != nil {
		t.Fatal(err)
	}
	if _, err = store.ListRuns(1); !errors.Is(err, storage.ErrUnreadable) || !strings.Contains(err.Error(), path) {
		t.Errorf("ListRuns = %v; want %v and %s", err, storage.ErrUnreadable, path)
	}
	refusesRuns(t, store, path)
}

// bbolt reads the list of free pages again when a write fails, and keeps its write
// lock if that fails too.
func TestADamagedFreeListDoesNotHoldUpNIAC(t *testing.T) {
	t.Parallel()

	// In a process of its own: Windows keeps a history that was given up until then.
	const history = "NIAC_TEST_HISTORY"
	path := os.Getenv(history)
	if path == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		cmd.Env = append(os.Environ(), history+"="+filepath.Join(t.TempDir(), "runs.db"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%v\n%s", err, out)
		}
		return
	}
	store, err := storage.Open(path, storage.RetainAll)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddRun(storage.RunRecord{}); err != nil {
		t.Fatal(err)
	}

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
		zeros := make([]byte, 16)
		if _, err = file.WriteAt(zeros, int64(binary.NativeEndian.Uint64(at))*size); err != nil {
			t.Fatal(err)
		}
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	refusesRuns(t, store, path)
}

// refusesRuns checks that a run is refused with the file's name, also after the
// first one, and that neither that nor closing waits for ever.
func refusesRuns(t *testing.T, store *storage.Storage, path string) {
	t.Helper()
	within := func(what string, do func() error) error {
		done := make(chan error, 1)
		go func() { done <- do() }()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatalf("%s did not return", what)
			return nil
		}
	}
	for range 2 {
		err := within("AddRun", func() error { return store.AddRun(storage.RunRecord{}) })
		if !errors.Is(err, storage.ErrUnreadable) || !strings.Contains(err.Error(), path) {
			t.Errorf("AddRun = %v; want %v and %s", err, storage.ErrUnreadable, path)
		}
	}
	if err := within("Close", store.Close); err != nil {
		t.Errorf("Close = %v", err)
	}
}
