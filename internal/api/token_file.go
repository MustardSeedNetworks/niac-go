// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// tokenFileCheckEvery is how soon a change `niac token` makes takes effect.
const tokenFileCheckEvery = 2 * time.Second

// oldTokenAdvice is what to do about entries in the earlier token file format.
const oldTokenAdvice = "Convert each with `niac token hash --save`; docs/BREAKING_CHANGES.md has the command."

// TokenFileResponse is the body of GET /api/v1/api-tokens: whether the token
// file still holds tokens in the earlier format, which NIAC does not accept.
type TokenFileResponse struct {
	// NotAccepted is how many entries are in the earlier format.
	NotAccepted int `json:"notAccepted"`
	// File is the token file, set when an entry in it is not accepted.
	File string `json:"file,omitempty"`
}

func (s *Server) handleAPITokens(w http.ResponseWriter, r *http.Request) {
	response := TokenFileResponse{NotAccepted: int(s.oldTokens.Load())}
	if response.NotAccepted > 0 {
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
		file, err := tokenstore.ReadFile(cfg.TokenFile)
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
func (s *Server) acceptTokens(file tokenstore.File) []tokenstore.ScopedToken {
	tokens, old := file.Accepted()
	s.oldTokens.Store(int64(old))
	if old > 0 {
		s.logger.Error("API tokens in the earlier file format are not accepted. "+oldTokenAdvice,
			"event", "auth.token_file.old_format", "file", s.cfg.TokenFile, "tokens", old)
	}

	return tokens
}

// ReloadTokensFromFile re-reads the configured token file and applies
// the result. Returns (count, error). On error the previous tokens
// remain active (the caller should log and continue serving).
//
// If ServerConfig.TokenFile is empty this is a no-op that returns 0
// with no error — the daemon's SIGHUP handler distinguishes the
// file-mode and env-mode paths.
func (s *Server) ReloadTokensFromFile() (int, error) {
	if s.cfg.TokenFile == "" {
		return 0, nil
	}
	file, err := tokenstore.ReadFile(s.cfg.TokenFile)
	if err != nil {
		return 0, err
	}
	tokens := s.acceptTokens(file)
	s.SetTokens(tokens)
	return len(tokens), nil
}

// tokenFileLoop applies a change to the token file while the server runs, so a
// token that was made works and one that was revoked stops working without a
// restart. A file that does not load leaves the previous tokens active.
func (s *Server) tokenFileLoop(ctx context.Context, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	seen := fileVersion(s.cfg.TokenFile)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
		version := fileVersion(s.cfg.TokenFile)
		if version == seen {
			continue
		}
		seen = version
		if count, err := s.ReloadTokensFromFile(); err != nil {
			s.logger.ErrorContext(ctx, "The API token file did not load; the previous tokens stay in use",
				"event", "auth.token_file.refused", "error", err)
		} else {
			s.logger.InfoContext(ctx, "API tokens reloaded", "event", "auth.token_file.reloaded", "tokens", count)
		}
	}
}

// fileVersion tells one version of a file from the next; zero for no file.
func fileVersion(path string) [2]int64 {
	info, err := os.Stat(path)
	if err != nil {
		return [2]int64{}
	}

	return [2]int64{info.ModTime().UnixNano(), info.Size()}
}
