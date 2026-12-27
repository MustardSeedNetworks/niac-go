// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// SessionScenario is the scenario a session runs, or ran before it did not come back.
type SessionScenario struct {
	Content string
	// Unsaved marks one that a stop or a forget would delete for good.
	Unsaved bool
}

// UnsavedScenarioError refuses to end a session whose scenario is kept nowhere else.
type UnsavedScenarioError struct{ SessionID string }

func (e *UnsavedScenarioError) Error() string {
	return fmt.Sprintf("the scenario of session %q is not saved anywhere", e.SessionID)
}

func discardsUnsaved(r *http.Request) bool { return r.URL.Query().Get("discardUnsaved") == "true" }

func unsavedRefusal(refusal i18n.Refusal, err error, sessionID string) *apierr.Error {
	return refusal.Refuse(apierr.Conflict, apierr.Values{"session": sessionID}).WithCause(err)
}

// sessionScenario reads the scenario of a session, and answers the request if there is none.
func (s *Server) sessionScenario(w http.ResponseWriter, r *http.Request, sessionID string) (SessionScenario, bool) {
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return SessionScenario{}, false
	}
	if sessionID != "" && !ValidSessionID(sessionID) {
		writeAPIError(w, r, apierr.Invalid("sessionId", "The scenario ID is not valid.", sessionIDHint))
		return SessionScenario{}, false
	}
	scenario, err := s.daemon.SessionScenario(sessionID)
	switch {
	case errors.Is(err, ErrSimulationSessionNotFound):
		writeAPIError(w, r, i18n.RefusedScenarioNotRunning.Refuse(apierr.NotFound, nil).WithCause(err))
	case err != nil:
		writeAPIError(w, r, hostFault(err, i18n.RefusedScenarioNotRead, nil))
	default:
		return scenario, true
	}
	return SessionScenario{}, false
}

// handleSimulationUnsaved serves GET /api/v1/simulation/unsaved?sessionId=<id>: whether
// ending the session would delete the only copy of its scenario.
func (s *Server) handleSimulationUnsaved(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	if scenario, ok := s.sessionScenario(w, r, r.URL.Query().Get("sessionId")); ok {
		resolver().WriteJSON(w, r, http.StatusOK, map[string]bool{"unsaved": scenario.Unsaved})
	}
}

// handleSessionScenarioSave saves the scenario of a session into the library as it is. One that
// NIAC refuses is saved too, with what is wrong beside the success: the session may have
// failed for that very reason, and this can be the only copy.
func (s *Server) handleSessionScenarioSave(w http.ResponseWriter, r *http.Request, req libraryNetworkUploadRequest) {
	allowSlowResponse(w)
	if req.Content != "" {
		writeAPIError(w, r, apierr.Invalid("content", "The scenario of a session carries no content of its own.",
			"Send either fromSession or content, not both."))
		return
	}
	scenario, ok := s.sessionScenario(w, r, req.FromSession)
	if !ok {
		return
	}
	name, err := s.library.SaveNew(req.Name, []byte(scenario.Content))
	if err != nil {
		writeAPIError(w, r, libraryRefusal(err, i18n.RefusedNetworkMissing, req.Name, i18n.RefusedNetworkNotSaved))
		return
	}
	resolver().WriteJSON(w, r, http.StatusCreated, map[string]any{
		"success": true, "name": name, "problems": s.validateScenarioYAML([]byte(scenario.Content)),
	})
}
