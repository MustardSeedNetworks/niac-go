// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package updatepolicy

import (
	"fmt"
	"os"
	"syscall"
)

// copyOwner gives name in to the owner it has in from: the verb runs as root,
// and the service has to read the file as its own account.
func copyOwner(from, to *os.Root, name string) error {
	info, err := from.Stat(name)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("no owner is known for %s", name)
	}

	return to.Lchown(name, int(stat.Uid), int(stat.Gid))
}
