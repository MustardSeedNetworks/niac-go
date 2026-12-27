package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// CaptureRequest starts a standalone packet capture session that runs
// independently of any simulation. The Packet Capture page in the UI
// uses this when the user wants to sniff an interface without booting
// the protocol stack on it.
type CaptureRequest struct {
	Interface string `json:"interface"`
	// Filter is an optional libpcap BPF expression. Applied after the
	// capture handle opens. Empty means "no filter — capture everything".
	Filter string `json:"filter,omitempty"`
}

// CaptureStatus is the response body for the GET /api/v1/capture
// endpoint and is also returned from POST on success.
type CaptureStatus struct {
	Running   bool   `json:"running"`
	Interface string `json:"interface,omitempty"`
	Filter    string `json:"filter,omitempty"`
	StartedAt string `json:"startedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
	// Packets is the running count of packets the capture has observed
	// since it started. Updated by the capture loop.
	Packets uint64 `json:"packets"`
	// PacketsDropped and PacketsIfDropped are the capture ring's and the
	// interface's own loss counters. Packets counts frames libpcap already
	// delivered, so a non-zero value here is the only sign that the capture
	// is incomplete.
	PacketsDropped   uint64 `json:"packetsDropped"`
	PacketsIfDropped uint64 `json:"packetsIfDropped"`
}

// CaptureController is the daemon-side surface the API server uses to
// drive standalone capture. Kept separate from DaemonController so the
// existing simulation-only flows keep their tight interface.
type CaptureController interface {
	StartCapture(req CaptureRequest) error
	StopCapture() error
	GetCaptureStatus() CaptureStatus
}

// SetCaptureController wires a CaptureController into the server. Like
// SetDaemonController this is called by the daemon at startup; in tests
// the controller is nil and the endpoints return 501.
func (s *Server) SetCaptureController(c CaptureController) {
	s.captureController = c
}

// handleStandaloneCapture routes the /api/v1/capture lifecycle.
//
//	GET    → current status
//	POST   → start (idempotent: returns 409 if already running)
//	DELETE → stop  (idempotent: returns 200 even when not running)
func (s *Server) handleStandaloneCapture(w http.ResponseWriter, r *http.Request) {
	if s.captureController == nil {
		writeAPIError(w, r, apierr.New(apierr.Precondition,
			"Standalone packet capture is only available when NIAC runs as a daemon, and this server is not one.",
			"Start NIAC with `niac daemon` (the installed service does this), then retry."))
		return
	}

	switch r.Method {
	case http.MethodGet:
		resolver().WriteJSON(w, r, http.StatusOK, s.captureController.GetCaptureStatus())
	case http.MethodPost:
		s.handleStandaloneCaptureStart(w, r)
	case http.MethodDelete:
		s.handleStandaloneCaptureStop(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleStandaloneCaptureStart(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	var req CaptureRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}

	if req.Interface == "" {
		writeAPIError(w, r, apierr.Invalid("interface", "A capture needs an interface to listen on.",
			"Name one from `niac list interfaces`, then start the capture again."))
		return
	}

	if err := s.captureController.StartCapture(req); err != nil {
		writeAPIError(w, r, captureStartFailure(err, req.Interface))
		return
	}

	resolver().WriteJSON(w, r, http.StatusCreated, s.captureController.GetCaptureStatus())
}

// captureStartFailure puts the controller's refusals on their own codes;
// anything else is a fault inside the daemon.
func captureStartFailure(err error, iface string) *apierr.Error {
	if refusal, ok := apierr.As(err); ok {
		return refusal
	}
	switch {
	case errors.Is(err, ErrCaptureAlreadyRunning):
		return apierr.Wrap(err, apierr.Conflict, "A standalone capture is already running.",
			"Stop it first with DELETE /api/v1/capture, then start the new one.")
	case errors.Is(err, ErrCaptureConflictsWithSim):
		return apierr.Wrap(err, apierr.Conflict,
			"A standalone capture cannot start while a simulation is running.",
			"Stop the simulation with `niac simulation stop <id>`, then start the capture.")
	case errors.Is(err, ErrCaptureInterfaceNotFound):
		return apierr.Wrap(err, apierr.NotFound, "Interface "+iface+" was not found on this host.",
			"List the host's interfaces with `niac list interfaces` and pick one of them.").WithField("interface")
	}
	return internalFault(err, "The standalone capture could not be started on "+iface+".")
}

func (s *Server) handleStandaloneCaptureStop(w http.ResponseWriter, r *http.Request) {
	if err := s.captureController.StopCapture(); err != nil {
		writeAPIError(w, r, internalFault(err, "The standalone capture could not be stopped."))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{"status": "stopped"})
}

// Capture-control sentinel errors. Exported so the daemon can wrap them
// (errors.Is checks downstream) and so test code can match without
// scraping message strings.
var (
	ErrCaptureAlreadyRunning    = errors.New("standalone capture already running")
	ErrCaptureConflictsWithSim  = errors.New("cannot start standalone capture while a simulation is running")
	ErrCaptureInterfaceNotFound = errors.New("capture interface not found")
)
