// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
)

// otherOwner is the account dir belongs to, or "" if it is the caller's.
func otherOwner(dir string) string {
	info, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) == os.Geteuid() {
		return ""
	}
	id := strconv.Itoa(int(stat.Uid))
	if account, lookupErr := user.LookupId(id); lookupErr == nil {
		return account.Username
	}

	return "#" + id // as sudo -u takes it
}
