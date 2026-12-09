package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// Checkpoints are the seam an acceptance run resets against: save a healthy
// scenario, inject a fault, assert the consumer sees it, restore, assert it is
// gone. Without an HTTP surface that sequence could only be driven from inside
// the process, so nothing could exercise the shipped binary.
//
// Restoring does not rewind consumed timeline actions (owner decision
// 2026-09-10); a full session restart remains a separate operation.

// checkpointRequest names the checkpoint a save or restore acts on.
type checkpointRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleSessionCheckpoints(
	w http.ResponseWriter, r *http.Request, session sessionRuntime,
) {
	switch r.Method {
	case http.MethodGet:
		stack, ok := s.checkpointStack(w, r, session)
		if !ok {
			return
		}
		resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
			"sessionId":   session.id,
			"checkpoints": stack.CheckpointNames(),
		})
	case http.MethodPost:
		s.saveSessionCheckpoint(w, r, session)
	default:
		w.Header().Set("Allow", "GET, POST")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleSessionCheckpointRestore(
	w http.ResponseWriter, r *http.Request, session sessionRuntime,
) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		methodNotAllowed(w, r)
		return
	}
	stack, name, ok := s.checkpointTarget(w, r, session)
	if !ok {
		return
	}

	if err := stack.RestoreCheckpoint(name); err != nil {
		if errors.Is(err, devicestate.ErrCheckpointNotFound) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
				"No checkpoint named "+name+" exists on every device in scenario "+session.id+".",
				"Save it first with POST /api/v1/sessions/"+session.id+"/checkpoints, "+
					"or pick a name from the checkpoint list."))
			return
		}
		writeAPIError(w, r, internalFault(err, "Checkpoint "+name+" could not be restored."))
		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
		"sessionId":  session.id,
		"checkpoint": name,
		"restored":   true,
	})
}

func (s *Server) saveSessionCheckpoint(
	w http.ResponseWriter, r *http.Request, session sessionRuntime,
) {
	stack, name, ok := s.checkpointTarget(w, r, session)
	if !ok {
		return
	}

	devices := stack.SaveCheckpoint(name)

	resolver().WriteJSON(w, r, http.StatusCreated, map[string]any{
		"sessionId":  session.id,
		"checkpoint": name,
		"devices":    devices,
	})
}

// checkpointTarget resolves the stack and the checkpoint name a mutating
// request acts on, answering the client itself when either is unusable.
func (s *Server) checkpointTarget(
	w http.ResponseWriter, r *http.Request, session sessionRuntime,
) (*protocols.Stack, string, bool) {
	stack, ok := s.checkpointStack(w, r, session)
	if !ok {
		return nil, "", false
	}
	var request checkpointRequest
	if !decodeJSONStrict(w, r, &request, MaxRequestBodySize) {
		return nil, "", false
	}
	if request.Name == "" {
		writeAPIError(w, r, apierr.Invalid("name", "A checkpoint name is required.",
			`Send the name to save or restore, for example {"name":"healthy"}.`))
		return nil, "", false
	}

	return stack, request.Name, true
}

func (s *Server) checkpointStack(
	w http.ResponseWriter, r *http.Request, session sessionRuntime,
) (*protocols.Stack, bool) {
	stack := session.stack()
	if stack == nil {
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			"Scenario "+session.id+" is not serving traffic, so it has no devices to checkpoint.",
			"Start it with `niac simulation start -i <interface> --scenario <name>`, then retry."))
		return nil, false
	}

	return stack, true
}
