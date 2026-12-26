// SPDX-License-Identifier: BUSL-1.1

// Package capturetest says which tests need the packet capture library.
package capturetest

import "testing"

// NeedLibrary skips the test on Windows without Npcap, whose license does not
// allow a CI job to install it. Everywhere else libpcap is linked in.
func NeedLibrary(t *testing.T) {
	t.Helper()
	if err := loadLibrary(); err != nil {
		t.Skipf("needs Npcap: %v", err)
	}
}
