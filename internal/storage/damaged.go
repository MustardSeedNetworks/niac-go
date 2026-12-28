package storage

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	bolterrors "go.etcd.io/bbolt/errors"

	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// ErrUnreadable is what a damaged database gives, also when bbolt panics or reads
// past the end of what it has mapped instead of returning an error, and one without
// a number.
var ErrUnreadable = fileformat.ErrUnreadable

// openError is why bbolt did not open a database. Only what bbolt finds wrong in the
// file is damage: another process may hold it, or the disk may be full.
func openError(err error) error {
	damaged := errors.Is(err, bolterrors.ErrInvalid) || errors.Is(err, bolterrors.ErrChecksum) ||
		errors.Is(err, bolterrors.ErrVersionMismatch) ||
		strings.HasPrefix(err.Error(), "file size too small") // bbolt has no name for it
	if damaged {
		return fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	return fmt.Errorf("failed to open database: %w", err)
}

// Aside returns the databases that were set aside beside path, the oldest first.
func Aside(path string) []string {
	if disabled(path) {
		return nil
	}
	files, _ := storedfile.Asides(path)
	return files
}

// ReadDamaged runs use, which works on a database that may be damaged, and turns
// a panic or a memory fault in it into [ErrUnreadable].
//
// The goroutine with room on its stack is a workaround for golang/go#81238: on
// processors with AMX, Windows puts about 11.5 KiB on the stack of a goroutine
// whose memory access fails, where Go keeps 4 KiB free, and Go then ends the
// process. Remove it, and keep the rest, when NIAC is built with a Go that has
// CL 828724.
func ReadDamaged(use func() error) error {
	done := make(chan error, 1)
	go func() { done <- withRoom(func() error { return recovered(use) }) }()
	return <-done
}

// withRoom runs use with more than 64 KiB of stack free. Stacks are a power of
// two in size, so one that holds these 132 KiB is at least 256 KiB, and it is not
// made smaller while more than a quarter of it is in use. One array would be too
// large for the compiler to leave on the stack.
//
//go:noinline
func withRoom(use func() error) error {
	var room, more [66 << 10]byte
	err := use()
	runtime.KeepAlive(&room)
	runtime.KeepAlive(&more)
	return err
}

func recovered(use func() error) (err error) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%w (%v)", ErrUnreadable, cause)
		}
	}()
	return use()
}
