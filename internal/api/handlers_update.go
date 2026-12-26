// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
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
// never installs: it saves the operator's update mode, looks for a newer
// release while the mode allows it, and writes the install request a
// root-owned trigger hands to `niac update --scheduled`.

// UpdateSettings is the persisted update mode: off, check (the default once
// setup is complete) or automatic, and where releases come from.
type UpdateSettings struct {
	Mode   update.Mode `json:"mode"`
	Source string      `json:"source"`
}

// UpdateRollbackRequest names the version the administrator was shown and confirmed.
type UpdateRollbackRequest struct {
	Version string `json:"version"`
}

// UpdateSettingsRequest sets the update mode. The source is set only on the
// host, with `niac update --source`.
type UpdateSettingsRequest struct {
	Mode update.Mode `json:"mode"`
}

// UpdateState is everything the Settings notice shows. Availability is null
// while checking is off or before the first check; LastAttempt is null until
// the update verb has run once. RunActive is a running simulation, which the
// update waits for rather than stopping.
type UpdateState struct {
	Settings     UpdateSettings       `json:"settings"`
	Availability *update.Availability `json:"availability"`
	LastAttempt  *update.Status       `json:"lastAttempt"`
	// CutShort is an attempt that began and never ended, by a power failure say.
	CutShort bool `json:"cutShort"`
	// Undone is null when no newer release was undone.
	Undone         *UndoneUpdate `json:"undone"`
	RequestPending bool          `json:"requestPending"`
	// RollbackPending is a pending request to go back, not to install.
	RollbackPending bool `json:"rollbackPending"`
	// Rollback is the last update, while it can be taken back.
	Rollback  *update.RollbackPoint `json:"rollback"`
	RunActive bool                  `json:"runActive"`
	// Updater is why a request would not be taken, and what helps. It is null
	// when the updater is ready, or when the system does not say.
	Updater *update.StarterError `json:"updater"`
}

// UndoneUpdate is a newer release whose update failed and was undone. Held is
// whether automatic runs leave it alone now; without Until they do so until a
// newer release is out, or for CauseNoRoom until Room bytes are free. While
// updates are off nothing is held.
type UndoneUpdate struct {
	Version string       `json:"version"`
	At      time.Time    `json:"at"`
	Cause   update.Cause `json:"cause"`
	Held    bool         `json:"held"`
	Until   *time.Time   `json:"until,omitempty"`
	Room    uint64       `json:"room,omitempty"`
}

// UpdateUndoneLog is the last lines the undone release wrote to its log, oldest
// first, as plain text: never render them as HTML. It is empty when none were
// kept, which is always so on Windows.
type UpdateUndoneLog struct {
	Lines []string `json:"lines"`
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
		{
			Path:    "/api/v1/update/undone/log",
			Handler: s.handleUpdateUndoneLog,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		// Installing and going back change the host, so they take a password step-up like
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
		{
			Path:    "/api/v1/update/rollback",
			Handler: s.requireStepUp(s.handleUpdateRollback),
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
	state, err := s.updateState(r.Context())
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
	if err := (update.Settings{Mode: req.Mode}).Validate(); err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
			`The update mode must be "off", "check" or "automatic".`,
			`Send {"mode": "off"|"check"|"automatic"}.`).WithField("mode"))
		return
	}

	s.updateMu.Lock()
	settings, err := update.LoadSettings(s.cfg.DataDir)
	if err != nil {
		// An update.json this release cannot read (one saved before the update
		// mode existed, or damaged) is replaced by the mode the operator chose;
		// a source it named is lost and is set again on the host.
		s.logger.WarnContext(r.Context(), "replacing an unreadable update.json",
			"event", "update.settings_replaced", "error", err)
		settings = update.Settings{}
	}
	previous := settings
	settings.Mode = req.Mode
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
		"mode", string(settings.Mode), "previous_mode", string(previous.Mode),
		"source", settings.ShownSource())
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
	if !settings.CallsOut() {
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
	case !settings.CallsOut():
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
	err = s.requestUpdateLocked(r.Context(), update.Request{Action: update.ActionInstall, By: user})
	s.updateMu.Unlock()
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	s.logger.InfoContext(r.Context(), "update requested",
		"event", "update.requested", "user", user, "running", avail.Running, "latest", avail.Latest,
		"run_active", s.runActive())
	s.writeUpdateState(w, r, http.StatusAccepted)
}

// handleUpdateRollback asks the root-owned update trigger to restore the release,
// and the data, from before the last update. The verb restores only what it kept
// itself, and the request is refused if that is no longer the version the
// administrator confirmed. It needs no network, so updates may be off.
func (s *Server) handleUpdateRollback(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var req UpdateRollbackRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	point, found, err := update.LoadRollbackPoint(s.cfg.DataDir, s.cfg.Version)
	switch {
	case err != nil:
		writeAPIError(w, r, updateFileUnreadable(err))
		return
	case !found:
		writeAPIError(w, r, apierr.New(apierr.Conflict, "There is no update to take back.",
			"NIAC keeps the previous version after an update, until it is used."))
		return
	case point.Version != req.Version:
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			fmt.Sprintf("NIAC would go back to %s now, not to the version you confirmed.", point.Version),
			"Check that this is the version you want, then roll back again."))
		return
	case s.runActive():
		// The updater refuses it too, but only this can say so at once.
		writeAPIError(w, r, apierr.New(apierr.Conflict, "A simulation is running.",
			"Stop the simulation, then roll back."))
		return
	}
	user := auth.UserFromContext(r.Context())
	s.updateMu.Lock()
	err = s.requestUpdateLocked(r.Context(),
		update.Request{Action: update.ActionRollback, By: user, Version: point.Version})
	s.updateMu.Unlock()
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	s.logger.InfoContext(r.Context(), "update rollback requested",
		"event", "update.rollback_requested", "user", user,
		"running", point.ReplacedBy, "restores", point.Version, "since", point.At)
	s.writeUpdateState(w, r, http.StatusAccepted)
}

// UpdateStarter runs the update verb on a saved request ([update.Starter]).
type UpdateStarter interface {
	// Check says, before a request is saved, whether the updater would take it.
	Check(ctx context.Context) error
	// Start has it take the request, where no file watch does.
	Start(ctx context.Context) error
}

// requestUpdateLocked leaves a request for the updater, unless one waits already
// (it would be lost) or nothing would take it, and starts the updater on it. If
// that fails it withdraws the request: the updater's daily run would take one left
// behind, and a rollback then discards everything saved since. Callers hold
// updateMu.
func (s *Server) requestUpdateLocked(ctx context.Context, req update.Request) error {
	_, waiting, err := update.PendingRequest(s.cfg.DataDir)
	if err != nil {
		return updateFileUnreadable(err)
	}
	if waiting {
		return errUpdateWaiting
	}
	// A browser that goes away must not stop the start halfway.
	ctx = context.WithoutCancel(ctx)
	s.updateStartFailure = nil
	if err = s.cfg.UpdateStarter.Check(ctx); err != nil {
		return s.updaterDown(ctx, req, err)
	}
	req.Trigger, req.RequestedAt = update.TriggerRequest, time.Now().UTC()
	if err = update.SaveRequest(s.cfg.DataDir, req); err != nil {
		return apierr.Wrap(err, apierr.Internal, "The update request could not be saved.",
			"Check that the service account can write its data directory; the service log names the file.")
	}
	if err = s.cfg.UpdateStarter.Start(ctx); err == nil {
		return nil
	}
	failed := time.Now()
	_, withdrawn, takeErr := update.TakeRequest(s.cfg.DataDir)
	switch {
	case takeErr != nil:
		err = errors.Join(err, fmt.Errorf("withdraw the update request: %w", takeErr))
		s.logger.ErrorContext(ctx, "the updater did not start",
			"event", "update.trigger_failed", "user", req.By, "action", string(req.Action), "error", err)
		return apierr.Wrap(err, apierr.Internal,
			"The updater could not be started, and the request could not be withdrawn.",
			"The updater's daily run may still take it. The service log says why it could not be withdrawn.")
	case !withdrawn:
		s.logger.WarnContext(ctx, "the start of the updater failed, but it has the request",
			"event", "update.start_unclear", "user", req.By, "action", string(req.Action), "error", err)
		return nil
	}
	if down, ok := errors.AsType[*update.StarterError](err); ok {
		s.updateStartFailure, s.updateStartFailed = down, failed
	}
	return s.updaterDown(ctx, req, err)
}

// updaterDown words why the updater does not take a request. The page has its own
// texts for UpdateState.Updater; these are for who calls the API.
func (s *Server) updaterDown(ctx context.Context, req update.Request, err error) error {
	s.logger.ErrorContext(ctx, "the updater does not start",
		"event", "update.trigger_failed", "user", req.By, "action", string(req.Action), "error", err)
	down, ok := errors.AsType[*update.StarterError](err)
	if !ok {
		return apierr.Wrap(err, apierr.Internal, "The updater could not be started. Nothing was changed.",
			"The service log says why.")
	}
	var message, hint string
	switch down.State {
	case update.StarterMissing:
		message = "The updater is missing on this computer (%s). Nothing was changed."
		hint = "Install the newest NIAC package again on this computer."
	case update.StarterOff:
		message = "The updater is switched off on this computer (%s). Nothing was changed."
		hint = "To switch it on, run on this computer as administrator: " + down.Fix
	case update.StarterFailed:
		message = "The updater did not start on this computer (%s). Nothing was changed."
		hint = "To see why, run on this computer as administrator: " + down.Log + " Then start it again: " + down.Fix
	}
	return apierr.Wrap(err, apierr.Conflict, fmt.Sprintf(message, down.Name), hint)
}

// updaterState is why the updater would not take a request now, or did not start on
// the last one and has made no attempt since. The host can be slow to answer, so it
// is asked without updateMu.
func (s *Server) updaterState(ctx context.Context, last update.Status) *update.StarterError {
	if down, ok := errors.AsType[*update.StarterError](s.cfg.UpdateStarter.Check(ctx)); ok {
		return down
	}
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	if last.At.After(s.updateStartFailed) {
		return nil
	}
	return s.updateStartFailure
}

func (s *Server) writeUpdateState(w http.ResponseWriter, r *http.Request, status int) {
	state, err := s.updateState(r.Context())
	if err != nil {
		writeAPIError(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, status, state)
}

// dropExpiredRollback ends a rollback that nothing on the host took. Only the
// service can say so then, and the page would call it requested for good.
func (s *Server) dropExpiredRollback() error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()
	err := update.DropExpiredRollback(s.cfg.DataDir, s.cfg.Version)
	if errors.Is(err, update.ErrRollbackRefused) {
		s.logger.Warn("a rollback was not started in time, and does not wait",
			"event", "update.rollback_refused", "reason", err)
		return nil
	}
	return err
}

func (s *Server) updateState(ctx context.Context) (UpdateState, error) {
	dataDir := s.cfg.DataDir
	if err := s.dropExpiredRollback(); err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	settings, err := update.LoadSettings(dataDir)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	state := UpdateState{
		Settings:  UpdateSettings{Mode: settings.Mode, Source: settings.ShownSource()},
		RunActive: s.runActive(),
	}
	// The checker keeps its last answer until its next round; once checking
	// is off that answer is no longer the operator's to see.
	if avail, ok := s.updates.Last(); ok && settings.CallsOut() {
		state.Availability = &avail
	}
	status, attempted, err := update.LoadStatus(dataDir)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	state.Updater = s.updaterState(ctx, status)
	if attempted {
		state.LastAttempt = &status
		state.CutShort = status.CutShort(time.Now())
	}
	if state.Undone, err = s.undoneUpdate(settings.CallsOut()); err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	pending, requested, err := update.PendingRequest(dataDir)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	state.RequestPending = requested
	state.RollbackPending = requested && pending.Action == update.ActionRollback
	point, kept, err := update.LoadRollbackPoint(dataDir, s.cfg.Version)
	if err != nil {
		return UpdateState{}, updateFileUnreadable(err)
	}
	if kept {
		state.Rollback = &point
	}
	return state, nil
}

func (s *Server) undoneUpdate(updatesOn bool) (*UndoneUpdate, error) {
	undone, found, err := update.LoadUndoneUpdate(s.cfg.DataDir, s.cfg.Version)
	if err != nil || !found {
		return nil, err
	}
	out := &UndoneUpdate{
		Version: undone.Version, At: undone.At, Cause: undone.Cause, Held: updatesOn && undone.Held(time.Now()),
		Room: undone.Room,
	}
	if updatesOn && !undone.Until.IsZero() {
		out.Until = &undone.Until
	}
	return out, nil
}

// handleUpdateUndoneLog answers what the undone release logged last. No
// redaction is certain, so it is for who may install: the administrator in a
// browser, never an API token. A route's Scope would let every token read.
func (s *Server) handleUpdateUndoneLog(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	if _, ok := s.requireBrowserSession(w, r); !ok {
		return
	}
	lines, err := update.LoadUndoneLog(s.cfg.DataDir, s.cfg.Version)
	if err != nil {
		writeAPIError(w, r, updateFileUnreadable(err))
		return
	}
	if lines == nil {
		lines = []string{}
	}
	resolver().WriteJSON(w, r, http.StatusOK, UpdateUndoneLog{Lines: lines})
}

// runActive reports a running simulation: the run lock the daemon holds
// while one runs is what makes the update wait.
func (s *Server) runActive() bool {
	return s.daemon != nil && s.daemon.GetStatus().Running
}

var errUpdateWaiting = apierr.New(apierr.Conflict, "An update or roll back is already waiting.",
	"It runs once no simulation is running. Settings > About shows how it went; then ask again.")

var errUpdateCheckOff = apierr.New(apierr.Conflict, "Updates are off.",
	"Choose Check and notify in Settings > About, or run `sudo niac update --mode check` on the host.")

func updateFileUnreadable(err error) error {
	return apierr.Wrap(err, apierr.Internal, "The update settings or status could not be read.",
		"The service log names the file. Run `sudo niac update --mode check` (or off, or automatic) on the host "+
			"to replace an unreadable update.json; deleting it restores the default, check and notify.")
}
