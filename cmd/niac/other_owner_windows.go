// SPDX-License-Identifier: BUSL-1.1

package main

// otherOwner has nothing to report: the service runs as SYSTEM, and an elevated
// administrator writes files it can replace.
func otherOwner(string) string { return "" }
