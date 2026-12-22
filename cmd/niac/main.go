// Package main provides the NIAC command-line interface for network device simulation.
package main

import (
	"log/slog"

	"github.com/MustardSeedNetworks/roots/pkg/logsetup"
	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
)

func main() {
	// Redact from the first record, before the SSE tee, so neither stderr nor
	// the logs stream sees a secret. The tee broadcasts once a daemon points
	// it at its hub.
	// The log, and the tail it keeps, sit behind the same redactor, for the daemon's support bundle.
	services := new(serviceOptions)
	slog.SetDefault(slog.New(redact.NewHandler(sse.LogTee(logsetup.Encoder(&services.log, logsetup.Text, nil)))))

	info := readVersionInfo()

	executeRootCommand(newRootCommand(info, services, commandBuilders(info)))
}
