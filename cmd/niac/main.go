// Package main provides the NIAC command-line interface for network device simulation.
package main

import (
	"log/slog"
	"os"

	"github.com/MustardSeedNetworks/roots/pkg/logsetup"
	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
)

func main() {
	// Redact from the first record, before the SSE tee, so neither stderr nor
	// the logs stream sees a secret. The tee broadcasts once a daemon points
	// it at its hub.
	// The log, and the tail it keeps, sit behind the same redactor, for the daemon's support bundle.
	services := new(serviceOptions)
	slog.SetDefault(slog.New(redact.NewHandler(sse.LogTee(logsetup.Encoder(&services.log, logsetup.Text, nil)))))

	// Before any command writes: on Windows a file left in the service's data
	// directory by an administrator's own account would stop the service.
	if err := securedir.OwnFilesAsAdministrators(); err != nil {
		slog.Error("set the owner of new files", "error", err)
		os.Exit(1)
	}

	info := readVersionInfo()

	executeRootCommand(newRootCommand(info, services, commandBuilders(info)))
}
