//go:build !windows

package api

import (
	"errors"
	"syscall"
)

// diskFull reports whether err says that no space is left, or none of what the
// account may use.
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
