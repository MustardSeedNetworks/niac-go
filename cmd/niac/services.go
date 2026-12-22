package main

import (
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

type serviceOptions struct {
	storagePath string
	// storageKeep bounds the run history. 0 keeps everything.
	storageKeep int
	// log is where this process's own log goes.
	log logging.ProcessLog
}

func defaultStoragePath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "niac", "niac.db")
	}
	return filepath.Join(home, ".niac", "niac.db")
}

func resolveServiceDefaults(services *serviceOptions) {
	if services == nil {
		return
	}
	if services.storagePath == "" {
		services.storagePath = defaultStoragePath()
	}
}
