// Package main provides the NIAC command-line interface for network device simulation.
package main

import (
	"log/slog"
	"os"

	"github.com/MustardSeedNetworks/foundation/pkg/logsetup"
	"github.com/MustardSeedNetworks/foundation/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
)

func main() {
	// Redact from the first record, before the SSE tee, so neither stderr nor
	// the logs stream sees a secret. The tee broadcasts once a daemon points
	// it at its hub.
	slog.SetDefault(slog.New(redact.NewHandler(sse.LogTee(logsetup.Encoder(os.Stderr, logsetup.Text, nil)))))

	info := readVersionInfo()
	services := new(serviceOptions)

	executeRootCommand(newRootCommand(info, services, commandBuilders(info)))
}
