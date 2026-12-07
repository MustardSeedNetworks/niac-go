// SPDX-License-Identifier: BUSL-1.1

package api

// The human login surface: first-run setup, password login, refresh, logout
// and recovery. The account leaf owns the mechanism; these handlers own the
// wire. Every refusal of a password is "invalid credentials" on the wire,
// whatever the cause; the log line (event=auth.forbidden) says which.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// maxAuthBodySize caps login, setup and recovery bodies: a username, a
// password of at most 1 KiB and a code.
const maxAuthBodySize = 4 << 10

// SetupStatusResponse is the body of GET /api/v1/setup/status.
type SetupStatusResponse struct {
	NeedsSetup bool `json:"needsSetup"`
	// SetupCodeFile is where the operator reads the one-time setup code on
	// the daemon's host. Empty once set up.
	SetupCodeFile   string     `json:"setupCodeFile,omitempty"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
	DefaultUsername string     `json:"defaultUsername,omitempty"`
}

// SetupCompleteRequest is the body of POST /api/v1/setup/complete.
type SetupCompleteRequest struct {
	Code     string `json:"code"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginRequest is the body of POST /api/v1/auth/login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// RecoveryStatusResponse is the body of GET /api/v1/recovery/status.
type RecoveryStatusResponse struct {
	Active bool `json:"active"`
	// TokenFile is where the operator reads the recovery token, while one is
	// outstanding.
	TokenFile string `json:"tokenFile,omitempty"`
	// TriggerFile is the file the operator creates on the host to ask for a
	// token. Empty before setup, when there is nothing to recover.
	TriggerFile string     `json:"triggerFile,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
}

// RecoveryCompleteRequest is the body of POST /api/v1/recovery/complete.
type RecoveryCompleteRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.account.SetupStatus()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	resp := SetupStatusResponse{NeedsSetup: status.NeedsSetup, SetupCodeFile: "", ExpiresAt: nil, DefaultUsername: ""}
	if status.NeedsSetup {
		resp.SetupCodeFile, resp.ExpiresAt, resp.DefaultUsername = status.CodeFile, &status.ExpiresAt, account.DefaultUsername
	}
	s.writeJSON(w, resp)
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	var req SetupCompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	tokens, err := s.account.Setup(r.Context(), s.clientIP(r), req.Code, req.Username, req.Password)
	switch {
	case err == nil:
		s.startSession(w, req.Username, tokens)
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrExpired):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeError(w, r, http.StatusForbidden, "setup_code_invalid",
			"The setup code does not match or has expired. Read the setup code file again.", nil)
	case errors.Is(err, setupcode.ErrNoCode), errors.Is(err, account.ErrClaimed):
		writeError(w, r, http.StatusConflict, "already_set_up", "NIAC is already set up. Sign in instead.", nil)
	default:
		s.accountFailure(w, r, err)
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	tokens, err := s.account.Login(r.Context(), s.clientIP(r), req.Username, req.Password)
	switch {
	case err == nil:
		s.logger.InfoContext(r.Context(), "Signed in", "event", "auth.login", "username", req.Username,
			"clientIP", s.clientIP(r))
		s.startSession(w, req.Username, tokens)
	case errors.Is(err, lockout.ErrLocked):
		authlog.Forbidden(
			r.Context(),
			s.logger,
			r,
			authlog.ReasonLocked,
			s.clientIP(r),
			s.loggableUsername(req.Username),
		)
		writeInvalidCredentials(w, r)
	case errors.Is(err, lockout.ErrInvalidCredentials):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r),
			s.loggableUsername(req.Username))
		writeInvalidCredentials(w, r)
	default:
		s.accountFailure(w, r, err)
	}
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	sessions := s.account.Sessions()
	refresh, ok := sessions.RefreshToken(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "No session to refresh", nil)
		return
	}
	tokens, err := sessions.Refresh(refresh)
	if err != nil {
		sessions.ClearCookies(w)
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "The session has ended. Sign in again.", nil)
		return
	}
	claims, err := sessions.Authenticate(tokens.Access)
	if err != nil {
		sessions.ClearCookies(w)
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "The session has ended. Sign in again.", nil)
		return
	}
	s.startSession(w, claims.Username, tokens)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if username := s.account.Sessions().Logout(w, r); username != "" {
		s.logger.InfoContext(r.Context(), "Signed out", "event", "auth.logout", "username", username)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.account.RecoveryStatus()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	resp := RecoveryStatusResponse{
		Active:      status.Active,
		TokenFile:   "",
		TriggerFile: status.TriggerFile,
		ExpiresAt:   nil,
	}
	if status.Active {
		resp.TokenFile, resp.ExpiresAt = status.TokenFile, &status.ExpiresAt
	}
	s.writeJSON(w, resp)
}

func (s *Server) handleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	var req RecoveryCompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	err := s.account.Recover(r.Context(), s.clientIP(r), req.Token, req.Password)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, recovery.ErrMismatch), errors.Is(err, recovery.ErrExpired),
		errors.Is(err, recovery.ErrNoToken), errors.Is(err, account.ErrUnclaimed):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeError(w, r, http.StatusForbidden, "recovery_token_invalid",
			"The recovery token does not match or has expired.", nil)
	default:
		s.accountFailure(w, r, err)
	}
}

// startSession sets the session cookies and reports who is signed in, in the
// shape GET /api/v1/auth/scope uses.
func (s *Server) startSession(w http.ResponseWriter, username string, tokens session.Tokens) {
	s.account.Sessions().SetCookies(w, tokens)
	s.writeJSON(w, AuthScopeResponse{Scope: tokenstore.ScopeAdmin.String(), Username: username})
}

// loggableUsername is the submitted username when it names the account, and
// empty otherwise: an unknown "username" is often a mistyped password.
func (s *Server) loggableUsername(submitted string) string {
	if s.account.IsUsername(submitted) {
		return submitted
	}
	return ""
}

// writeInvalidCredentials is the one answer to a refused sign-in: wrong
// username, wrong password and a locked account read the same, so the answer
// never tells a caller which username exists (ADR 0006). The hint states the
// lockout rule instead.
func writeInvalidCredentials(w http.ResponseWriter, r *http.Request) {
	writeErrorResponse(w, r, http.StatusUnauthorized, ErrorResponse{
		Error:   "invalid_credentials",
		Message: "Invalid username or password",
		Hint: fmt.Sprintf("Check the username and password and try again. After %d failed sign-ins in a row, "+
			"sign-in is refused for %d minutes with this same answer.",
			account.MaxFailedLogins, int(account.LockDuration.Minutes())),
	})
}

// accountFailure answers the errors shared by every account handler: a
// rejected password or username is the caller's to fix, a busy guard is a
// retry, and anything else is the daemon's fault and is logged as such.
func (s *Server) accountFailure(w http.ResponseWriter, r *http.Request, err error) {
	if rejection, ok := errors.AsType[*passwordpolicy.Rejection](err); ok {
		writeError(w, r, http.StatusBadRequest, "password_rejected", passwordRejectionMessage(rejection),
			[]ErrorDetail{{Field: "password", Issue: rejection.Error(), Value: ""}})
		return
	}
	switch {
	case errors.Is(err, account.ErrUsername):
		writeError(w, r, http.StatusBadRequest, "invalid_username", "Usernames are 1 to 64 characters without spaces.",
			[]ErrorDetail{{Field: "username", Issue: "invalid", Value: ""}})
	case errors.Is(err, lockout.ErrBusy):
		// The guard waits two seconds for a hashing slot before refusing.
		w.Header().Set("Retry-After", "2")
		writeError(w, r, http.StatusTooManyRequests, "rate_limit_exceeded",
			"Too many sign-in attempts at once. Try again in a moment.", nil)
	default:
		s.logger.ErrorContext(r.Context(), "[API] Account operation failed", "event", "auth.error",
			"path", r.URL.Path, "error", err)
		writeError(w, r, http.StatusInternalServerError, "auth_unavailable",
			"Sign-in is unavailable. Check the daemon log.", nil)
	}
}

func passwordRejectionMessage(r *passwordpolicy.Rejection) string {
	switch {
	case errors.Is(r, passwordpolicy.ErrTooShort):
		return "Use at least " + strconv.Itoa(passwordpolicy.MinLength) + " characters."
	case errors.Is(r, passwordpolicy.ErrTooLong):
		return "That password is too long."
	case errors.Is(r, passwordpolicy.ErrBreached):
		return "That password appears in known breaches. Choose another."
	default:
		return "That password is too easy to guess. Use a longer passphrase."
	}
}
