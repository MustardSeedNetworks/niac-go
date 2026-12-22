package logging

import (
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/logsetup"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// The service's log file keeps about a month, and at most 60 MB before
// compression: updates copy the data directory it lives in.
const (
	serviceLogMaxMB      = 10
	serviceLogMaxBackups = 5
	serviceLogMaxDays    = 30
)

// OpenServiceFile opens the rotated log file of a service that has nowhere else
// to log: the Windows Service Control Manager discards standard output and
// standard error. It is logs/niac.log under dataDir, private to trust's
// accounts like the rest of that directory.
func OpenServiceFile(dataDir string, trust securedir.Options) (io.WriteCloser, error) {
	dir := filepath.Join(dataDir, "logs")
	if err := securedir.Ensure(dir, trust); err != nil {
		return nil, fmt.Errorf("secure the log directory: %w", err)
	}

	return logsetup.RotatingFile(filepath.Join(dir, "niac.log"), logsetup.Rotation{
		MaxSizeMB:  serviceLogMaxMB,
		MaxBackups: serviceLogMaxBackups,
		MaxAgeDays: serviceLogMaxDays,
		Compress:   true,
		Trust:      &trust,
	})
}

// DaemonLogPlace says where the installed daemon's log is on goos, for a
// message that sends an operator there.
func DaemonLogPlace(goos string) string {
	switch goos {
	case "windows":
		return `%ProgramData%\NiAC\logs\niac.log`
	case "darwin":
		return "/usr/local/niac/logs/niac.error.log"
	default:
		return "journalctl -u niac"
	}
}

// UseSlog sends this package's messages to the default [slog.Logger], which
// gives each line a time and a level. It is for a service whose log is one
// file, with no journal to add them.
func UseSlog() {
	SetOutput(slogLines{})
	SetErrorOutput(slogLines{})
}

type slogLines struct{}

func (slogLines) Write(p []byte) (int, error) {
	line := strings.TrimSuffix(string(p), "\n")
	if text, found := strings.CutPrefix(line, "ERROR: "); found {
		slog.Error(text)
	} else if text, found = strings.CutPrefix(line, "WARN: "); found {
		slog.Warn(text)
	} else {
		slog.Info(line)
	}

	return len(p), nil
}
