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
	info, err := from.Stat(source)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("no owner is known for %s", source)
	}

	return to.Lchown(name, int(stat.Uid), int(stat.Gid))
}
