// SPDX-License-Identifier: BUSL-1.1

package filelock_test

import (
	"os"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/filelock"
)

func acquire(t *testing.T, root *os.Root, exclusive bool) func() {
	t.Helper()
	release, err := filelock.Acquire(root, "lock", exclusive)
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// Each Acquire opens the file anew, so the system treats the holders in one
// process as it treats two processes.
func TestAnExclusiveHolderWaitsForEveryOther(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	for _, shared := range []int{0, 2} {
		var holders []func()
		for range shared {
			holders = append(holders, acquire(t, root, false))
		}
		if shared == 0 {
			holders = append(holders, acquire(t, root, true))
		}
		got := make(chan func(), 1)
		go func() {
			release, acquireErr := filelock.Acquire(root, "lock", true)
			if acquireErr != nil {
				t.Error(acquireErr)
				release = func() {}
			}
			got <- release
		}()
		for _, release := range holders {
			select {
			case <-got:
				t.Fatalf("%d shared holders: got the lock while it was held", shared)
			case <-time.After(100 * time.Millisecond):
			}
			release()
		}
		select {
		case release := <-got:
			release()
		case <-time.After(10 * time.Second):
			t.Fatalf("%d shared holders: no lock after the last one let go", shared)
		}
	}
}
