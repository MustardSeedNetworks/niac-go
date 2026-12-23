// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package libraryroot

// WindowsServiceDir is empty: only Windows has this directory.
func WindowsServiceDir() string { return "" }

func runningServiceDir() string { return "" }
