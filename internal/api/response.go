package api

import (
	"encoding/json"
	"net/http"
)

// writeJSON writes a JSON response with pretty-printing.
func (s *Server) writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}
