package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/capacity"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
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
		writeAPIError(w, r, errDaemonRequired)
		return
	}

	switch r.Method {
	case http.MethodGet:
		status := s.daemon.GetStatus()
		resolver().WriteJSON(w, r, http.StatusOK, status)
	case http.MethodPost:
		s.handleSimulationStart(w, r)
	case http.MethodPut:
		s.handleSimulationSelect(w, r)
	case http.MethodDelete:
		s.handleSimulationStop(w, r)
	default:
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleSimulationSelect(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	var req struct {
		SessionID string `json:"sessionId"`
	}
	if !decodeRechecked(w, r, &req, MaxRequestBodySize) {
		return
	}
	if !ValidSessionID(req.SessionID) {
		writeAPIError(w, r, apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint))
		return
	}
	if err := s.daemon.SelectSimulation(req.SessionID); err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
			fmt.Sprintf("Scenario %q is not running, so it cannot be selected.", req.SessionID),
			"`niac status` and the Simulation page list the running scenarios."))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, s.daemon.GetStatus())
}

// handleSimulationPreflight compiles a simulation request without changing runtime state.
func (s *Server) handleSimulationPreflight(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var req SimulationRequest
	if !decodeRechecked(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	if validationErrors := validateSimulationForPreflight(req); len(validationErrors) > 0 {
		writeAPIError(w, r, invalid("The preflight request has invalid fields.",
			"Correct the fields listed, then run Preflight again.", validationErrors...))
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
			refusal = apierr.Wrap(err, apierr.ConfigInvalid, "The configuration is invalid.",
				"Fix the problems listed, then run Preflight again.").WithDetails(preflightErrorDetails(err)...)
		}
		writeAPIError(w, r, daemonFailure(refusal))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, report)
}

// preflightErrorDetails turns a preflight error into per-issue details so the
// client can show the operator what to fix. Semantic validation aggregates its
// findings into one error separated by newlines or "; ", so split on both.
func preflightErrorDetails(err error) []apierr.Detail {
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
	var details []apierr.Detail
	for part := range strings.SplitSeq(raw, "; ") {
		issue := strings.TrimSpace(part)
		if issue == "" {
			continue
		}
		details = append(details, apierr.Detail{Reason: issue})
	}
	if len(details) == 0 {
		return nil
	}

	return details
}

// validationErrorDetails maps each semantic-validation finding onto a detail,
// keeping the field path and source position the validator recorded.
func validationErrorDetails(listErr *config.ListError) []apierr.Detail {
	details := make([]apierr.Detail, 0, len(listErr.Errors))
	for _, e := range listErr.Errors {
		detail := detailAt(e.Field, e.Message, e.Line, e.Column)
		detail.Text = e.Text
		details = append(details, detail)
	}

	return details
}

// slowResponseTimeout is how long a request that compiles a scenario, or that
// waits for the saved sessions to come back after a restart, may take to answer. The server's write timeout (httpWriteTimeout) suits ordinary
// responses, but generating and checking a 300-device pack can outlast it on
// a busy host, and a response cut off there reached the browser as a dropped
// connection, reported as an unreachable daemon (#3393).
const slowResponseTimeout = 2 * time.Minute

// allowSlowResponse gives this response slowResponseTimeout to be written. The
// error is ignored on purpose: a writer that takes no deadline (a test
// recorder) has no timeout to outlast.
func allowSlowResponse(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(slowResponseTimeout))
}

// handleSimulationStart processes POST requests to start a simulation.
func (s *Server) handleSimulationStart(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	var req SimulationRequest
	if !decodeRechecked(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}

	if validationErrors := validateSimulationForPreflight(req); len(validationErrors) > 0 {
		writeAPIError(w, r, invalid("The start request has invalid fields.",
			"Correct the fields listed, then start again.", validationErrors...))
		return
	}
	if err := s.daemon.StartSimulation(req); err != nil {
		s.handleSimulationStartError(w, r, err)
		return
	}

	resolver().WriteJSON(w, r, http.StatusCreated, s.daemon.GetStatus())
}

func (s *Server) handleSimulationStartError(w http.ResponseWriter, r *http.Request, err error) {
	// The managed-root refusal arrives wrapped as an invalid configuration;
	// naming the real fix (pick from the library) comes first.
	if writeManagedConfigPathError(w, r, err) {
		return
	}
	if refusal := simulationRefusal(err); refusal != nil {
		writeAPIError(w, r, daemonFailure(refusal))
		return
	}
	// Anything unclassified is the daemon's own fault: an internal 500 whose
	// cause is logged under the request ID the response quotes.
	writeAPIError(w, r, daemonFailure(internalFault(err,
		"The daemon hit an internal error while starting the simulation.")))
}

// simulationRefusal classifies a start or preflight failure the operator can
// act on. It returns nil for a fault inside the daemon.
func simulationRefusal(err error) *apierr.Error {
	var (
		listErr     *config.ListError
		topologyErr *fabric.UnsafeTopologyError
	)
	if refusal, ok := apierr.As(err); ok {
		return refusal
	}
	switch {
	case errors.As(err, &topologyErr):
		return topologyRefusal(err, topologyErr)
	case errors.As(err, &listErr):
		return apierr.Wrap(err, apierr.ConfigInvalid, "The configuration is invalid.",
			"Fix the fields listed, then start again.").WithDetails(validationErrorDetails(listErr)...)
	case errors.Is(err, config.ErrSSHPasswordUnavailable):
		return apierr.Wrap(err, apierr.ConfigInvalid,
			"The configuration needs an SSH password the daemon does not have.",
			"Set the environment variable named by ssh.passwordEnv in the daemon's "+
				"environment and restart it, or remove ssh from the configuration.").WithField("ssh.passwordEnv")
	case errors.Is(err, ErrSimulationConfigInvalid):
		return apierr.Wrap(err, apierr.ConfigInvalid, "The configuration is invalid.",
			"Fix the problems listed, then start again.").WithDetails(preflightErrorDetails(err)...)
	case errors.Is(err, ErrSimulationDeviceLimitExceeded):
		return apierr.Wrap(err, apierr.Precondition,
			"The configuration has more devices than this host can simulate.",
			"Remove devices from the configuration, or run it on a host with more memory.")
	case errors.Is(err, ErrSimulationSessionIDRequired):
		return apierr.Wrap(err, apierr.InvalidInput, "A trunk binding needs a scenario ID.",
			"Name the scenario (--session on the CLI), then start again.").WithField("sessionId")
	case errors.Is(err, ErrSimulationSessionConflict):
		return apierr.Wrap(err, apierr.SessionConflict,
			"The interface or VLAN is already used by another running scenario.",
			"Stop that scenario first, or pick another interface or VLAN.")
	case errors.Is(err, ErrSimulationSessionCapacity):
		return apierr.Wrap(err, apierr.Conflict,
			"The daemon is already running its maximum number of scenarios.",
			"Stop a running scenario, then start this one.")
	case errors.Is(err, ErrSimulationDeviceCapacity):
		return apierr.Wrap(err, apierr.Conflict,
			"Running this scenario would exceed the daemon's total device capacity.",
			"Stop a running scenario to free capacity, then start this one.")
	}
	return nil
}

// topologyRefusal turns compiler findings into one refusal. A binding the
// operator has not approved is the headline when present; everything else is
// a configuration problem. err is the failure as the daemon returned it (its
// scrub included), which is what the refusal carries for the log.
func topologyRefusal(err error, topologyErr *fabric.UnsafeTopologyError) *apierr.Error {
	details := diagnosticDetails(topologyErr.Diagnostics)
	for _, diagnostic := range topologyErr.Diagnostics {
		if diagnostic.Code == fabric.CodeAttachmentPolicyDenied {
			return apierr.Wrap(err, apierr.InterfaceNotApproved, diagnostic.Message, diagnostic.Hint).
				WithDetails(details...)
		}
	}
	return apierr.Wrap(err, apierr.ConfigInvalid,
		"The scenario cannot be compiled into a safe topology.",
		"Fix the problems listed; Preflight reports the same list.").WithDetails(details...)
}

func writeManagedConfigPathError(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, config.ErrPathOutsideManagedRoots) {
		return false
	}
	writeAPIError(w, r, apierr.Invalid("config_path",
		"The configuration, or a file it names, is outside NIAC-managed storage.",
		"Pick a configuration from the library (`niac list scenarios`), or import the file first."))
	return true
}

// handleSimulationRecovery serves DELETE /api/v1/simulation/recovery?sessionId=<id>:
// forget one saved session that failed recovery.
func (s *Server) handleSimulationRecovery(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	sessionID := r.URL.Query().Get("sessionId")
	if !ValidSessionID(sessionID) {
		writeAPIError(w, r, apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint))
		return
	}
	var err error
	if discardsUnsaved(r) {
		err = s.daemon.ForgetSavedSession(sessionID)
	} else {
		err = s.daemon.ForgetSavedScenario(sessionID)
	}
	if err != nil {
		if _, unsaved := errors.AsType[*UnsavedScenarioError](err); unsaved {
			writeAPIError(w, r, unsavedRefusal(i18n.RefusedForgetUnsaved, err, sessionID))
			return
		}
		if errors.Is(err, ErrSavedSessionNotFound) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
				fmt.Sprintf("No simulation %q failed to restart, so there is nothing to forget.", sessionID),
				"The Simulation page lists the simulations that did not restart."))
			return
		}
		writeAPIError(w, r, daemonFailure(internalFault(err, "The daemon could not forget the simulation.")))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{"status": "forgotten"})
}

// handleSimulationStop processes DELETE requests to stop a simulation.
func (s *Server) handleSimulationStop(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("sessionId")
	if sessionID != "" && !ValidSessionID(sessionID) {
		writeAPIError(w, r, apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint))
		return
	}
	s.stopSessionByID(w, r, sessionID)
}

// stopSessionByID stops one session, or every session when sessionID is empty.
// It backs both spellings of stop: DELETE /api/v1/simulation?sessionId=<id>
// and DELETE /api/v1/sessions/<id>. Callers validate the ID first.
func (s *Server) stopSessionByID(w http.ResponseWriter, r *http.Request, sessionID string) {
	allowSlowResponse(w)
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var err error
	if discardsUnsaved(r) {
		err = s.daemon.StopSimulation(sessionID)
	} else {
		err = s.daemon.StopSavedSimulation(sessionID)
	}
	if err != nil {
		if unsaved, ok := errors.AsType[*UnsavedScenarioError](err); ok {
			writeAPIError(w, r, unsavedRefusal(i18n.RefusedStopUnsaved, err, unsaved.SessionID))
			return
		}
		if errors.Is(err, ErrSimulationSessionNotFound) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound, "That scenario is not running.",
				"Nothing to stop. The Simulation page and `niac status` list what is running."))
			return
		}
		if errors.Is(err, ErrNoSimulationRunning) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.Precondition, "No simulation is running.", "Nothing to stop."))
			return
		}
		writeAPIError(w, r, daemonFailure(internalFault(err, "The daemon could not stop the simulation.")))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{"status": "stopped"})
}
