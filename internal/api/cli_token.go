// SPDX-License-Identifier: BUSL-1.1

package api

// The local command-line credential. `niac status`, `niac simulation` and the
// other daemon clients run on the daemon's host with nobody to type a
// password, often from scripts and service units. The daemon publishes a
// pkg/session local credential for its administrator in a private file under
// its data directory; the CLI reads it when NIAC_API_TOKEN is not set.
// Reading the file needs the daemon's account (or root), the same proof the
// setup code asks for. The credential is bound to the account epoch, so
// recovery ends it, and the daemon republishes it at half its lifetime, after
// setup and after recovery; a restart ends it with every other session. A
// daemon with no administrator has no identity to speak for and publishes
// nothing: setup publishes the first one.
//
// The file also carries the fingerprint of the certificate the daemon serves.
// The CLI dials loopback, where an operator's certificate names no address it
// dialled, so it trusts the daemon by that fingerprint instead, read from the
// same file under the same permission as the bearer it is about to send.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// cliRepublishEvery keeps a fresh credential published well inside its
// lifetime. pkg/session keeps the one before it, so a command still holding
// that one is not cut off.
const cliRepublishEvery = session.LocalTTL / 2

// maxCLICredentialBytes is far above any real credential file.
const maxCLICredentialBytes = 1 << 16

// CLITokenPath is where a daemon with this data directory publishes the local
// command-line credential.
func CLITokenPath(dataDir string) string {
	return filepath.Join(dataDir, "cli", "token")
}

// CLICredential is the published file: the local credential and the
// fingerprint (httpserver.Fingerprint) of the leaf certificate it is to be
// sent to.
type CLICredential struct {
	Token          string `json:"token"`
	TLSFingerprint string `json:"tlsFingerprint"`
}

// errCLICredentialIncomplete reports a published file missing either half.
var errCLICredentialIncomplete = errors.New("the CLI credential file is missing its token or certificate fingerprint")

// ReadCLICredential reads the credential a daemon with this data directory
// publishes. A file with either half missing is refused: a token without its
// pin could only be sent to an unverified daemon.
func ReadCLICredential(dataDir string) (CLICredential, error) {
	// `sudo niac status` reads it as root, in a directory of the service's.
	b, err := runas.ReadFile(CLITokenPath(dataDir), maxCLICredentialBytes)
	if err != nil {
		return CLICredential{}, err
	}
	var cred CLICredential
	if err = storedfile.Format(1).Decode(b, &cred); err != nil {
		return CLICredential{}, fmt.Errorf("read %s: %w", CLITokenPath(dataDir), err)
	}
	if cred.Token == "" || cred.TLSFingerprint == "" {
		return CLICredential{}, fmt.Errorf("%s: %w", CLITokenPath(dataDir), errCLICredentialIncomplete)
	}
	return cred, nil
}

// prepareCLIToken secures the credential's directory. Start publishes the
// first credential once the listener has settled the certificate it pins.
func (s *Server) prepareCLIToken(dataDir string, trust securedir.Options) error {
	path := CLITokenPath(dataDir)
	if err := securedir.Ensure(filepath.Dir(path), trust); err != nil {
		return fmt.Errorf("secure the CLI credential directory: %w", err)
	}
	s.cliMu.Lock()
	s.cliTokenPath, s.cliTrust = path, trust
	s.cliMu.Unlock()
	return nil
}

// republishCLIToken mints a fresh credential and replaces the published file
// atomically, whatever wrote it: only this daemon accepts what it publishes.
// Before setup it removes any credential a previous run left.
func (s *Server) republishCLIToken() error {
	s.cliMu.Lock()
	defer s.cliMu.Unlock()
	if s.cliTokenPath == "" {
		return nil
	}
	local, err := s.account.IssueLocal()
	if errors.Is(err, account.ErrUnclaimed) {
		s.cliPin = ""
		return removeIfPresent(s.cliTokenPath)
	}
	if err != nil {
		return fmt.Errorf("mint the CLI credential: %w", err)
	}
	pin, err := s.servedFingerprint()
	if err != nil {
		return fmt.Errorf("fingerprint the served certificate for the CLI credential: %w", err)
	}
	published, err := storedfile.Format(1).Encode(CLICredential{Token: local.Token, TLSFingerprint: pin})
	if err != nil {
		return fmt.Errorf("encode the CLI credential: %w", err)
	}
	if err = securedir.WriteFile(s.cliTokenPath, published, s.cliTrust); err != nil {
		return fmt.Errorf("write the CLI credential: %w", err)
	}
	s.cliPin = pin
	return nil
}

// republishCLITokenAfter republishes after a change that moved the account
// epoch (setup or recovery). Failing to is logged, not returned: the change
// itself succeeded, and the next scheduled republish tries again.
func (s *Server) republishCLITokenAfter(ctx context.Context, change string) {
	if err := s.republishCLIToken(); err != nil {
		s.logger.ErrorContext(ctx, "Could not publish the CLI credential", "event", "auth.cli_credential.failed",
			"after", change, "error", err)
	}
}

// cliCredentialLoop republishes the credential on a timer until ctx ends.
func (s *Server) cliCredentialLoop(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.republishCLITokenAfter(ctx, "schedule")
		}
	}
}

// removeCLIToken deletes the published credential at shutdown.
func (s *Server) removeCLIToken() error {
	s.cliMu.Lock()
	defer s.cliMu.Unlock()
	if s.cliTokenPath == "" {
		return nil
	}
	return removeIfPresent(s.cliTokenPath)
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the CLI credential: %w", err)
	}
	return nil
}
