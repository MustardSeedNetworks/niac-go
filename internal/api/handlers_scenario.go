package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

type scenarioGenerateResponse struct {
	Content  string            `json:"content"`
	Manifest scenario.Manifest `json:"manifest"`
}

func (s *Server) handleScenarioPacks(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, scenario.Packs())
}

func (s *Server) handleScenarioProfiles(w http.ResponseWriter, r *http.Request) {
	profiles := scenario.Profiles()
	if !s.libraryReady() {
		resolver().WriteJSON(w, r, http.StatusOK, profiles)
		return
	}
	custom, err := scenario.CustomProfiles(s.library.Root())
	if err != nil {
		writeAPIError(w, r, hostFailure(err, "The captured device profiles in the library could not be read."))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, append(profiles, custom...))
}

func (s *Server) handleScenarioGenerate(w http.ResponseWriter, r *http.Request) {
	var request scenario.Request
	if !decodeJSONStrict(w, r, &request, MaxRequestBodySize) {
		return
	}

	result, err := scenario.Generate(request)
	if err != nil {
		writeAPIError(w, r, generateRefusal(err))
		return
	}
	resolver().WriteJSON(
		w, r, http.StatusOK,
		scenarioGenerateResponse{Content: string(result.YAML), Manifest: result.Manifest},
	)
}

// generateRefusal says why a pack could not be generated: a request the
// generator refuses names its finding (the pack, profile or count at fault),
// and anything else is the generator's own fault.
func generateRefusal(err error) *apierr.Error {
	if errors.Is(err, scenario.ErrInvalidRequest) {
		return apierr.Wrap(err, apierr.InvalidInput, "The scenario pack could not be generated from these choices.",
			"Change the choice listed, then generate again; `niac scenario generate --help` lists the packs "+
				"and options.").WithDetails(apierr.Detail{Reason: strings.TrimPrefix(
			strings.TrimPrefix(err.Error(), scenario.ErrInvalidRequest.Error()), ": ")})
	}
	return internalFault(err, "The scenario generator failed on a valid request.")
}
