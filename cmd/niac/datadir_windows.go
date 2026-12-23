//go:build windows

package main

import (
	"errors"
	"log/slog"

	"golang.org/x/sys/windows/registry"
)

// serviceEnvironment is what an operator set for the service alone. Windows gives
// it to the service's process and to no other.
func serviceEnvironment() []string {
	return environmentOf(`SYSTEM\CurrentControlSet\Services\` + windowsServiceName)
}

func environmentOf(service string) []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, service, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		slog.Warn("the service's settings could not be read", "event", "service.settings_unreadable", "error", err)
		return nil
	}
	defer key.Close()
	env, _, err := key.GetStringsValue("Environment")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		slog.Warn("the service's environment could not be read", "event", "service.settings_unreadable", "error", err)
	}
	return env
}
