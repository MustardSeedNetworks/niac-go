// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// otherOwner is the account path belongs to, or "" if it is the caller's. A path
// that does not exist yet will belong to whoever owns the directory it goes in.
func otherOwner(path string) string {
	info, err := os.Stat(path)
	for ; err != nil && path != filepath.Dir(path); info, err = os.Stat(path) {
		path = filepath.Dir(path)
	}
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
