package main

import (
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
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
	own := libraryroot.Own()
	if own == "" {
		own = filepath.Join(os.TempDir(), "niac")
	}
	return filepath.Join(own, "niac.db")
}

func resolveServiceDefaults(services *serviceOptions) {
	if services == nil {
		return
	}
	if services.storagePath == "" {
		services.storagePath = defaultStoragePath()
	}
}
