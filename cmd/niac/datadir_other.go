//go:build !windows

package main

// windowsDataDir is empty: only Windows has the service data directory.
func windowsDataDir() string { return "" }

// serviceEnvironment is empty: only a Windows service judges its directories.
func serviceEnvironment() []string { return nil }
