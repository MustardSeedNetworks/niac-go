// Package main provides the NIAC command-line interface for network device simulation.
package main

import (
	"log/slog"
	"os"

	"github.com/MustardSeedNetworks/foundation/pkg/logsetup"
)

func main() {
	// Redact from the first record: loggers captured before the daemon tees
	// slog into the SSE hub (api.Server's among them) keep this handler.
	slog.SetDefault(slog.New(logsetup.NewHandler(os.Stderr, logsetup.Text, nil)))

	info := readVersionInfo()
	services := new(serviceOptions)

	executeRootCommand(newRootCommand(info, services, commandBuilders(info)))
}
