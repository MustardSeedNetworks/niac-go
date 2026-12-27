// SPDX-License-Identifier: BUSL-1.1

package api

// The administrator's own security settings: the authenticator-app second
// factor, its sign-in step, and password change. Every settings route needs a
// signed-in browser: an API token or the local CLI credential has no
// password to re-prove and no screen to show a secret on. Adding or removing
// a factor also needs a step-up (requireStepUp); confirming an enrolment does
// not, because only the session that began it can confirm it.

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/lockout"
	"github.com/MustardSeedNetworks/roots/pkg/passwordchange"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/totp"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// TOTPRequiredResponse answers a correct password when a code is due: the
// challenge POST /api/v1/auth/login/totp redeems, once, before ExpiresAt.
type TOTPRequiredResponse struct {
	TOTPRequired bool      `json:"totpRequired"`
	Challenge    string    `json:"challenge"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// LoginTOTPRequest is the body of POST /api/v1/auth/login/totp.
type LoginTOTPRequest struct {
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

// TOTPStatusResponse is the body of GET /api/v1/auth/totp.
type TOTPStatusResponse struct {
	Enabled bool `json:"enabled"`
}

// TOTPEnrolmentResponse is what the authenticator app needs: the secret to
// type in and the otpauth URI a QR code carries.
type TOTPEnrolmentResponse struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// TOTPCodeRequest carries an authenticator code.
type TOTPCodeRequest struct {
	Code string `json:"code"`
}

// ChangePasswordRequest is the body of POST /api/v1/auth/password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// errTOTPSignInCode is a wrong, replayed or locked-out code at sign-in. The
// three read the same (ADR 0006); the challenge is spent either way.
var errTOTPSignInCode = apierr.New(apierr.Unauthenticated, "That code is not correct.",
	fmt.Sprintf("Sign in again and enter the current code from your authenticator app. After %d failed "+
		"attempts in a row, sign-in is refused for %d minutes with this same answer.",
		account.MaxFailedLogins, int(account.LockDuration.Minutes()))).WithField("code")

// errTOTPChallengeSpent is a challenge already used or expired.
var errTOTPChallengeSpent = apierr.New(apierr.Unauthenticated, "This sign-in has expired.",
	"Sign in again with your username and password.")

// errTOTPCode is a wrong code on a settings route. It is a 403, not a 401: the
// session is still valid.
var errTOTPCode = apierr.New(apierr.PermissionDenied, "That code is not correct.",
	"Enter the current code from your authenticator app.").WithField("code")

func (s *Server) handleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	var req LoginTOTPRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	username, tokens, err := s.account.FinishTOTPSignIn(req.Challenge, req.Code)
	switch {
	case err == nil:
		authlog.Succeeded(r.Context(), s.logger, r, authlog.EventLogin, s.clientIP(r), username)
		s.startSession(w, r, username, tokens)
	case errors.Is(err, lockout.ErrLocked):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonLocked, s.clientIP(r), username)
		writeAPIError(w, r, errTOTPSignInCode)
	case errors.Is(err, totp.ErrInvalidCode):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), username)
		writeAPIError(w, r, errTOTPSignInCode)
	case errors.Is(err, session.ErrInvalidToken), errors.Is(err, totp.ErrNotEnrolled):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), username)
		writeAPIError(w, r, errTOTPChallengeSpent)
	default:
		s.accountFailure(w, r, err)
	}
}

// handleTOTP reports whether an authenticator app is enrolled.
func (s *Server) handleTOTP(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireBrowserSession(w, r); !ok {
		return
	}
	enabled, err := s.account.TOTPEnabled()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, TOTPStatusResponse{Enabled: enabled})
}

func (s *Server) handleTOTPBegin(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	enrolment, err := s.account.BeginTOTP(claims)
	switch {
	case err == nil:
		resolver().WriteJSON(w, r, http.StatusOK, TOTPEnrolmentResponse{Secret: enrolment.Secret, URI: enrolment.URI})
	case errors.Is(err, totp.ErrAlreadyEnrolled):
		writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict, "An authenticator app is already set up.",
			"Remove it first to set up another."))
	default:
		s.accountFailure(w, r, err)
	}
}

func (s *Server) handleTOTPConfirm(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req TOTPCodeRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	err := s.account.ConfirmTOTP(claims, req.Code)
	switch {
	case err == nil:
		authlog.FactorChanged(r.Context(), s.logger, r, authlog.EventFactorEnrolled, authlog.FactorTOTP,
			s.clientIP(r), claims.Username)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, totp.ErrInvalidCode):
		writeAPIError(w, r, errTOTPCode)
	case errors.Is(err, totp.ErrNoEnrolment), errors.Is(err, totp.ErrAlreadyEnrolled):
		writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict,
			"There is no authenticator setup in progress for this session.",
			"Start the setup again; it must be finished in the same browser session within 10 minutes."))
	default:
		s.accountFailure(w, r, err)
	}
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req TOTPCodeRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	err := s.account.DisableTOTP(claims, req.Code)
	switch {
	case err == nil:
		authlog.FactorChanged(r.Context(), s.logger, r, authlog.EventFactorRemoved, authlog.FactorTOTP,
			s.clientIP(r), claims.Username)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, lockout.ErrLocked):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonLocked, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errTOTPCode)
	case errors.Is(err, totp.ErrInvalidCode):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errTOTPCode)
	case errors.Is(err, totp.ErrNotEnrolled):
		writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict, "No authenticator app is set up.",
			"Reload the page to see the current settings."))
	default:
		s.accountFailure(w, r, err)
	}
}

// handleChangePassword replaces the password. The current password in the
// body is the re-proof, so the route takes no step-up. Every other session
// and the CLI credential end; the caller is answered with its new session.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req ChangePasswordRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	tokens, err := s.account.ChangePassword(r.Context(), s.clientIP(r), claims, req.CurrentPassword, req.NewPassword)
	if err == nil || errors.Is(err, passwordchange.ErrSignInAgain) {
		authlog.Succeeded(r.Context(), s.logger, r, authlog.EventPasswordChanged, s.clientIP(r), claims.Username)
		s.republishCLITokenAfter(r.Context(), "password")
	}
	if rejection, isPolicy := errors.AsType[*passwordpolicy.Rejection](err); isPolicy {
		writeAPIError(w, r, apierr.Wrap(rejection, apierr.InvalidInput, passwordRejectionMessage(rejection),
			"Choose another password and submit again.").WithField("newPassword"))
		return
	}
	switch {
	case err == nil:
		s.startSession(w, r, claims.Username, tokens)
	case errors.Is(err, passwordchange.ErrSignInAgain):
		s.account.Sessions().ClearCookies(w)
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, passwordchange.ErrLocked):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonLocked, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errStepUpPassword)
	case errors.Is(err, passwordchange.ErrWrongPassword):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errStepUpPassword)
	case errors.Is(err, passwordchange.ErrSamePassword):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput, "That is your current password.",
			"Choose a new password.").WithField("newPassword"))
	case errors.Is(err, passwordchange.ErrConcurrent):
		writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict, "The password was changed by another request.",
			"Sign in again with the new password."))
	default:
		s.accountFailure(w, r, err)
	}
}

// requireBrowserSession is the caller's browser session, or a scope refusal
// written for any other caller.
func (s *Server) requireBrowserSession(w http.ResponseWriter, r *http.Request) (session.Claims, bool) {
	claims, err := s.requestSession(r)
	if errors.Is(err, session.ErrUnavailable) {
		s.accountFailure(w, r, err)
		return session.Claims{}, false
	}
	if err != nil || claims.Kind != session.KindBrowser {
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonScope, s.clientIP(r), "")
		writeAPIError(w, r, errStepUpBrowserOnly)
		return session.Claims{}, false
	}
	return claims, true
}
