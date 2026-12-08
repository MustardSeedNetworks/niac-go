package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

type draftCreateRequest struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type draftReplaceRequest struct {
	Content string `json:"content"`
}

func (s *Server) handleLibraryDrafts(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")

	switch r.Method {
	case http.MethodGet:
		s.handleLibraryDraftList(w, r)
	case http.MethodPost:
		s.handleLibraryDraftCreate(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleLibraryDraftByName(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/library/drafts/")
	if name == "" {
		writeAPIError(w, r, apierr.Invalid("name", "A draft name is required in the request path.",
			"Request /api/v1/library/drafts/<name>."))
		return
	}
	if draftName, action, found := strings.Cut(name, "/"); found {
		if strings.Contains(draftName, "/") {
			writeAPIError(w, r, errUnknownDraftOperation(r.URL.Path))
			return
		}
		switch action {
		case "topology":
			if r.Method != http.MethodPatch {
				w.Header().Set("Allow", "PATCH")
				methodNotAllowed(w, r)
				return
			}
			s.handleLibraryDraftTopologyMutation(w, r, draftName)
		case "behaviors":
			if r.Method != http.MethodPut {
				w.Header().Set("Allow", "PUT")
				methodNotAllowed(w, r)
				return
			}
			s.handleLibraryDraftBehaviorsReplace(w, r, draftName)
		default:
			writeAPIError(w, r, errUnknownDraftOperation(r.URL.Path))
		}
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleLibraryDraftRead(w, r, name)
	case http.MethodPut:
		s.handleLibraryDraftReplace(w, r, name)
	case http.MethodDelete:
		s.handleLibraryDraftDelete(w, r, name)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		methodNotAllowed(w, r)
	}
}

func (s *Server) handleLibraryDraftList(w http.ResponseWriter, r *http.Request) {
	entries, err := s.library.ListDrafts()
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The drafts could not be listed."))
		return
	}
	s.writeJSON(w, entries)
}

func (s *Server) handleLibraryDraftCreate(w http.ResponseWriter, r *http.Request) {
	var req draftCreateRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	content, ok := s.prepareDraftContent(w, r, req)
	if !ok {
		return
	}

	draft, err := s.library.CreateDraft(req.Name, content)
	if err != nil {
		s.writeDraftStoreError(w, r, "created", req.Name, err)
		return
	}
	w.Header().Set("Location", "/api/v1/library/drafts/"+draft.Name)
	s.writeDraft(w, http.StatusCreated, draft)
}

func (s *Server) prepareDraftContent(
	w http.ResponseWriter, r *http.Request, req draftCreateRequest,
) (string, bool) {
	if strings.TrimSpace(req.Content) == "" {
		writeAPIError(w, r, errDraftContentRequired)
		return "", false
	}
	content, err := s.rebaseCapturedDraftContent(req.Content)
	if err != nil {
		writeAPIError(w, r, errDraftConfigInvalid(err))
		return "", false
	}
	return content, s.validateDraftContent(w, r, content)
}

func (s *Server) handleLibraryDraftRead(w http.ResponseWriter, r *http.Request, name string) {
	draft, err := s.library.ReadDraft(name)
	if err != nil {
		s.writeDraftStoreError(w, r, "read", name, err)
		return
	}
	draft.Content, err = s.rebaseCapturedDraftContent(draft.Content)
	if err != nil {
		s.writeDraftStoreError(w, r, "prepared for display", name, err)
		return
	}
	draft.SizeBytes = int64(len(draft.Content))
	s.writeDraft(w, http.StatusOK, draft)
}

func (s *Server) handleLibraryDraftReplace(w http.ResponseWriter, r *http.Request, name string) {
	revision, ok := requireDraftIfMatch(w, r)
	if !ok {
		return
	}
	var req draftReplaceRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	content, err := s.rebaseCapturedDraftContent(req.Content)
	if err != nil {
		writeAPIError(w, r, errDraftConfigInvalid(err))
		return
	}
	if !s.validateDraftContent(w, r, content) {
		return
	}

	draft, err := s.library.ReplaceDraft(name, revision, content)
	if err != nil {
		s.writeDraftStoreError(w, r, "saved", name, err)
		return
	}
	s.writeDraft(w, http.StatusOK, draft)
}

func (s *Server) handleLibraryDraftDelete(w http.ResponseWriter, r *http.Request, name string) {
	revision, ok := requireDraftIfMatch(w, r)
	if !ok {
		return
	}
	if err := s.library.DeleteDraft(name, revision); err != nil {
		s.writeDraftStoreError(w, r, "deleted", name, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) validateDraftContent(w http.ResponseWriter, r *http.Request, content string) bool {
	if strings.TrimSpace(content) == "" {
		writeAPIError(w, r, errDraftContentRequired)
		return false
	}
	if len(content) > MaxScenarioConfigSize {
		writeAPIError(w, r, apierr.Invalid("content",
			"The draft content is larger than the "+maxScenarioConfigText()+" limit.",
			"Remove devices or comments, or split the scenario into smaller drafts."))
		return false
	}

	// A draft with no devices yet is work in progress, not an invalid config.
	// The loader refuses one because a *runnable* config must describe at
	// least one device, and that rule still holds where it matters: starting a
	// session and preflighting one both load the content through the same
	// path. Refusing it here instead made "author a network from empty"
	// impossible -- the wizard could not create the draft it was about to fill
	// in.
	if _, err := config.LoadYAMLBytes([]byte(content)); errors.Is(err, config.ErrNoDevicesDefined) {
		return true
	}

	cfg, ok := s.validateConfigContent(w, r, content)
	return ok && s.authorizeConfigEntitlements(w, r, cfg)
}

func quoteDraftETag(revision string) string {
	return `"` + revision + `"`
}

func requireDraftIfMatch(w http.ResponseWriter, r *http.Request) (string, bool) {
	raw := strings.TrimSpace(r.Header.Get("If-Match"))
	if raw == "" {
		writeAPIError(w, r, apierr.Invalid("revision",
			"This change needs the draft revision it was made against, and the If-Match header is missing.",
			"Reload the draft and send its ETag in If-Match."))
		return "", false
	}
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' || strings.Contains(raw[1:len(raw)-1], `"`) {
		writeAPIError(w, r, apierr.Invalid("revision",
			"The If-Match header must hold exactly one quoted strong ETag.",
			"Send the draft's ETag unchanged, including its quotes."))
		return "", false
	}
	return raw[1 : len(raw)-1], true
}

func (s *Server) writeDraft(w http.ResponseWriter, status int, draft *library.Draft) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", quoteDraftETag(draft.Revision))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(draft)
}

func (s *Server) writeDraftStoreError(
	w http.ResponseWriter,
	r *http.Request,
	operation string,
	name string,
	err error,
) {
	switch {
	case errors.Is(err, library.ErrInvalidName):
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
			fmt.Sprintf("%q is not a valid draft name.", name),
			"Use only letters, numbers, dots, dashes and underscores.").WithField("name"))
	case errors.Is(err, library.ErrEmptyContent):
		writeAPIError(w, r, errDraftContentRequired)
	case errors.Is(err, library.ErrAlreadyExists):
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			fmt.Sprintf("A draft named %s already exists.", name), "Pick another name.").WithField("name"))
	case errors.Is(err, library.ErrNotFound):
		writeAPIError(w, r, apierr.New(apierr.NotFound,
			fmt.Sprintf("Draft %s does not exist.", name),
			"Reload the draft list; it may have been deleted."))
	case errors.Is(err, library.ErrRevisionMismatch):
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			fmt.Sprintf("Draft %s changed after you loaded it, so this change was not applied.", name),
			"Reload the draft and apply your change again."))
	default:
		if classified := classify.Cause(err); classified != nil {
			writeAPIError(w, r, classified)
			return
		}
		writeAPIError(w, r, internalFault(err, fmt.Sprintf("Draft %s could not be %s.", name, operation)))
	}
}

var errDraftContentRequired = apierr.Invalid("content", "The draft has no content.",
	"Send the scenario YAML in the content field.")

func errDraftConfigInvalid(cause error) *apierr.Error {
	return apierr.Wrap(cause, apierr.ConfigInvalid, "The draft configuration could not be loaded.",
		"Open the draft in the editor and fix its YAML, then save again.")
}

func errUnknownDraftOperation(path string) *apierr.Error {
	return apierr.New(apierr.NotFound, fmt.Sprintf("There is no draft operation at %s.", path),
		"Use /api/v1/library/drafts/<name>, with /topology or /behaviors after the name.")
}

// maxScenarioConfigText is MaxScenarioConfigSize as an operator reads it.
func maxScenarioConfigText() string { return content.HumanBytes(MaxScenarioConfigSize) }
