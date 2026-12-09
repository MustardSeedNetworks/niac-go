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

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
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
	SetupCodeFile string `json:"setupCodeFile,omitempty"`
	// SetupCodeCommand prints the code on the host, for this platform and the
	// daemon's account (sudo, sudo -u, or an administrator PowerShell).
	SetupCodeCommand string     `json:"setupCodeCommand,omitempty"`
	ExpiresAt        *time.Time `json:"expiresAt,omitempty"`
	DefaultUsername  string     `json:"defaultUsername,omitempty"`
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
	// TokenCommand prints the token on the host.
	TokenCommand string `json:"tokenCommand,omitempty"`
	// TriggerFile is the file the operator creates on the host to ask for a
	// token. Empty before setup, when there is nothing to recover.
	TriggerFile string `json:"triggerFile,omitempty"`
	// TriggerCommand creates the trigger file on the host.
	TriggerCommand string     `json:"triggerCommand,omitempty"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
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
	resp := SetupStatusResponse{
		NeedsSetup: status.NeedsSetup, SetupCodeFile: "", SetupCodeCommand: "", ExpiresAt: nil, DefaultUsername: "",
	}
	if status.NeedsSetup {
		resp.SetupCodeFile, resp.ExpiresAt, resp.DefaultUsername = status.CodeFile, &status.ExpiresAt, account.DefaultUsername
		resp.SetupCodeCommand = securedir.ReadCommand(status.CodeFile)
	}
	resolver().WriteJSON(w, r, http.StatusOK, resp)
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	var req SetupCompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	tokens, err := s.account.Setup(r.Context(), s.clientIP(r), req.Code, req.Username, req.Password)
	switch {
	case err == nil:
		s.republishCLITokenAfter(r.Context(), "setup")
		s.startSession(w, r, req.Username, tokens)
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrExpired):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, apierr.New(apierr.PermissionDenied,
			"The setup code does not match or has expired.",
			"Reload the setup page and run the command it shows to read the current code; "+
				"a code that expired is replaced when the page reloads.").WithField("code"))
	case errors.Is(err, setupcode.ErrNoCode), errors.Is(err, account.ErrClaimed):
		writeAPIError(w, r, apierr.New(apierr.Conflict, "NIAC is already set up.", "Sign in instead."))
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
		s.startSession(w, r, req.Username, tokens)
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
		writeAPIError(w, r, errSessionEnded)
		return
	}
	tokens, err := sessions.Refresh(refresh)
	if err != nil {
		sessions.ClearCookies(w)
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, errSessionEnded)
		return
	}
	claims, err := sessions.Authenticate(tokens.Access)
	if err != nil {
		sessions.ClearCookies(w)
		writeAPIError(w, r, errSessionEnded)
		return
	}
	s.startSession(w, r, claims.Username, tokens)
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
		Active:         status.Active,
		TokenFile:      "",
		TokenCommand:   "",
		TriggerFile:    status.TriggerFile,
		TriggerCommand: "",
		ExpiresAt:      nil,
	}
	if status.TriggerFile != "" {
		resp.TriggerCommand = securedir.CreateCommand(status.TriggerFile)
	}
	if status.Active {
		resp.TokenFile, resp.ExpiresAt = status.TokenFile, &status.ExpiresAt
		resp.TokenCommand = securedir.ReadCommand(status.TokenFile)
	}
	resolver().WriteJSON(w, r, http.StatusOK, resp)
}

func (s *Server) handleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	var req RecoveryCompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	err := s.account.Recover(r.Context(), s.clientIP(r), req.Token, req.Password)
	switch {
	case err == nil:
		s.republishCLITokenAfter(r.Context(), "recovery")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, recovery.ErrMismatch), errors.Is(err, recovery.ErrExpired),
		errors.Is(err, recovery.ErrNoToken), errors.Is(err, account.ErrUnclaimed):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, apierr.New(apierr.PermissionDenied,
			"The recovery token does not match or has expired.",
			"Create the recovery trigger file again on the host (the recovery page names it), "+
				"then enter the new token from the file it writes.").WithField("token"))
	default:
		s.accountFailure(w, r, err)
	}
}

// startSession sets the session cookies and reports who is signed in, in the
// shape GET /api/v1/auth/scope uses.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, username string, tokens session.Tokens) {
	s.account.Sessions().SetCookies(w, tokens)
	resolver().WriteJSON(w, r, http.StatusOK, AuthScopeResponse{Scope: tokenstore.ScopeAdmin.String(), Username: username})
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
	writeAPIError(w, r, apierr.New(apierr.Unauthenticated, "Invalid username or password.",
		fmt.Sprintf("Check the username and password and try again. After %d failed sign-ins in a row, "+
			"sign-in is refused for %d minutes with this same answer.",
			account.MaxFailedLogins, int(account.LockDuration.Minutes()))))
}

// errSessionEnded refuses a refresh with no live session behind it.
var errSessionEnded = apierr.New(apierr.Unauthenticated, "The session has ended.", "Sign in again.")

// accountFailure answers the errors shared by every account handler: a
// rejected password or username is the caller's to fix, a busy guard is a
// retry, and anything else is the daemon's fault and is logged as such.
func (s *Server) accountFailure(w http.ResponseWriter, r *http.Request, err error) {
	if rejection, ok := errors.AsType[*passwordpolicy.Rejection](err); ok {
		writeAPIError(w, r, apierr.Wrap(rejection, apierr.InvalidInput, passwordRejectionMessage(rejection),
			"Choose another password and submit again.").WithField("password"))
		return
	}
	switch {
	case errors.Is(err, account.ErrUsername):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput, "That username is not valid.",
			"Use 1 to 64 characters without spaces.").WithField("username"))
	case errors.Is(err, lockout.ErrBusy):
		writeAPIError(w, r, apierr.Wrap(err, apierr.RateLimited, "Too many sign-in attempts at once.",
			"Wait a moment, then try again.").WithRetryAfter(lockoutBusyRetry))
	default:
		writeAPIError(
			w,
			r,
			internalFault(err, "Sign-in is unavailable: the daemon could not complete the account operation."),
		)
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

// lockoutBusyRetry is the retry advice when every hashing slot is busy: the
// guard waits this long for one before refusing.
const lockoutBusyRetry = 2 * time.Second
