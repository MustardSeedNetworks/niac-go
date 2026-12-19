// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
)

// The in-place update surface (ADR 0012). The daemon runs unprivileged and
// never installs: it saves the operator's two opt-ins, looks for a newer
// release while checking is on, and writes the install request a root-owned
// trigger hands to `niac update --scheduled`.

// UpdateSettings is the persisted opt-in: checking for a newer release, and
// installing it unattended, each off until an operator turns it on.
type UpdateSettings struct {
	Check     bool   `json:"check"`
	Automatic bool   `json:"automatic"`
	Source    string `json:"source"`
}

// UpdateSettingsRequest changes both opt-ins at once. Automatic needs Check.
type UpdateSettingsRequest struct {
	Check     *bool `json:"check"`
	Automatic *bool `json:"automatic"`
}

// UpdateState is everything the Settings notice shows. Availability is null
// while checking is off or before the first check; LastAttempt is null until
// the update verb has run once. RunActive is a running simulation, which the
// update waits for rather than stopping.
type UpdateState struct {
	Settings       UpdateSettings       `json:"settings"`
	Availability   *update.Availability `json:"availability"`
	LastAttempt    *update.Status       `json:"lastAttempt"`
	RequestPending bool                 `json:"requestPending"`
	RunActive      bool                 `json:"runActive"`
}

// openUpdateChecker builds the look for a newer release (ADR 0012) over the
// data directory the update verb reads. It asks no source while checking is
// off or before the administrator is set up.
func (s *Server) openUpdateChecker() error {
	if s.cfg.UpdateProduct.Name == "" {
		return nil
	}
	checker, err := update.NewChecker(s.cfg.UpdateProduct, s.cfg.DataDir, s.cfg.Version, s.account.Claimed)
	if err != nil {
		return fmt.Errorf("update checker: %w", err)
	}
	checker.Log = s.logger
	s.updates = checker
	return nil
}

func (s *Server) registerUpdateRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{Path: "/api/v1/update", Handler: s.handleUpdateState, Auth: true, Methods: []string{http.MethodGet}},
		{
			Path:    "/api/v1/update/settings",
			Handler: s.handleUpdateSettings,
			Auth:    true,
			Methods: []string{http.MethodPut},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
		{
			Path:    "/api/v1/update/check",
			Handler: s.handleUpdateCheck,
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
		// Installing changes the host, so it takes a password step-up like
		// every other host action (ADR 0010).
		{
			Path:    "/api/v1/update/install",
			Handler: s.requireStepUp(s.handleUpdateInstall),
			Auth:    true,
			Methods: []string{http.MethodPost},
			Limiter: limitWrite,
			CSRF:    true,
			Scope:   scopeAdmin,
		},
	})
}

func (s *Server) handleUpdateState(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	state, err := s.updateState()
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, state)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var req UpdateSettingsRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	switch {
	case req.Check == nil || req.Automatic == nil:
		writeAPIError(w, r, apierr.New(apierr.InvalidInput,
			"The update settings need both check and automatic.",
			`Send {"check": true|false, "automatic": true|false}.`).WithField("body"))
		return
	case *req.Automatic && !*req.Check:
		writeAPIError(w, r, apierr.New(apierr.InvalidInput,
			"Installing updates automatically needs checking for updates on.",
			"Turn on checking for updates as well, or leave automatic installs off.").WithField("automatic"))
		return
	}

	s.updateMu.Lock()
	settings, err := update.LoadSettings(s.cfg.DataDir)
	if err != nil {
		s.updateMu.Unlock()
		writeAPIError(w, r, updateFileUnreadable(err))
		return
	}
	previous := settings
	settings.Check, settings.Automatic = *req.Check, *req.Automatic
	err = update.SaveSettings(s.cfg.DataDir, settings)
	s.updateMu.Unlock()
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.Internal, "The update settings could not be saved.",
			"Check that the service account can write its data directory; the service log names the file."))
		return
	}
	s.logger.InfoContext(r.Context(), "update settings changed",
		"event", "update.settings_changed",
		"user", auth.UserFromContext(r.Context()),
		"check", settings.Check, "automatic", settings.Automatic,
		"previous_check", previous.Check, "previous_automatic", previous.Automatic,
		"source", settings.SourceSpec())
	s.writeUpdateState(w, r, http.StatusOK)
}

// handleUpdateCheck looks for a newer release now. A check that could not
// reach the source still answers 200: the failure is part of the state, shown
// in the notice like a failed scheduled check.
func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	settings, err := update.LoadSettings(s.cfg.DataDir)
	if err != nil {
		writeAPIError(w, r, updateFileUnreadable(err))
		return
	}
	if !settings.Check {
		writeAPIError(w, r, errUpdateCheckOff)
		return
	}
	if _, err = s.updates.Check(r.Context()); err != nil && errors.Is(err, update.ErrCheckOff) {
		writeAPIError(w, r, errUpdateCheckOff)
		return
	}
	s.writeUpdateState(w, r, http.StatusOK)
}

// handleUpdateInstall asks the root-owned update trigger to install the
// newest release. The request names no version: the verb resolves and
// verifies the newest release itself, so the service account can ask for an
// install but never choose what is installed.
func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	s.updateMu.Lock()
	settings, err := update.LoadSettings(s.cfg.DataDir)
	if err != nil {
		s.updateMu.Unlock()
		writeAPIError(w, r, updateFileUnreadable(err))
		return
	}
	avail, checked := s.updates.Last()
	switch {
	case !settings.Check:
		s.updateMu.Unlock()
		writeAPIError(w, r, errUpdateCheckOff)
		return
	case !checked || !avail.Available:
		s.updateMu.Unlock()
		writeAPIError(w, r, apierr.New(apierr.Conflict, "No newer release is available to install.",
			"Check for updates first; Install appears once a newer release is found."))
		return
	}
	user := auth.UserFromContext(r.Context())
	err = update.SaveRequest(s.cfg.DataDir, update.Request{RequestedAt: time.Now().UTC(), By: user})
	s.updateMu.Unlock()
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.Internal, "The install request could not be saved.",
			"Check that the service account can write its data directory; the service log names the file."))
		return
	}
	s.logger.InfoContext(r.Context(), "update requested",
		"event", "update.requested", "user", user, "running", avail.Running, "latest", avail.Latest,
		"run_active", s.runActive())
	if s.startUpdateTrigger != nil {
		if err = s.startUpdateTrigger(r.Context()); err != nil {
			s.logger.WarnContext(r.Context(), "the update trigger did not start; its daily run takes the request",
				"event", "update.trigger_failed", "error", err)
		}
	}
	s.writeUpdateState(w, r, http.StatusAccepted)
}

func (s *Server) writeUpdateState(w http.ResponseWriter, r *http.Request, status int) {
	state, err := s.updateState()
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, status, state)
}

func (s *Server) updateState() (UpdateState, error) {
	dataDir := s.cfg.DataDir
	settings, err := update.LoadSettings(dataDir)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	state := UpdateState{
		Settings: UpdateSettings{
			Check:     settings.Check,
			Automatic: settings.Automatic,
			Source:    settings.SourceSpec(),
		},
		RunActive: s.runActive(),
	}
	// The checker keeps its last answer until its next round; once checking
	// is off that answer is no longer the operator's to see.
	if avail, ok := s.updates.Last(); ok && settings.Check {
		state.Availability = &avail
	}
	status, attempted, err := update.LoadStatus(dataDir)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	if attempted {
		state.LastAttempt = &status
	}
	if _, state.RequestPending, err = update.PendingRequest(dataDir); err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	return state, nil
}

// runActive reports a running simulation: the run lock the daemon holds
// while one runs is what makes the update wait.
func (s *Server) runActive() bool {
	return s.daemon != nil && s.daemon.GetStatus().Running
}

var errUpdateCheckOff = apierr.New(apierr.Conflict, "Checking for updates is off.",
	"Turn on checking for updates in Settings > About, or run `sudo niac update --check on` on the host.")

func updateFileUnreadable(err error) error {
	return apierr.Wrap(err, apierr.Internal, "The update settings or status could not be read.",
		"The service log names the file; deleting a damaged update.json restores the default (both opt-ins off).")
}
