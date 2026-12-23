//go:build !windows

package main

// serviceEnvironment is empty: only a Windows service judges its directories.
func serviceEnvironment() []string { return nil }
