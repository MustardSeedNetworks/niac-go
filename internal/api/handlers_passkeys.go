// SPDX-License-Identifier: BUSL-1.1

package api

// Passkey routes: the relying party's origin for the sign-in page, sign-in,
// and the administrator's own passkeys. A begin route answers the WebAuthn
// options JSON the browser's parse*OptionsFromJSON takes. Enrolment and removal take a step-up
// (ADR 0010); listing and renaming need only the browser session. Sign-in is
// public like login, behind the auth limiter. A refused assertion is logged
// as auth.forbidden but does not count toward the password lock.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/credstore"

	"github.com/MustardSeedNetworks/niac-go/internal/api/account"
)

// PasskeyConfigResponse is the body of GET /api/v1/auth/passkey: the origin
// passkeys work on, empty when they are off. A page served from any other
// origin cannot use them.
type PasskeyConfigResponse struct {
	Origin string `json:"origin"`
}

// PasskeyResponse is one passkey in GET /api/v1/auth/passkeys.
type PasskeyResponse struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// PasskeyFinishRequest is the body of POST /api/v1/auth/passkeys/finish: the
// name the operator chose and the browser's attestation.
type PasskeyFinishRequest struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

// PasskeyRenameRequest is the body of POST /api/v1/auth/passkeys/rename.
type PasskeyRenameRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PasskeyRemoveRequest is the body of POST /api/v1/auth/passkeys/remove.
type PasskeyRemoveRequest struct {
	ID string `json:"id"`
}

// maxPasskeyBodySize bounds a body carrying an authenticator's answer, whose
// attestation and client data run to a few kilobytes.
const maxPasskeyBodySize = 64 << 10

var (
	errPasskeysOff = apierr.New(apierr.Unavailable, "Passkeys are not available on this daemon.",
		"Start the daemon with --public-origin (or NIAC_PUBLIC_ORIGIN) set to the HTTPS address you browse to, "+
			"such as https://niac.example.com:8445.")
	errPasskeyCeremony = apierr.New(apierr.InvalidInput, "This passkey request has expired.",
		"Start again; the browser prompt must be answered within 5 minutes, in the same browser.")
	errPasskeySignIn = apierr.New(apierr.Unauthenticated, "The passkey could not be verified.",
		"Use a passkey registered for this daemon, or sign in with your password.")
	errPasskeyUnknown = apierr.New(apierr.NotFound, "There is no passkey with that ID.",
		"Reload the page to see the current passkeys.")
	errPasskeyName = apierr.New(apierr.InvalidInput, "That passkey name is not valid.",
		"Use 1 to 64 characters with no control characters.").WithField("name")
)

func (s *Server) handlePasskeyConfig(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, PasskeyConfigResponse{Origin: s.account.PasskeyOrigin()})
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	options, cookie, err := s.account.BeginPasskeyLogin()
	if err != nil {
		s.passkeyFailure(w, r, err)
		return
	}
	setCeremonyCookie(w, cookie)
	resolver().WriteJSON(w, r, http.StatusOK, options.Response)
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	username, tokens, cookie, err := s.account.FinishPasskeyLogin(r)
	if cookie != nil {
		setCeremonyCookie(w, cookie)
	}
	switch {
	case err == nil:
		authlog.Succeeded(
			r.Context(),
			s.logger.With("factor", "passkey"),
			r,
			authlog.EventLogin,
			s.clientIP(r),
			username,
		)
		s.startSession(w, r, username, tokens)
	case errors.Is(err, account.ErrPasskeyRejected), errors.Is(err, account.ErrNoCeremony):
		authlog.Forbidden(r.Context(), s.logger.With("factor", "passkey"), r,
			authlog.ReasonCredentials, s.clientIP(r), "")
		writeAPIError(w, r, errPasskeySignIn)
	default:
		s.passkeyFailure(w, r, err)
	}
}

func (s *Server) handlePasskeys(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireBrowserSession(w, r); !ok {
		return
	}
	passkeys, err := s.account.Passkeys()
	if err != nil {
		s.accountFailure(w, r, err)
		return
	}
	out := make([]PasskeyResponse, 0, len(passkeys))
	for _, p := range passkeys {
		entry := PasskeyResponse{ID: p.ID(), Name: p.Name, CreatedAt: p.CreatedAt, LastUsedAt: nil}
		if !p.LastUsedAt.IsZero() {
			entry.LastUsedAt = &p.LastUsedAt
		}
		out = append(out, entry)
	}
	resolver().WriteJSON(w, r, http.StatusOK, out)
}

func (s *Server) handlePasskeyBegin(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	options, cookie, err := s.account.BeginPasskeyRegistration(claims)
	if err != nil {
		s.passkeyFailure(w, r, err)
		return
	}
	setCeremonyCookie(w, cookie)
	resolver().WriteJSON(w, r, http.StatusOK, options.Response)
}

func (s *Server) handlePasskeyFinish(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req PasskeyFinishRequest
	if !decodeJSONStrict(w, r, &req, maxPasskeyBodySize) {
		return
	}
	// The relying party reads the attestation from a request body.
	attestation := r.Clone(r.Context())
	attestation.Body = io.NopCloser(bytes.NewReader(req.Credential))
	added, cookie, err := s.account.FinishPasskeyRegistration(claims, attestation, req.Name)
	if cookie != nil {
		setCeremonyCookie(w, cookie)
	}
	switch {
	case err == nil:
		authlog.FactorChanged(r.Context(), s.logger.With("passkey", added.Name), r,
			authlog.EventFactorEnrolled, authlog.FactorPasskey, s.clientIP(r), claims.Username)
		resolver().WriteJSON(w, r, http.StatusOK, PasskeyResponse{
			ID: added.ID(), Name: added.Name, CreatedAt: added.CreatedAt, LastUsedAt: nil,
		})
	case errors.Is(err, account.ErrPasskeyRejected):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput, "The browser's passkey answer could not be verified.",
			"Try again; if it keeps failing, use another authenticator or browser."))
	case errors.Is(err, credstore.ErrInvalid):
		writeAPIError(w, r, errPasskeyName)
	default:
		s.passkeyFailure(w, r, err)
	}
}

func (s *Server) handlePasskeyRename(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req PasskeyRenameRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	s.passkeyEdit(w, r, s.account.RenamePasskey(claims, req.ID, req.Name))
}

func (s *Server) handlePasskeyRemove(w http.ResponseWriter, r *http.Request) {
	claims, ok := s.requireBrowserSession(w, r)
	if !ok {
		return
	}
	var req PasskeyRemoveRequest
	if !decodeJSONStrict(w, r, &req, maxAuthBodySize) {
		return
	}
	err := s.account.RemovePasskey(claims, req.ID)
	if err == nil {
		authlog.FactorChanged(r.Context(), s.logger, r, authlog.EventFactorRemoved, authlog.FactorPasskey,
			s.clientIP(r), claims.Username)
	}
	s.passkeyEdit(w, r, err)
}

func (s *Server) passkeyEdit(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, credstore.ErrPasskeyUnknown):
		writeAPIError(w, r, errPasskeyUnknown)
	case errors.Is(err, credstore.ErrInvalid):
		writeAPIError(w, r, errPasskeyName)
	default:
		s.accountFailure(w, r, err)
	}
}

// passkeyFailure answers the refusals every passkey route shares.
func (s *Server) passkeyFailure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, account.ErrPasskeysOff):
		writeAPIError(w, r, errPasskeysOff)
	case errors.Is(err, account.ErrNoCeremony):
		writeAPIError(w, r, errPasskeyCeremony)
	default:
		s.accountFailure(w, r, err)
	}
}

// setCeremonyCookie writes a WebAuthn ceremony cookie from roots' passkey
// store. The attributes that keep it to this origin's pages over HTTPS are
// stated here, where it leaves the daemon, rather than trusted from the value.
func setCeremonyCookie(w http.ResponseWriter, c *http.Cookie) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.Name,
		Value:    c.Value,
		Path:     c.Path,
		Expires:  c.Expires,
		MaxAge:   c.MaxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}
