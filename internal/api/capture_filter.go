package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
)

// CaptureFilterResponse represents the current BPF capture filter state.
type CaptureFilterResponse struct {
	Active bool   `json:"active"`
	Filter string `json:"filter"`
}

// CaptureFilterRequest represents a request to set a BPF capture filter.
type CaptureFilterRequest struct {
	Filter string `json:"filter"`
}

// handleCaptureFilter routes GET/PUT/DELETE for /api/v1/capture/filter.
func (s *Server) handleCaptureFilter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleCaptureFilterGet(w, r)
	case http.MethodPut:
		s.handleCaptureFilterSet(w, r)
	case http.MethodDelete:
		s.handleCaptureFilterClear(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		methodNotAllowed(w, r)
	}
}

// invalidBPFFilter refuses a filter libpcap would not compile. The compile
// error describes the caller's own expression, so it is the finding the
// operator needs and goes in the details; it is also the logged cause. Without
// Npcap nothing compiles, whatever the expression is.
func invalidBPFFilter(err error) *apierr.Error {
	if errors.Is(err, capture.ErrCaptureLibraryMissing) {
		return apierr.Wrap(err, apierr.Precondition,
			"The BPF filter could not be checked because Npcap is not installed.", capture.CaptureLibraryHint)
	}
	return apierr.Wrap(err, apierr.InvalidInput, "The BPF filter expression was not accepted.",
		"Fix the expression using libpcap filter syntax, for example `arp or icmp`, or leave the filter empty.").
		WithField("filter").
		WithDetails(apierr.Detail{Field: "filter", Reason: err.Error()})
}

// handleCaptureFilterGet returns the current filter state.
func (s *Server) handleCaptureFilterGet(w http.ResponseWriter, r *http.Request) {
	stack := s.currentStack()
	if stack == nil {
		resolver().WriteJSON(w, r, http.StatusOK, CaptureFilterResponse{Active: false, Filter: ""})

		return
	}

	filter := stack.CaptureFilter()
	resolver().WriteJSON(w, r, http.StatusOK, CaptureFilterResponse{
		Active: filter != "",
		Filter: filter,
	})
}

// handleCaptureFilterSet validates and applies a BPF filter.
func (s *Server) handleCaptureFilterSet(w http.ResponseWriter, r *http.Request) {
	stack := s.currentStack()
	if stack == nil {
		writeAPIError(w, r, errNoSimulation)

		return
	}

	var req CaptureFilterRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}

	if err := stack.SetCaptureFilter(req.Filter); err != nil {
		writeAPIError(w, r, invalidBPFFilter(err))

		return
	}

	s.logger.InfoContext(r.Context(), "[API] Capture filter set", "filter", req.Filter)
	resolver().WriteJSON(w, r, http.StatusOK, CaptureFilterResponse{
		Active: req.Filter != "",
		Filter: req.Filter,
	})
}

// handleCaptureFilterClear removes the active BPF filter.
func (s *Server) handleCaptureFilterClear(w http.ResponseWriter, r *http.Request) {
	stack := s.currentStack()
	if stack == nil {
		writeAPIError(w, r, errNoSimulation)

		return
	}

	if err := stack.SetCaptureFilter(""); err != nil {
		writeAPIError(w, r, internalFault(err, "The capture filter could not be cleared."))

		return
	}

	s.logger.InfoContext(r.Context(), "[API] Capture filter cleared")
	resolver().WriteJSON(w, r, http.StatusOK, CaptureFilterResponse{Active: false, Filter: ""})
}
