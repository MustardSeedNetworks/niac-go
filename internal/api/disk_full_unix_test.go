//go:build !windows

package api

import "syscall"

const errDiskFull = syscall.ENOSPC
