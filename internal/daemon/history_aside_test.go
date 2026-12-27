// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"io/fs"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// A disk that does not answer keeps nobody from the status or from a change, and only
// one look waits for it.
func TestTheStatusDoesNotWaitForTheHistorySetAside(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const file = "/share/niac.db.unread-1"
		answer, looks := make(chan error), 0
		aside := newHistoryAside([]string{file})
		aside.stat = func(string) (fs.FileInfo, error) {
			looks++
			return nil, <-answer
		}
		d := &Daemon{historyAside: aside}
		status := func(want ...string) {
			t.Helper()
			if got := d.GetStatus().HistoryAside; !slices.Equal(got, want) {
				t.Errorf("status names %v, want %v", got, want)
			}
			if !d.mu.TryLock() { // what a start or a stop takes
				t.Fatal("the status still holds the lock")
			}
			d.mu.Unlock()
			synctest.Wait()
		}

		status(file)
		if looks != 0 {
			t.Errorf("%d looks within the first minute", looks)
		}
		for range 3 {
			time.Sleep(asideCheckInterval)
			status(file)
		}
		if looks != 1 {
			t.Errorf("%d looks wait for the disk, want 1", looks)
		}
		answer <- fs.ErrPermission
		synctest.Wait()
		status(file) // and looks again
		answer <- fs.ErrNotExist
		synctest.Wait()
		status()
	})
}
