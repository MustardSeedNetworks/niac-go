package api

import (
	"errors"

	"golang.org/x/sys/windows"
)

// diskFull reports whether err says that no space is left, or none of what the
// account may use.
func diskFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL) ||
		errors.Is(err, windows.ERROR_DISK_QUOTA_EXCEEDED)
}
