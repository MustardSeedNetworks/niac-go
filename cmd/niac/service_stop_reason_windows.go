package main

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/winservice"
)

// stopReasonLine is the line that says why service is stopped, or empty: it runs, or
// was stopped on request.
func stopReasonLine(service winservice.Service) (string, error) {
	reason, err := service.StopReason()
	if reason == "" {
		return "", err
	}
	return "Reason:  " + reason + "\n", err
}

// whyNotRunning is that line for the installed service. If it cannot be had, and it is
// certain that the service does not run, it says how to get it.
func whyNotRunning(certain bool) string {
	service, err := niacService()
	if err != nil {
		return ""
	}
	line, err := stopReasonLine(service)
	if !certain {
		return line
	}
	return line + whereReason(err)
}

func whereReason(err error) string {
	const command = "`niac service status` in a terminal opened as administrator"
	switch {
	case err == nil, errors.Is(err, winservice.ErrNotInstalled):
		return ""
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return "Only an administrator can see why the service stopped: " + command + "\n"
	default:
		return fmt.Sprintf("Why the service stopped could not be read: %v\nTry %s\n", err, command)
	}
}
