// SPDX-License-Identifier: BUSL-1.1

package api

// Password recovery with a passkey ("Forgot password"): begin and finish prove
// the passkey and earn a grant, complete spends it on a new password. They run
// before there is a session, so they take no CSRF token; the auth limiter
// bounds them and the ceremony cookie ties them to one browser. A refused proof
// is logged as auth.forbidden but does not count toward the password lock.

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

var (
	errPasskeyRecovery = apierr.New(apierr.Unauthenticated, "The passkey could not be verified.",
		"Use a passkey registered for this daemon, or recover with a token from the host.")
	errRecoveryGrant = apierr.New(apierr.Unauthenticated, "The passkey proof is missing or has expired.",
		"Start again and use your passkey; the new password must follow within 5 minutes, in the same browser.")
	errRecoveryBusy = apierr.New(apierr.RateLimited, "Too many password recoveries are in progress.",
		"Wait a few minutes, then start again.")
)

func (s *Server) handlePasskeyRecoveryBegin(w http.ResponseWriter, r *http.Request) {
	options, cookie, err := s.account.BeginPasskeyRecovery()
	if err != nil {
		s.passkeyFailure(w, r, err)
		return
	}
	setCeremonyCookie(w, cookie)
	resolver().WriteJSON(w, r, http.StatusOK, options.Response)
}

func (s *Server) handlePasskeyRecoveryFinish(w http.ResponseWriter, r *http.Request) {
	grant, cookie, err := s.account.FinishPasskeyRecovery(r)
	if cookie != nil {
		setCeremonyCookie(w, cookie)
	}
	switch {
	case err == nil:
		resolver().WriteJSON(w, r, http.StatusOK, grant)
	case errors.Is(err, account.ErrPasskeyRejected), errors.Is(err, account.ErrNoCeremony):
		s.recoveryForbidden(r)
		writeAPIError(w, r, errPasskeyRecovery)
	case errors.Is(err, recovery.ErrGrantCapacity):
		writeAPIError(w, r, errRecoveryBusy)
	default:
		s.passkeyFailure(w, r, err)
	}
}

func (s *Server) handlePasskeyRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	var req recovery.PasskeyCompleteRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	username, cookie, err := s.account.RecoverWithPasskey(r, s.clientIP(r), req)
	if cookie != nil {
		setCeremonyCookie(w, cookie)
	}
	switch {
	case err == nil:
		authlog.Succeeded(r.Context(), s.logger.With("factor", string(authlog.FactorPasskey)), r,
			authlog.EventRecovery, s.clientIP(r), username)
		s.republishCLITokenAfter(r.Context(), "recovery")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, recovery.ErrNoGrant):
		s.recoveryForbidden(r)
		writeAPIError(w, r, errRecoveryGrant)
	default:
		s.accountFailure(w, r, err)
	}
}

func (s *Server) recoveryForbidden(r *http.Request) {
	authlog.Forbidden(r.Context(), s.logger.With("factor", string(authlog.FactorPasskey), "source", "recovery"), r,
		authlog.ReasonCredentials, s.clientIP(r), "")
}
