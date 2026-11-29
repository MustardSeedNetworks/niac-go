// SPDX-License-Identifier: BUSL-1.1

package api

// The local command-line credential. `niac status`, `niac simulation` and the
// other daemon clients run on the daemon's host with nobody to type a
// password, often from scripts and service units. The daemon mints a random
// admin bearer at start and writes it to a private file under its data
// directory; the CLI reads it when NIAC_API_TOKEN is not set. Reading the
// file needs the daemon's account (or root), the same proof the setup code
// asks for. It is regenerated on every start and removed on shutdown, so a
// copy taken off the host stops working at the next restart.

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
)

// CLITokenPath is where a daemon with this data directory publishes the local
// command-line credential.
func CLITokenPath(dataDir string) string {
	return filepath.Join(dataDir, "cli", "token")
}

// publishCLIToken mints the credential and writes it through securedir, so
// the file is never readable by anyone outside the daemon's trusted set.
func (s *Server) publishCLIToken(dataDir string, trust securedir.Options) error {
	path := CLITokenPath(dataDir)
	if err := securedir.Ensure(filepath.Dir(path), trust); err != nil {
		return fmt.Errorf("secure the CLI credential directory: %w", err)
	}
	token := rand.Text()
	if err := securedir.WriteFile(path, []byte(token+"\n"), trust); err != nil {
		return fmt.Errorf("write the CLI credential: %w", err)
	}
	s.cliToken, s.cliTokenPath = token, path
	return nil
}

// removeCLIToken deletes the published credential at shutdown.
func (s *Server) removeCLIToken() error {
	if s.cliTokenPath == "" {
		return nil
	}
	if err := os.Remove(s.cliTokenPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the CLI credential: %w", err)
	}
	return nil
}

func (s *Server) localToken() string { return s.cliToken }
