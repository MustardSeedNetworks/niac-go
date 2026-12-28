package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

type scenarioGenerateResponse struct {
	Content  string            `json:"content"`
	Manifest scenario.Manifest `json:"manifest"`
}

func (s *Server) handleScenarioPacks(w http.ResponseWriter, r *http.Request) {
	resolver().WriteJSON(w, r, http.StatusOK, scenario.Packs())
}

// scenarioProfilesResponse lists the device profiles a simulation can use.
type scenarioProfilesResponse struct {
	Profiles []scenario.DeviceProfile `json:"profiles"`
	// Unread are the files of captured profiles that this version cannot use.
	Unread []string `json:"unread,omitempty"`
}

func (s *Server) handleScenarioProfiles(w http.ResponseWriter, r *http.Request) {
	response := scenarioProfilesResponse{Profiles: scenario.Profiles()}
	if !s.libraryReady() {
		resolver().WriteJSON(w, r, http.StatusOK, response)
		return
	}
	custom, err := scenario.CustomProfiles(s.library.Root())
	if err != nil {
		writeAPIError(w, r, hostFailure(err, "The captured device profiles in the library could not be read."))
		return
	}
	if len(custom.Unread) > 0 {
		s.logger.WarnContext(
			r.Context(),
			"Captured device profiles left out: a later version of NIAC wrote them, or they are damaged",
			"event",
			"library.profiles_unread",
			"library",
			s.library.Root(),
			"files",
			custom.Unread,
		)
	}
	response.Profiles = append(response.Profiles, custom.Profiles...)
	response.Unread = custom.Unread
	resolver().WriteJSON(w, r, http.StatusOK, response)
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
