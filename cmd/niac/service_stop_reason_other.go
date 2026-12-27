//go:build !windows

package main

import (
	"runtime"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// whyNotRunning names the command that shows why the installed service stopped: the
// log keeps that here. A daemon started by hand said it in its own terminal.
func whyNotRunning(certain bool) string {
	if !certain {
		return ""
	}
	return logCommand(runtime.GOOS)
}

func logCommand(goos string) string {
	command := "sudo " + logging.DaemonLogPlace(goos) + " -n 20 --no-pager"
	if goos == "darwin" {
		command = "sudo tail -n 20 " + logging.DaemonLogPlace(goos)
	}
	return "If it runs as a service, this shows why it stopped: `" + command + "`\n"
}
