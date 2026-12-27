// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// tokenFileCheckEvery is how soon a change `niac token` makes takes effect.
const tokenFileCheckEvery = 2 * time.Second

// TokenFileResponse is the body of GET /api/v1/api-tokens: what in the token file
// does not work.
type TokenFileResponse struct {
	// Unusable names the entries NIAC cannot use.
	Unusable []string `json:"unusable,omitempty"`
	// Problem is why the token file does not load; no API token in it works.
	Problem string `json:"problem,omitempty"`
	// File is the token file, set with either of the others.
	File string `json:"file,omitempty"`
}

// tokenFileState is what the server last made of the token file.
type tokenFileState struct {
	// reading is held from reading the file to noting what was read, so that an older
	// content never replaces a newer one. It may wait for a disk; mu never does.
	reading sync.Mutex
	// read is tokenfile.ReadFile, unless a test sets it.
	read func(path string) (tokenfile.File, error)
	// mu guards the fields below.
	mu sync.Mutex
	// version is the content in use, zero when none is.
	version [sha256.Size]byte
	// problem is why the file does not load, "" while it does.
	problem string
	// unusable names the entries that are not accepted.
	unusable []string
	// missed is set when the last check could not load the file.
	missed bool
}

func (s *Server) handleAPITokens(w http.ResponseWriter, r *http.Request) {
	s.tokenFile.mu.Lock()
	response := TokenFileResponse{Problem: s.tokenFile.problem, Unusable: s.tokenFile.unusable}
	s.tokenFile.mu.Unlock()
	if response.Problem != "" || len(response.Unusable) > 0 {
		response.File = s.cfg.TokenFile
	}
	resolver().WriteJSON(w, r, http.StatusOK, response)
}

// initialTokenStore seeds the bearer-token store at construction time.
// Precedence (matches the daemon flag help):
//  1. cfg.TokenFile non-empty: load the JSON file. One that is missing or that
//     other accounts can change is an error Start returns. One that this version
//     cannot use is not: none of its tokens works, the file stays as it is, and
//     the daemon says so.
//  2. cfg.Token non-empty: a single read-write token.
//  3. Neither: empty store. Browser sessions and the local CLI credential
//     still authenticate; no request is let through without one.
//
// An entry NIAC cannot use is not one of those errors: its token does not work,
// and the daemon says so. Refusing to start would make an update onto such a file
// fail and be undone every time.
//
// If both are set we honour the file and log INFO so the operator
// knows NIAC_API_TOKEN was ignored.
func (s *Server) initialTokenStore(cfg ServerConfig) (*tokenstore.TokenStore, error) {
	if cfg.TokenFile != "" {
		file, err := tokenfile.ReadFile(cfg.TokenFile)
		if storedfile.Refused(err) {
			s.noteRefusedTokenFile(err)
			return tokenstore.NewTokenStore(nil), nil
		}
		if err != nil {
			return tokenstore.NewTokenStore(nil), fmt.Errorf("load the API token file: %w", err)
		}
		tokens := s.acceptTokens(file)
		if cfg.Token != "" {
			slog.Info("[API] Token file overrides NIAC_API_TOKEN; the env var value will be ignored",
				"path", cfg.TokenFile, "entries", len(tokens))
		}
		return tokenstore.NewTokenStore(tokens), nil
	}
	if cfg.Token != "" {
		return tokenstore.NewTokenStore(
			[]tokenstore.ScopedToken{{Value: cfg.Token, Scope: tokenstore.ScopeReadWrite}},
		), nil
	}
	return tokenstore.NewTokenStore(nil), nil
}

// acceptTokens returns the tokens of file and notes that it is in use. It says
// which entries do not work: in the log here, and in Settings (handleAPITokens).
func (s *Server) acceptTokens(file tokenfile.File) []tokenstore.ScopedToken {
	unusable := make([]string, len(file.Unusable))
	for i, entry := range file.Unusable {
		unusable[i] = entry.String()
	}
	s.tokenFile.version, s.tokenFile.problem, s.tokenFile.unusable = file.Version, "", unusable
	if len(unusable) > 0 {
		s.logger.Error("The API token file has entries NIAC cannot use, and their tokens do not work. "+
			"Remove each entry from the file and create a new token with `niac token create`",
			"event", "auth.token_file.unusable", "file", s.cfg.TokenFile, "entries", unusable)
	}

	return tokenstore.FromFile(file)
}

// ReloadTokensFromFile re-reads the configured token file and applies
// the result. Returns (count, error). On error no token of the file is accepted
// any more: deleting it revokes them all.
//
// If ServerConfig.TokenFile is empty this is a no-op that returns 0
// with no error — the daemon's SIGHUP handler distinguishes the
// file-mode and env-mode paths.
func (s *Server) ReloadTokensFromFile() (int, error) {
	if s.cfg.TokenFile == "" {
		return 0, nil
	}
	s.tokenFile.reading.Lock()
	defer s.tokenFile.reading.Unlock()
	file, err := s.readTokenFile()
	s.tokenFile.mu.Lock()
	defer s.tokenFile.mu.Unlock()
	if err != nil {
		s.refuseTokenFile(err)
		return 0, err
	}
	tokens := s.acceptTokens(file)
	s.SetTokens(tokens)
	return len(tokens), nil
}

func (s *Server) readTokenFile() (tokenfile.File, error) {
	if s.tokenFile.read != nil {
		return s.tokenFile.read(s.cfg.TokenFile)
	}
	return tokenfile.ReadFile(s.cfg.TokenFile)
}

// refuseTokenFile stops accepting the tokens of a file that does not load. The
// caller holds tokenFile.mu.
func (s *Server) refuseTokenFile(err error) {
	s.SetTokens(nil)
	s.noteRefusedTokenFile(err)
}

// noteRefusedTokenFile says in the log and in Settings why no token works.
func (s *Server) noteRefusedTokenFile(err error) {
	s.tokenFile.version, s.tokenFile.problem, s.tokenFile.unusable = [sha256.Size]byte{}, err.Error(), nil
	s.logger.Error("The API token file does not load, so no API token is accepted until it does",
		"event", "auth.token_file.refused", "file", s.cfg.TokenFile, "error", err)
}

// tokenFileLoop applies a change to the token file while the server runs, so a
// token that was made works, and one that was revoked stops working, without a
// restart.
func (s *Server) tokenFileLoop(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.checkTokenFile()
		}
	}
}

// checkTokenFile applies the token file if its content is not the one in use. A
// file that does not load is refused only when the next check cannot load it
// either: an editor that is saving it may have removed it or written half.
func (s *Server) checkTokenFile() {
	s.tokenFile.reading.Lock()
	defer s.tokenFile.reading.Unlock()
	file, err := s.readTokenFile()
	s.tokenFile.mu.Lock()
	defer s.tokenFile.mu.Unlock()
	missedBefore := s.tokenFile.missed
	s.tokenFile.missed = err != nil
	switch {
	case err != nil:
		if missedBefore && s.tokenFile.problem != err.Error() {
			s.refuseTokenFile(err)
		}
	case file.Version != s.tokenFile.version:
		tokens := s.acceptTokens(file)
		s.SetTokens(tokens)
		s.logger.Info("API tokens reloaded", "event", "auth.token_file.reloaded", "tokens", len(tokens))
	}
}
