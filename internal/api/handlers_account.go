// SPDX-License-Identifier: BUSL-1.1

package api

// The human login surface: first-run setup, password login, refresh, logout
// and recovery (the second factor and password change are handlers_factors.go). The account leaf owns the mechanism; these handlers own the
// wire. Every refusal of a password is "invalid credentials" on the wire,
// whatever the cause; the log line (event=auth.forbidden) says which.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
)

// maxAuthBodySize caps login, setup and recovery bodies: a username, a
// password of at most 1 KiB and a code.
const maxAuthBodySize = 4 << 10

// LoginRequest is the body of POST /api/v1/auth/login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleSetupStatus answers setupcode.Status: how to read the code while
// setup is pending, and only {"needsSetup":false} once claimed.
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.account.SetupStatus()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, status)
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	var req setupcode.CompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	tokens, err := s.account.Setup(r.Context(), s.clientIP(r), req.Code, req.Username, req.Password, req.Updates)
	switch {
	case err == nil:
		s.republishCLITokenAfter(r.Context(), "setup")
		s.account.Sessions().SetCookies(w, tokens)
		resolver().WriteJSON(w, r, http.StatusOK, SetupCompleteResponse{
			AuthScopeResponse: sessionScope(req.Username), KeptTokens: s.keptTokens(),
		})
	case errors.Is(err, setupcode.ErrUpdates):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
			`Choose whether updates are on or off.`,
			`Send "updates": "on" or "off".`).WithField("updates"))
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrExpired):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, apierr.New(apierr.PermissionDenied,
			"The setup code does not match or has expired.",
			"Reload the setup page and run the command it shows to read the current code; "+
				"a code that expired is replaced when the page reloads.").WithField("code"))
	case errors.Is(err, setupcode.ErrNoCode), errors.Is(err, credstore.ErrClaimed):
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
	signIn, err := s.account.Login(r.Context(), s.clientIP(r), req.Username, req.Password)
	switch {
	case err == nil && signIn.Challenge != nil:
		resolver().WriteJSON(w, r, http.StatusOK, TOTPRequiredResponse{
			TOTPRequired: true, Challenge: signIn.Challenge.Token, ExpiresAt: signIn.Challenge.Expires,
		})
	case err == nil:
		authlog.Succeeded(r.Context(), s.logger, r, authlog.EventLogin, s.clientIP(r), req.Username)
		s.startSession(w, r, req.Username, signIn.Tokens)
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

// handleRefresh trades the refresh cookie for a new session pair. Two tabs share
// one cookie, so the slower one can present a token the other has just spent.
// That is a conflict to retry, not an ended session: a 401 would show it
// sign-in, and clearing the cookies would delete the pair the winner was given.
func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	sessions := s.account.Sessions()
	tokens, err := sessions.RefreshCookies(w, r)
	switch {
	case err == nil:
	case errors.Is(err, session.ErrRotated):
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			"Another tab has just renewed this session.", "Try again."))
		return
	case errors.Is(err, session.ErrNoToken):
		writeAPIError(w, r, errSessionEnded)
		return
	case errors.Is(err, session.ErrInvalidToken):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, errSessionEnded)
		return
	default:
		s.accountFailure(w, r, err)
		return
	}
	claims, err := sessions.Authenticate(tokens.Access)
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	writeSession(w, r, claims.Username)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if username := s.account.Sessions().Logout(w, r); username != "" {
		authlog.Succeeded(r.Context(), s.logger, r, authlog.EventLogout, s.clientIP(r), username)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.account.RecoveryStatus()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, status)
}

func (s *Server) handleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	var req recovery.CompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	username, err := s.account.Recover(r.Context(), s.clientIP(r), req.Token, req.Password)
	switch {
	case err == nil:
		authlog.Succeeded(r.Context(), s.logger, r, authlog.EventRecovery, s.clientIP(r), username)
		s.republishCLITokenAfter(r.Context(), "recovery")
		s.writeRecovered(w, r)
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

// KeptTokens is the API tokens that work whatever happens to the human account:
// a recovery leaves them in force, and a token file can be there before setup.
type KeptTokens struct {
	APITokens int `json:"apiTokens"`
	// APITokensInFile is true for the tokens `niac token revoke` removes, and
	// false for the one the daemon was started with.
	APITokensInFile bool `json:"apiTokensInFile"`
}

// SetupCompleteResponse is the body of POST /api/v1/setup/complete.
type SetupCompleteResponse struct {
	AuthScopeResponse
	KeptTokens
}

func (s *Server) keptTokens() KeptTokens {
	return KeptTokens{APITokens: s.tokens.Len(), APITokensInFile: s.cfg.TokenFile != ""}
}

func (s *Server) writeRecovered(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, s.keptTokens())
}

// startSession sets the session cookies and reports who is signed in, in the
// shape GET /api/v1/auth/scope uses.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request, username string, tokens session.Tokens) {
	s.account.Sessions().SetCookies(w, tokens)
	writeSession(w, r, username)
}

func writeSession(w http.ResponseWriter, r *http.Request, username string) {
	resolver().WriteJSON(w, r, http.StatusOK, sessionScope(username))
}

func sessionScope(username string) AuthScopeResponse {
	return AuthScopeResponse{Scope: tokenstore.ScopeAdmin.String(), Username: username}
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

// errAccountUnreadable refuses a request whose session goes on, but whose
// account cannot be read just now.
var errAccountUnreadable = apierr.New(apierr.Unavailable,
	"NIAC could not read its administrator account just now.",
	"Try again in a moment. If this goes on, restart the daemon.")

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
	case errors.Is(err, credstore.ErrSessionEnded):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, apierr.Wrap(err, apierr.Unauthenticated, "Your session has ended.", "Sign in again."))
	case errors.Is(err, session.ErrUnavailable):
		writeAPIError(w, r, errAccountUnreadable.WithCause(err))
	case errors.Is(err, credstore.ErrUsername):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput, "That username is not valid.",
			"Use 1 to 64 characters without spaces.").WithField("username"))
	case errors.Is(err, account.ErrSetupCode):
		writeAPIError(w, r, setupcode.Unavailable("niac", err))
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
