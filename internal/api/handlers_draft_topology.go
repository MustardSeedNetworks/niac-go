package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/drafttopology"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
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
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotRead, name, err)
		return
	}
	draft.Content, err = s.rebaseCapturedDraftContent(draft.Content)
	if err != nil {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotRead, name, err)
		return
	}
	if draft.Revision != revision {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotSaved, name, library.ErrRevisionMismatch)
		return
	}

	var mutation drafttopology.Mutation
	if !decodeRechecked(w, r, &mutation, MaxRequestBodySize) {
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
		writeAPIError(w, r, i18n.RefusedDraftProfileUnusable.Refuse(apierr.ConfigInvalid, nil).
			WithDetails(apierr.Detail{Reason: profileErr.Error()}).WithCause(profileErr))
		return
	}
	if mutationErr := drafttopology.Apply(cfg, mutation); mutationErr != nil {
		writeDraftTopologyError(w, r, mutationErr)
		return
	}
	content, err := config.MarshalConfigYAMLIn(cfg, s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, fault(err, i18n.RefusedDraftNotWritten, nil))
		return
	}
	if !s.validateDraftContent(w, r, string(content)) {
		return
	}
	updated, err := s.library.ReplaceDraft(name, revision, string(content))
	if err != nil {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotSaved, name, err)
		return
	}
	s.writeDraft(w, r, http.StatusOK, updated)
}

func writeDraftTopologyError(w http.ResponseWriter, r *http.Request, err error) {
	finding := apierr.Detail{Reason: topologyFinding(err)}
	switch {
	case drafttopology.IsInvalid(err):
		writeAPIError(w, r, i18n.RefusedDraftTopologyInvalid.
			Refuse(apierr.ConfigInvalid, nil).WithDetails(finding).WithCause(err))
	case drafttopology.IsNotFound(err):
		writeAPIError(w, r, i18n.RefusedDraftTopologyMissing.
			Refuse(apierr.NotFound, nil).WithDetails(finding).WithCause(err))
	case drafttopology.IsConflict(err):
		writeAPIError(w, r, i18n.RefusedDraftTopologyConflict.
			Refuse(apierr.Conflict, nil).WithDetails(finding).WithCause(err))
	default:
		writeAPIError(w, r, fault(err, i18n.RefusedDraftTopologyNotApplied, nil))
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
