// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
)

// ServiceRestartResponse answers an accepted restart. StartedAt is when the
// running daemon started; the client polls /__version until its startedAt
// differs, which is the restarted daemon answering.
type ServiceRestartResponse struct {
	StartedAt string `json:"startedAt"`
}

// startedAt is when this daemon started, in the one form /__version and the
// restart answer share, so a client compares them as strings.
func (s *Server) startedAt() string {
	return s.startTime.UTC().Format(time.RFC3339Nano)
}

// handleServiceRestart restarts NIAC for a signed-in administrator who has
// re-entered the password (requireStepUp, ADR 0010). It answers before the
// restart begins: the graceful shutdown waits for this response to finish.
// Every session ends, so the client sends the operator to sign in once the
// restarted daemon answers; saved simulations come back on their own.
func (s *Server) handleServiceRestart(w http.ResponseWriter, r *http.Request) {
	if s.cfg.RequestRestart == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	s.logger.InfoContext(r.Context(), "Restart requested by an administrator",
		"event", "service.restart_requested", "user", auth.UserFromContext(r.Context()))
	resolver().WriteJSON(w, r, http.StatusAccepted, ServiceRestartResponse{StartedAt: s.startedAt()})
	s.cfg.RequestRestart()
}
