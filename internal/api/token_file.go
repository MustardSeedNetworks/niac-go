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
	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// tokenFileCheckEvery is how soon a change `niac token` makes takes effect.
const tokenFileCheckEvery = 2 * time.Second

// oldTokenAdvice is what to do about entries in the earlier token file format.
const oldTokenAdvice = "Convert each with `niac token hash --save`; docs/BREAKING_CHANGES.md has the command."

// TokenFileResponse is the body of GET /api/v1/api-tokens: which API tokens an
// administrator expects to work and NIAC does not accept.
type TokenFileResponse struct {
	// NotAccepted is how many entries are in the earlier format.
	NotAccepted int `json:"notAccepted"`
	// Problem is why the token file does not load; no API token in it works.
	Problem string `json:"problem,omitempty"`
	// File is the token file, set with either of the others.
	File string `json:"file,omitempty"`
}

// tokenFileState is what the server last made of the token file.
type tokenFileState struct {
	mu sync.Mutex
	// version is the content in use, zero when none is.
	version [sha256.Size]byte
	// old counts the entries that are not accepted for their format.
	old int
	// problem is why the file does not load, "" while it does.
	problem string
	// missed is set when the last check could not load the file.
	missed bool
}

func (s *Server) handleAPITokens(w http.ResponseWriter, r *http.Request) {
	s.tokenFile.mu.Lock()
	response := TokenFileResponse{NotAccepted: s.tokenFile.old, Problem: s.tokenFile.problem}
	s.tokenFile.mu.Unlock()
	if response.NotAccepted > 0 || response.Problem != "" {
		response.File = s.cfg.TokenFile
	}
	resolver().WriteJSON(w, r, http.StatusOK, response)
}

// initialTokenStore seeds the bearer-token store at construction time.
// Precedence (matches the daemon flag help):
//  1. cfg.TokenFile non-empty: load the JSON file. A file that does not load
//     is an error Start returns: an operator who configured tokens never gets
//     a daemon running without them, on any bind.
//  2. cfg.Token non-empty: a single read-write token.
//  3. Neither: empty store. Browser sessions and the local CLI credential
//     still authenticate; no request is let through without one.
//
// Entries in the earlier format are the exception to 1: they are not accepted,
// and the daemon starts without them. Refusing to start would make every
// in-place update to this format fail and roll back. No request is let through
// for want of a token.
//
// If both are set we honour the file and log INFO so the operator
// knows NIAC_API_TOKEN was ignored.
func (s *Server) initialTokenStore(cfg ServerConfig) (*tokenstore.TokenStore, error) {
	if cfg.TokenFile != "" {
		file, err := tokenfile.ReadFile(cfg.TokenFile)
		if err != nil {
			return tokenstore.NewTokenStore(nil), fmt.Errorf("load the API token file %s: %w", cfg.TokenFile, err)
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

// acceptTokens returns the tokens of file that NIAC admits, and says so about
// the rest: in the log here, and in Settings through handleAPITokens.
func (s *Server) acceptTokens(file tokenfile.File) []tokenstore.ScopedToken {
	tokens, old := tokenstore.FromFile(file)
	s.tokenFile.version, s.tokenFile.old, s.tokenFile.problem = file.Version, old, ""
	if old > 0 {
		s.logger.Error("API tokens in the earlier file format are not accepted. "+oldTokenAdvice,
			"event", "auth.token_file.old_format", "file", s.cfg.TokenFile, "tokens", old)
	}

	return tokens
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
	s.tokenFile.mu.Lock()
	defer s.tokenFile.mu.Unlock()
	file, err := tokenfile.ReadFile(s.cfg.TokenFile)
	if err != nil {
		s.refuseTokenFile(err)
		return 0, err
	}
	tokens := s.acceptTokens(file)
	s.SetTokens(tokens)
	return len(tokens), nil
}

// refuseTokenFile stops accepting the tokens of a file that does not load. The
// caller holds tokenFile.mu.
func (s *Server) refuseTokenFile(err error) {
	s.SetTokens(nil)
	s.tokenFile.version, s.tokenFile.old, s.tokenFile.problem = [sha256.Size]byte{}, 0, err.Error()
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
	s.tokenFile.mu.Lock()
	defer s.tokenFile.mu.Unlock()
	file, err := tokenfile.ReadFile(s.cfg.TokenFile)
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
