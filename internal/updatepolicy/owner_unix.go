// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package updatepolicy

import (
	"fmt"
	"os"
	"syscall"
)

// copyOwner gives name in to the owner of source in from: the verb runs as root,
// and the service has to read the file as its own account.
func copyOwner(from *os.Root, source string, to *os.Root, name string) error {
	uid, gid, err := ownerOf(from, source)
	if err != nil {
		return err
	}

	return to.Lchown(name, uid, gid)
}

// copyFileOwner is copyOwner for a file that is open.
func copyFileOwner(from *os.Root, source string, file *os.File) error {
	uid, gid, err := ownerOf(from, source)
	if err != nil {
		return err
	}

	return file.Chown(uid, gid)
}

func ownerOf(root *os.Root, name string) (int, int, error) {
	info, err := root.Stat(name)
	if err != nil {
		return 0, 0, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, fmt.Errorf("no owner is known for %s", name)
	}

	return int(stat.Uid), int(stat.Gid), nil
}

// openNonblock keeps the open of a pipe from waiting for its other end.
const openNonblock = syscall.O_NONBLOCK
