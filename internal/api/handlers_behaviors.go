package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/niac-go/internal/behavior"
)

func (s *Server) handleBehaviors(w http.ResponseWriter, r *http.Request) {
	stack := s.currentStack()
	if stack == nil {
		resolver().WriteJSON(w, r, http.StatusOK, behavior.Status{State: "idle"})
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, stack.BehaviorStatus())
}
