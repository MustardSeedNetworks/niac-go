package api

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver/route"
)

// registerSessionRoutes registers the session-scoped runtime surface. Both
// entries go through the shared registrar, so they pick up auth, CSRF
// and rate limiting the same way every other route does.
//
// The read surfaces beneath /api/v1/sessions/{id}/ are GET-only and enforce
// that per resource. They still carry CSRF and the write limiter at the route entry because
// this subtree will also carry mutating resources (replay, capture filter,
// errors, debug) as they migrate; a GET is CSRF-exempt in practice, so the
// stricter tuple costs reads nothing and cannot be forgotten later.
func (s *Server) registerSessionRoutes(reg *route.Registrar) {
	reg.RegisterAll([]route.Route{
		{
			Path:    "/api/v1/sessions",
			Handler: s.handleSessions,
			Auth:    true,
			Methods: []string{http.MethodGet},
		},
		{
			Path:    "/api/v1/sessions/",
			Handler: s.dispatchSessionSubpath,
			Auth:    true,
			Methods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
			Limiter: limitWrite,
			CSRF:    true,
		},
	})
}

// sessionSummary is one entry in GET /api/v1/sessions.
type sessionSummary struct {
	SessionID   string `json:"sessionId"`
	Interface   string `json:"interface,omitempty"`
	ConfigPath  string `json:"configPath,omitempty"`
	DeviceCount int    `json:"deviceCount"`
}

// handleSessions lists the running sessions a client may address. Without it a
// client would have to guess session IDs to use the session-scoped routes.
func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		methodNotAllowed(w, r)
		return
	}
	ids := s.sessionIDs()
	slices.Sort(ids)
	summaries := make([]sessionSummary, 0, len(ids))
	for _, id := range ids {
		session, err := s.session(id)
		if err != nil {
			continue
		}
		summary := sessionSummary{
			SessionID:  id,
			Interface:  session.iface(),
			ConfigPath: session.configPath(),
		}
		if cfg := session.config(); cfg != nil {
			summary.DeviceCount = cfg.DeviceCount()
		}
		summaries = append(summaries, summary)
	}
	resolver().WriteJSON(w, r, http.StatusOK, summaries)
}

// dispatchSessionSubpath routes /api/v1/sessions/{id}/{resource}. The session
// is resolved once here and passed to each handler, so no runtime handler can
// read a process-wide "selected" session.
//
// Every resource under this prefix shares one route policy entry. A resource
// needing stricter policy than its siblings must be registered as its own
// literal path instead, the way /api/v1/config/import is split from
// /api/v1/config.
func (s *Server) dispatchSessionSubpath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/")
	sessionID, resource, found := strings.Cut(rest, "/")
	if sessionID == "" {
		writeAPIError(w, r, apierr.New(apierr.NotFound, "The request names no scenario ID.",
			"List the running scenarios with `niac status`, then address one as /api/v1/sessions/<id>/."))
		return
	}
	if !ValidSessionID(sessionID) {
		writeAPIError(w, r, apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint))
		return
	}
	if !found || resource == "" {
		if r.Method == http.MethodDelete {
			// Resolved here, not left to the daemon, so an unknown ID answers
			// the same 404 the read resources under this prefix answer.
			if _, err := s.session(sessionID); err != nil {
				s.writeSessionLookupError(w, r, sessionID, err)
				return
			}
			s.stopSessionByID(w, r, sessionID)
			return
		}
		writeAPIError(w, r, apierr.New(apierr.NotFound, "The request names no resource of scenario "+sessionID+".",
			"Name one, such as topology, devices, clients or capture/export."))
		return
	}

	session, err := s.session(sessionID)
	if err != nil {
		s.writeSessionLookupError(w, r, sessionID, err)
		return
	}

	handler, ok := s.sessionResourceHandler(resource)
	if !ok {
		writeAPIError(w, r, apierr.New(apierr.NotFound,
			fmt.Sprintf("Scenarios have no resource named %q.", resource),
			"Use one of topology, devices, interfaces, segments, neighbors, clients, notifications, pins, "+
				"stats, runtime, capture/export or checkpoints."))
		return
	}
	handler(w, r, session)
}

type sessionHandler func(http.ResponseWriter, *http.Request, sessionRuntime)

// sessionResourceHandler maps a resource segment to its handler. Adding a
// runtime surface means adding it here, which is also the list a reviewer
// checks to confirm nothing still reads global state.
func (s *Server) sessionResourceHandler(resource string) (sessionHandler, bool) {
	handlers := map[string]sessionHandler{
		"topology":      s.handleSessionTopology,
		"devices":       s.handleSessionDevices,
		"interfaces":    s.handleSessionInterfaces,
		"segments":      s.handleSessionSegments,
		"neighbors":     s.handleSessionNeighbors,
		"clients":       s.handleSessionClients,
		"notifications": s.handleSessionNotifications,
		"pins":          s.handleSessionPins,
		"stats":         s.handleSessionStats,
		"runtime":       s.handleSessionRuntime,
		// Two segments deep: dispatchSessionSubpath cuts the session ID off
		// the front and leaves the rest whole, so the key is the full
		// resource path.
		"capture/export":      s.handleSessionCaptureExport,
		"checkpoints":         s.handleSessionCheckpoints,
		"checkpoints/restore": s.handleSessionCheckpointRestore,
	}
	handler, ok := handlers[resource]
	return handler, ok
}

func (s *Server) writeSessionLookupError(
	w http.ResponseWriter, r *http.Request, sessionID string, err error,
) {
	if errors.Is(err, ErrSessionNotFound) {
		writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
			fmt.Sprintf("No running scenario is named %q.", sessionID),
			"List the running scenarios with `niac status`, or start one with "+
				"`niac simulation start -i <interface> --scenario <name>`."))
		return
	}
	writeAPIError(w, r, internalFault(err, "Scenario "+sessionID+" could not be looked up."))
}

func requireGet(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet {
		return true
	}
	w.Header().Set("Allow", http.MethodGet)
	methodNotAllowed(w, r)
	return false
}
