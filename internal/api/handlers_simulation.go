package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/capacity"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

var (
	// ErrSimulationDeviceLimitExceeded indicates that a config exceeds NIAC's absolute device ceiling.
	ErrSimulationDeviceLimitExceeded = errors.New("simulation exceeds the absolute device limit")
	// ErrSimulationSessionConflict indicates the session targets a physical
	// VLAN or interface binding another active session already holds.
	ErrSimulationSessionConflict = errors.New(
		"simulation session conflicts with an active physical binding",
	)
	// ErrSimulationSessionIDRequired means a session operation was called with an empty session ID.
	ErrSimulationSessionIDRequired = errors.New("simulation session ID is required")
	// ErrNoSimulationRunning means a stop named no session and none is running.
	ErrNoSimulationRunning = errors.New("no simulation running")
	// ErrSimulationSessionNotFound means the named session ID has no registered simulation state.
	ErrSimulationSessionNotFound = errors.New("simulation session was not found")
	// ErrSavedSessionNotFound means no saved session with that ID failed recovery.
	ErrSavedSessionNotFound = errors.New("no saved session with that ID failed recovery")
	// ErrSimulationSessionCapacity and ErrSimulationDeviceCapacity are daemon-wide
	// technical capacity limits, not entitlements. A per-config check cannot
	// enforce them because several sessions run at once.
	ErrSimulationSessionCapacity = errors.New("daemon session capacity exceeded")
	// ErrSimulationDeviceCapacity is documented alongside ErrSimulationSessionCapacity above.
	ErrSimulationDeviceCapacity = errors.New("daemon device capacity exceeded")
)

// DaemonCapacity reports what the daemon is currently carrying against its
// aggregate safety budgets, so an operator can see how close a start is to
// being refused before it is.
type DaemonCapacity struct {
	Sessions    int `json:"sessions"`
	MaxSessions int `json:"maxSessions"`
	Devices     int `json:"devices"`
	MaxDevices  int `json:"maxDevices"`
}

// deviceBudget is the server's device budget. A Server built without NewServer
// reads the host's, so the zero value is usable.
func (s *Server) deviceBudget() int {
	if s.maxDevices > 0 {
		return s.maxDevices
	}
	return capacity.MaxDevices()
}

// ValidateConfigDeviceCount refuses a config with more devices than maxDevices,
// the host's device budget (internal/capacity), for both simulation starts and
// whole-config replacement: a config larger than the daemon can carry can never
// run. It is a technical limit, not an entitlement; admission in
// internal/daemon/admission.go bounds everything running at once.
func ValidateConfigDeviceCount(cfg *config.Config, maxDevices int) error {
	if cfg.DeviceCount() > maxDevices {
		return ErrSimulationDeviceLimitExceeded
	}
	return nil
}

func (s *Server) handleSimulation(w http.ResponseWriter, r *http.Request) {
	if s.daemon == nil {
		http.Error(
			w,
			"Simulation control is only available in daemon mode. Start NIAC with 'niac daemon' command.",
			http.StatusNotImplemented,
		)
		return
	}

	switch r.Method {
	case http.MethodGet:
		status := s.daemon.GetStatus()
		s.writeJSON(w, status)
	case http.MethodPost:
		s.handleSimulationStart(w, r)
	case http.MethodPut:
		s.handleSimulationSelect(w, r)
	case http.MethodDelete:
		s.handleSimulationStop(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSimulationSelect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	if !ValidSessionID(req.SessionID) {
		writeError(w, r, http.StatusBadRequest, "validation_failed", "Scenario ID is invalid", nil)
		return
	}
	if err := s.daemon.SelectSimulation(req.SessionID); err != nil {
		writeError(w, r, http.StatusNotFound, "simulation_session_not_found",
			"The selected scenario is not running", nil)
		return
	}
	s.writeJSON(w, s.daemon.GetStatus())
}

// handleSimulationPreflight compiles a simulation request without changing runtime state.
func (s *Server) handleSimulationPreflight(w http.ResponseWriter, r *http.Request) {
	if s.daemon == nil {
		writeError(
			w,
			r,
			http.StatusNotImplemented,
			"daemon_required",
			"Daemon mode is required",
			nil,
		)
		return
	}
	var req SimulationRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	if validationErrors := validateSimulationForPreflight(req); len(validationErrors) > 0 {
		writeError(
			w,
			r,
			http.StatusBadRequest,
			"validation_failed",
			"Validation failed",
			validationErrors,
		)
		return
	}
	report, err := s.daemon.PreflightSimulation(req)
	if err != nil {
		if writeManagedConfigPathError(w, r, err) {
			return
		}
		// Return what went wrong, not just that something did. Preflight opens
		// no capture, so whatever it cannot classify is still a finding about
		// the configuration, and the daemon's text is that finding (D5).
		refusal := simulationRefusal(err)
		if refusal == nil {
			refusal = &OperatorError{
				Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
				Message: "The configuration is invalid.",
				Hint:    "Fix the problems listed below and run Preflight again.",
				Details: preflightErrorDetails(err), Cause: err,
			}
		}
		writeOperatorError(w, r, refusal)
		return
	}
	s.writeJSON(w, report)
}

// preflightErrorDetails turns a preflight error into per-issue details so the
// client can show the operator what to fix. Semantic validation aggregates its
// findings into one error separated by newlines or "; ", so split on both.
func preflightErrorDetails(err error) []ErrorDetail {
	if err == nil {
		return nil
	}
	// A validation failure carries a structured error per finding, complete with
	// the offending field path. ListError.Error() collapses those to a bare
	// count once there is more than one, so unwrap before falling back to text.
	var listErr *config.ListError
	if errors.As(err, &listErr) && len(listErr.Errors) > 0 {
		return validationErrorDetails(listErr)
	}
	raw := strings.NewReplacer("\n", "; ").Replace(err.Error())
	var details []ErrorDetail
	for part := range strings.SplitSeq(raw, "; ") {
		issue := strings.TrimSpace(part)
		if issue == "" {
			continue
		}
		details = append(details, ErrorDetail{Issue: issue})
	}
	if len(details) == 0 {
		return nil
	}

	return details
}

// validationErrorDetails maps each semantic-validation finding onto a detail,
// keeping the field path and source position the validator recorded.
func validationErrorDetails(listErr *config.ListError) []ErrorDetail {
	details := make([]ErrorDetail, 0, len(listErr.Errors))
	for _, e := range listErr.Errors {
		details = append(details, ErrorDetail{
			Field:  e.Field,
			Issue:  e.Message,
			Line:   e.Line,
			Column: e.Column,
		})
	}

	return details
}

// handleSimulationStart processes POST requests to start a simulation.
func (s *Server) handleSimulationStart(w http.ResponseWriter, r *http.Request) {
	var req SimulationRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}

	if err := validateSimulationStartRequest(req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_failed", "Validation failed", err)
		return
	}

	if validationErrors := validateSimulationRequest(req); len(validationErrors) > 0 {
		writeError(w, r, http.StatusBadRequest, "validation_failed",
			"Simulation request validation failed", validationErrors)
		return
	}
	if err := s.daemon.StartSimulation(req); err != nil {
		s.handleSimulationStartError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusCreated)
	s.writeJSON(w, s.daemon.GetStatus())
}

func (s *Server) handleSimulationStartError(w http.ResponseWriter, r *http.Request, err error) {
	if refusal := simulationRefusal(err); refusal != nil {
		writeOperatorError(w, r, refusal)
		return
	}
	if writeManagedConfigPathError(w, r, err) {
		return
	}
	// Anything unclassified is the daemon's own fault. The cause goes to the
	// daemon log under the request ID the response quotes, so the operator
	// can hand over one ID instead of reproducing the failure.
	requestID := r.Header.Get("X-Request-ID")
	slog.Default().ErrorContext(r.Context(), "[API] Failed to start simulation",
		"requestID", requestID, "error_code", "simulation_start_failed", "error", redactedCause(err))
	writeErrorResponse(w, r, http.StatusInternalServerError, ErrorResponse{
		Error:   "simulation_start_failed",
		Message: "The daemon hit an internal error while starting the simulation.",
		Hint: "The daemon log (niac.error.log) has the cause under request ID " + requestID +
			". Include that line when reporting the problem.",
	})
}

// simulationRefusal classifies a start or preflight failure the operator can
// act on. It returns nil for a fault inside the daemon.
func simulationRefusal(err error) *OperatorError {
	var (
		refusal     *OperatorError
		listErr     *config.ListError
		topologyErr *fabric.UnsafeTopologyError
	)
	switch {
	case errors.As(err, &refusal):
		return refusal
	case errors.As(err, &topologyErr):
		return topologyRefusal(topologyErr)
	case errors.As(err, &listErr):
		return &OperatorError{
			Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
			Message: "The configuration is invalid.",
			Hint:    "Fix the fields listed below and start again.",
			Details: validationErrorDetails(listErr), Cause: err,
		}
	case errors.Is(err, config.ErrSSHPasswordUnavailable):
		return &OperatorError{
			Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
			Message: "The configuration needs an SSH password the daemon does not have.",
			Hint: "Set the environment variable named by ssh.passwordEnv in the daemon's " +
				"environment and restart it, or remove ssh from the configuration.",
			Details: []ErrorDetail{{Field: "ssh.passwordEnv", Issue: err.Error()}}, Cause: err,
		}
	case errors.Is(err, ErrSimulationConfigInvalid):
		return &OperatorError{
			Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
			Message: "The configuration is invalid.",
			Hint:    "Fix the problems listed below and start again.",
			Details: preflightErrorDetails(err), Cause: err,
		}
	case errors.Is(err, ErrSimulationDeviceLimitExceeded):
		return &OperatorError{
			Status: http.StatusUnprocessableEntity, Code: "device_limit_reached",
			Message: "The configuration has more devices than this host can simulate.",
			Hint:    "Remove devices from the configuration, or run it on a host with more memory.",
			Cause:   err,
		}
	case errors.Is(err, ErrSimulationSessionIDRequired):
		return &OperatorError{
			Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
			Message: "A trunk binding needs a scenario ID.",
			Hint:    "Name the scenario (--session on the CLI) and start again.",
			Details: []ErrorDetail{{Field: "sessionId", Issue: "required for a trunk binding"}},
			Cause:   err,
		}
	case errors.Is(err, ErrSimulationSessionConflict):
		return &OperatorError{
			Status: http.StatusConflict, Code: CodeSessionConflict,
			Message: "The interface or VLAN is already used by another running scenario.",
			Hint:    "Stop that scenario first, or pick another interface or VLAN.",
			Cause:   err,
		}
	case errors.Is(err, ErrSimulationSessionCapacity):
		return &OperatorError{
			Status: http.StatusConflict, Code: "session_capacity_reached",
			Message: "The daemon is already running its maximum number of scenarios.",
			Hint:    "Stop a running scenario, then start this one.",
			Cause:   err,
		}
	case errors.Is(err, ErrSimulationDeviceCapacity):
		return &OperatorError{
			Status: http.StatusConflict, Code: "device_capacity_reached",
			Message: "Running this scenario would exceed the daemon's total device capacity.",
			Hint:    "Stop a running scenario to free capacity, then start this one.",
			Cause:   err,
		}
	}
	return nil
}

// topologyRefusal turns compiler findings into one refusal. A binding the
// operator has not approved is the headline when present; everything else is
// a configuration problem.
func topologyRefusal(topologyErr *fabric.UnsafeTopologyError) *OperatorError {
	refusal := &OperatorError{
		Status: http.StatusUnprocessableEntity, Code: CodeConfigInvalid,
		Message: "The scenario cannot be compiled into a safe topology.",
		Hint:    "Fix the problems listed below; Preflight reports the same list.",
		Details: diagnosticDetails(topologyErr.Diagnostics),
		Cause:   topologyErr,
	}
	for _, diagnostic := range topologyErr.Diagnostics {
		if diagnostic.Code == fabric.CodeAttachmentPolicyDenied {
			refusal.Code = CodeInterfaceNotApproved
			refusal.Message = diagnostic.Message
			refusal.Hint = diagnostic.Hint
			return refusal
		}
	}
	return refusal
}

func writeManagedConfigPathError(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, config.ErrPathOutsideManagedRoots) {
		return false
	}
	writeError(
		w,
		r,
		http.StatusBadRequest,
		"validation_failed",
		"Validation failed",
		[]ErrorDetail{{
			Field: "config_path", Issue: "configuration must be selected from NIAC-managed storage",
			Value: "[redacted]",
		}},
	)
	return true
}

// handleSimulationStop processes DELETE requests to stop a simulation.
// handleSimulationRecovery serves DELETE /api/v1/simulation/recovery?sessionId=<id>:
// forget one saved session that failed recovery.
func (s *Server) handleSimulationRecovery(w http.ResponseWriter, r *http.Request) {
	if s.daemon == nil {
		writeError(w, r, http.StatusNotImplemented, "daemon_required",
			"Simulation control is only available in daemon mode. "+
				"Start NIAC with the 'niac daemon' command.", nil)
		return
	}
	sessionID := r.URL.Query().Get("sessionId")
	if !ValidSessionID(sessionID) {
		writeError(w, r, http.StatusBadRequest, "validation_failed", "Validation failed",
			[]ErrorDetail{{Field: "sessionId", Issue: "session ID is invalid", Value: sessionID}})
		return
	}
	if err := s.daemon.ForgetSavedSession(sessionID); err != nil {
		if errors.Is(err, ErrSavedSessionNotFound) {
			writeError(w, r, http.StatusNotFound, "saved_session_not_found",
				"No saved session with that ID failed recovery", nil)
			return
		}
		slog.Default().ErrorContext(r.Context(), "[API] Failed to forget saved session",
			"requestID", r.Header.Get("X-Request-ID"), "error", redactedCause(err))
		writeError(w, r, http.StatusInternalServerError, "forget_saved_session_failed",
			"The daemon could not forget the saved session.", nil)
		return
	}
	s.writeJSON(w, map[string]string{"status": "forgotten"})
}

func (s *Server) handleSimulationStop(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("sessionId")
	if sessionID != "" && !ValidSessionID(sessionID) {
		writeError(
			w,
			r,
			http.StatusBadRequest,
			"validation_failed",
			"Validation failed",
			[]ErrorDetail{{
				Field: "sessionId", Issue: "session ID is invalid", Value: sessionID,
			}},
		)
		return
	}
	s.stopSessionByID(w, r, sessionID)
}

// stopSessionByID stops one session, or every session when sessionID is empty.
// It backs both spellings of stop: DELETE /api/v1/simulation?sessionId=<id>
// and DELETE /api/v1/sessions/<id>. Callers validate the ID first.
func (s *Server) stopSessionByID(w http.ResponseWriter, r *http.Request, sessionID string) {
	if s.daemon == nil {
		writeError(w, r, http.StatusNotImplemented, "daemon_required",
			"Simulation control is only available in daemon mode. "+
				"Start NIAC with the 'niac daemon' command.", nil)
		return
	}
	if err := s.daemon.StopSimulation(sessionID); err != nil {
		if errors.Is(err, ErrSimulationSessionNotFound) {
			writeErrorResponse(w, r, http.StatusNotFound, ErrorResponse{
				Error: "simulation_session_not_found", Message: "That scenario is not running.",
				Hint: "Nothing to stop. The Simulation page and `niac status` list what is running.",
			})
			return
		}
		if errors.Is(err, ErrNoSimulationRunning) {
			writeErrorResponse(w, r, http.StatusConflict, ErrorResponse{
				Error: "no_active_simulation", Message: "No simulation is running.",
				Hint: "Nothing to stop.",
			})
			return
		}
		// The cause stays in the log; the response points at it.
		slog.Default().ErrorContext(r.Context(), "[API] Failed to stop simulation",
			"requestID", r.Header.Get("X-Request-ID"), "error", redactedCause(err))
		writeError(w, r, http.StatusInternalServerError, "simulation_stop_failed",
			"The daemon could not stop the simulation.", nil)
		return
	}
	s.writeJSON(w, map[string]string{"status": "stopped"})
}
