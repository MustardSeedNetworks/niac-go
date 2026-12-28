// SPDX-License-Identifier: BUSL-1.1

package daemon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/storage"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// resolveStoragePath is the file the run history is in, or "" when it is off.
func resolveStoragePath(path string) (string, error) {
	if path == "" || path == "disabled" {
		return "", nil
	}
	// SECURITY: Check for path traversal in the INPUT before filepath.Clean
	// strips it. Cleaning first would let "/etc/../etc/passwd" slip through.
	if strings.Contains(path, "..") {
		return "", fmt.Errorf("%w: %s", ErrStoragePath, path)
	}
	return expandPath(path), nil
}

// openHistory opens the run history. One that cannot be read is renamed and stays beside
// the new one that begins.
func openHistory(path string, keep int) (*storage.Storage, error) {
	history, err := storage.Open(path, keep)
	if storedfile.Unreadable(err) {
		aside, asideErr := storedfile.SetAside(path)
		if asideErr != nil {
			return nil, fmt.Errorf("%w: %s: %w. It cannot be renamed either: %w. Move it to another folder "+
				"and start NIAC again: it then begins a new run history", ErrStateRefused, path, err, asideErr)
		}
		logging.Warningf("The run history could not be used and is now %s. NIAC began a new one: %v", aside, err)
		history, err = storage.Open(path, keep)
	}
	if err != nil {
		return nil, fmt.Errorf("open the run history %s: %w", path, err)
	}
	return history, nil
}

// asideCheckInterval is how often, at most, NIAC looks whether the run histories that
// were set aside are still there.
const asideCheckInterval = time.Minute

// historyAside names the run histories that were set aside, at this start or before.
// Asking for them never waits for a disk, which may be a network share that hangs.
type historyAside struct {
	files    atomic.Pointer[[]string]
	checked  atomic.Int64 // when the last look began, in Unix nanoseconds
	checking atomic.Bool
	stat     func(string) (fs.FileInfo, error)
}

func newHistoryAside(files []string) *historyAside {
	h := &historyAside{stat: os.Lstat}
	h.set(files)
	h.checked.Store(time.Now().UnixNano())
	return h
}

// names is what the last look found. When that is a while ago, another one begins, and
// nothing waits for it, a shutdown neither.
func (h *historyAside) names() []string {
	if h == nil {
		return nil
	}
	files := *h.files.Load()
	due := time.Since(time.Unix(0, h.checked.Load())) >= asideCheckInterval
	if len(files) > 0 && due && h.checking.CompareAndSwap(false, true) {
		go h.look(files)
	}
	return files
}

func (h *historyAside) look(files []string) {
	defer h.checking.Store(false)
	h.checked.Store(time.Now().UnixNano())
	var there []string
	for _, file := range files {
		// A share that is away for a while is no reason to forget the file.
		if _, err := h.stat(file); !errors.Is(err, fs.ErrNotExist) {
			there = append(there, file)
		}
	}
	h.set(there)
}

func (h *historyAside) set(files []string) { h.files.Store(&files) }
