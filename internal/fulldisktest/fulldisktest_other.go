// SPDX-License-Identifier: BUSL-1.1

//go:build !unix

package fulldisktest

import "testing"

// Run skips: only Unix can limit how far a file may grow.
func Run(t *testing.T, _ func(full func(func()))) {
	t.Helper()
	t.Skip("no file size limit on this platform")
}
