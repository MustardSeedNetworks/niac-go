package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/drafttopology"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

func (s *Server) handleLibraryDraftTopologyMutation(
	w http.ResponseWriter,
	r *http.Request,
	name string,
) {
	revision, ok := requireIfMatch(w, r, "draft")
	if !ok {
		return
	}
	draft, err := s.library.ReadDraft(name)
	if err != nil {
		s.writeDraftStoreError(w, r, "read for the topology change", name, err)
		return
	}
	draft.Content, err = s.rebaseCapturedDraftContent(draft.Content)
	if err != nil {
		s.writeDraftStoreError(w, r, "prepared for the topology change", name, err)
		return
	}
	if draft.Revision != revision {
		s.writeDraftStoreError(w, r, "saved with the topology change", name, library.ErrRevisionMismatch)
		return
	}

	var mutation drafttopology.Mutation
	if !decodeJSONStrict(w, r, &mutation, MaxRequestBodySize) {
		return
	}
	if sourceErr := drafttopology.ValidateSource(draft.Content); sourceErr != nil {
		writeDraftTopologyError(w, r, sourceErr)
		return
	}
	cfg, err := s.loadCallerScenario([]byte(draft.Content), s.unsavedScenarioDir())
	if errors.Is(err, config.ErrNoDevicesDefined) {
		// The draft this mutation is about to add the first device to. The
		// loader refuses a device-less config because a runnable one must
		// describe at least one device; treating that as a broken draft made
		// it impossible to add a device to an empty draft at all.
		err = nil
	}
	if err != nil {
		writeAPIError(w, r, errDraftConfigInvalid(err))
		return
	}
	if profileErr := s.enrichCapturedDraftProfile(cfg, &mutation); profileErr != nil {
		writeAPIError(w, r, apierr.Wrap(profileErr, apierr.ConfigInvalid,
			"The captured profile for the new device cannot be used: "+profileErr.Error()+".",
			"Re-import the captured walk or pick another device profile, then add the device again."))
		return
	}
	if mutationErr := drafttopology.Apply(cfg, mutation); mutationErr != nil {
		writeDraftTopologyError(w, r, mutationErr)
		return
	}
	content, err := config.MarshalConfigYAMLIn(cfg, s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The draft configuration could not be written back to YAML."))
		return
	}
	if !s.validateDraftContent(w, r, string(content)) {
		return
	}
	updated, err := s.library.ReplaceDraft(name, revision, string(content))
	if err != nil {
		s.writeDraftStoreError(w, r, "saved with the topology change", name, err)
		return
	}
	s.writeDraft(w, r, http.StatusOK, updated)
}

func writeDraftTopologyError(w http.ResponseWriter, r *http.Request, err error) {
	finding := topologyFinding(err)
	switch {
	case drafttopology.IsInvalid(err):
		writeAPIError(w, r, apierr.Wrap(err, apierr.ConfigInvalid,
			"The topology change is not valid: "+finding+".",
			"Correct the change in the topology editor and apply it again."))
	case drafttopology.IsNotFound(err):
		writeAPIError(w, r, apierr.Wrap(err, apierr.NotFound,
			"The topology change refers to something that is not in the draft: "+finding+".",
			"Reload the draft, since it may have changed, and pick an existing device, interface or link."))
	case drafttopology.IsConflict(err):
		writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict,
			"The topology change clashes with the draft: "+finding+".",
			"Pick a free name or interface, or remove the existing one first."))
	default:
		writeAPIError(w, r, internalFault(err, "The topology change could not be applied to the draft."))
	}
}

// topologyFinding is the validator's own sentence about the mutation, without
// the sentinel prefix drafttopology adds for classification.
func topologyFinding(err error) string {
	_, finding, found := strings.Cut(err.Error(), ": ")
	if !found {
		return err.Error()
	}
	return strings.TrimSuffix(finding, ".")
}
