// SPDX-License-Identifier: BUSL-1.1

package api

// Password step-up for actions that change the host (ADR 0010). A browser
// session asks POST /api/v1/auth/step-up with the administrator's password and
// sends the token it gets back in the StepUpHeader of the one sensitive
// request it confirms. requireStepUp guards those routes.

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
	"github.com/MustardSeedNetworks/foundation/pkg/lockout"
	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// StepUpHeader carries a step-up token on the sensitive request it confirms.
const StepUpHeader = "X-Niac-Step-Up"

// StepUpRequest is the body of POST /api/v1/auth/step-up.
type StepUpRequest struct {
	Password string `json:"password"`
}

// StepUpResponse is the single-use token and when it stops being accepted.
type StepUpResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// errStepUpBrowserOnly refuses step-up to a caller that is not a signed-in
// browser: an API token has no password to re-enter, and the local CLI
// credential needs none (see requireStepUp).
var errStepUpBrowserOnly = apierr.New(apierr.PermissionDenied,
	"Only a signed-in administrator in the web UI can confirm this action with a password.",
	"Sign in to the NIAC web UI and run the action there, or run the matching `niac` command on the daemon's host.")

// errStepUpRequired asks the caller to re-enter the password. The field names
// the header, so a client tells this refusal apart from any other 403 and
// prompts instead of failing.
var errStepUpRequired = apierr.New(apierr.PermissionDenied,
	"This action changes the host, so NIAC needs your password again.",
	fmt.Sprintf("Enter your NIAC password to confirm; the confirmation is good for one action within %d minutes.",
		int(account.StepUpLifetime.Minutes()))).
	WithField(StepUpHeader)

// errStepUpPassword is a wrong password at the step-up prompt. It is a 403,
// not a 401: the session is still valid, so the client must not try to
// refresh it or sign the operator out.
var errStepUpPassword = apierr.New(apierr.PermissionDenied, "That password is not correct.",
	fmt.Sprintf("Re-enter your NIAC password. After %d wrong passwords in a row, sign-in and confirmation "+
		"are refused for %d minutes.", account.MaxFailedLogins, int(account.LockDuration.Minutes()))).
	WithField("password")

// handleStepUp re-checks the administrator's password for the caller's
// browser session and returns a step-up token. The password is never logged.
func (s *Server) handleStepUp(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requestSession(r)
	if !ok || claims.Kind != session.KindBrowser {
		writeAPIError(w, r, errStepUpBrowserOnly)
		return
	}
	var req StepUpRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	token, expires, err := s.account.StepUp(r.Context(), s.clientIP(r), claims, req.Password)
	switch {
	case err == nil:
		s.logger.InfoContext(r.Context(), "Password re-entered to confirm a sensitive action",
			"event", "auth.step_up", "username", claims.Username, "clientIP", s.clientIP(r))
		resolver().WriteJSON(w, r, http.StatusOK, StepUpResponse{Token: token, ExpiresAt: expires})
	case errors.Is(err, lockout.ErrLocked):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonLocked, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errStepUpPassword)
	case errors.Is(err, lockout.ErrInvalidCredentials):
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonCredentials, s.clientIP(r), claims.Username)
		writeAPIError(w, r, errStepUpPassword)
	default:
		s.accountFailure(w, r, err)
	}
}

// requireStepUp guards a handler whose mutating methods change the host
// (foundation stepup.Store.Require). Safe methods pass. A browser session must
// present a step-up token minted for it; the token is spent whether or not the
// action then succeeds. The local CLI credential passes without one: reading
// it needs the daemon's account or root on the host, the same proof
// `sudo niac …` asks for. An API token is refused: it has no password to
// re-enter.
func (s *Server) requireStepUp(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The account opens at Start, after the routes are built.
		if s.account == nil {
			if isSafeMethod(r.Method) {
				next(w, r)
				return
			}
			s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
			return
		}
		s.account.StepUps().Require(StepUpHeader, s.account.Sessions().AuthenticateRequest, s.refuseStepUp)(next).
			ServeHTTP(w, r)
	}
}

// refuseStepUp writes a step-up refusal. A caller without a browser session is
// audited as a scope denial; a missing or spent token only asks for the
// password again.
func (s *Server) refuseStepUp(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, stepup.ErrBrowserOnly) {
		authlog.Forbidden(r.Context(), s.logger, r, authlog.ReasonScope, s.clientIP(r), "")
		writeAPIError(w, r, errStepUpBrowserOnly)
		return
	}
	writeAPIError(w, r, errStepUpRequired)
}

// requestSession is the session a request speaks for, if any.
func (s *Server) requestSession(r *http.Request) (session.Claims, bool) {
	if s.account == nil {
		return session.Claims{}, false
	}
	claims, err := s.account.Sessions().AuthenticateRequest(r)
	return claims, err == nil
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}
