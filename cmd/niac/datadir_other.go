//go:build !windows

package main

// windowsDataDir is empty: only Windows has the service data directory.
func windowsDataDir() string { return "" }
