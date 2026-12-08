package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	niacsnmp "github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/walkprofile"
)

type createCapturedProfileRequest struct {
	Role       string `json:"role"`
	DeviceType string `json:"deviceType"`
	Vendor     string `json:"vendor"`
	Model      string `json:"model"`
	Platform   string `json:"platform"`
	Software   string `json:"software"`
	WalkName   string `json:"walkName"`
}

func errCapturedWalkUnavailable(walkName string, cause error) *apierr.Error {
	return apierr.Wrap(cause, apierr.InvalidInput,
		fmt.Sprintf("The captured walk %q is not in the content library or is too large to reuse.", walkName),
		"Import the walk again and review it, then create the profile from the reviewed walk.").
		WithField("walkName")
}

func capturedProfileSaveFailure(err error, role string) *apierr.Error {
	switch {
	case errors.Is(err, scenario.ErrInvalidProfile):
		_, finding, _ := strings.Cut(err.Error(), ": ")
		return apierr.Wrap(err, apierr.InvalidInput,
			"The captured profile is not valid: "+strings.TrimSuffix(finding, ".")+".",
			"Correct the profile fields and save again.")
	case errors.Is(err, scenario.ErrProfileExists):
		return apierr.Wrap(err, apierr.Conflict,
			fmt.Sprintf("A device profile with role %q already exists.", role),
			"Pick another role name.").WithField("role")
	default:
		return walkReadFault(err, "The captured profile could not be saved.")
	}
}

func (s *Server) handleCapturedProfileCreate(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	var request createCapturedProfileRequest
	if !decodeJSONStrict(w, r, &request, MaxRequestBodySize) {
		return
	}
	if !validCapturedWalkName(request.WalkName) {
		writeAPIError(w, r, errCapturedWalkUnavailable(request.WalkName, nil))
		return
	}
	entry, err := s.library.FileEntryByName(library.KindWalks, request.WalkName)
	if err != nil || entry.SizeBytes > MaxWalkImportSize {
		writeAPIError(w, r, errCapturedWalkUnavailable(request.WalkName, err))
		return
	}
	content, err := s.library.ReadFile(library.KindWalks, request.WalkName)
	if err != nil {
		if errors.Is(err, library.ErrNotFound) || errors.Is(err, library.ErrInvalidName) {
			writeAPIError(w, r, errCapturedWalkUnavailable(request.WalkName, err))
			return
		}
		writeAPIError(
			w,
			r,
			walkReadFault(err, fmt.Sprintf("The captured walk %s could not be read.", request.WalkName)),
		)
		return
	}
	entries, err := niacsnmp.ParseWalkContent(content)
	if err != nil || len(entries) == 0 {
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
			fmt.Sprintf("The captured walk %s holds no SNMP data a device profile can reuse.", request.WalkName),
			"Capture the device again with `snmpwalk -On`, import it, and review it before creating the profile.").
			WithField("walkName"))
		return
	}
	profile := walkprofile.Infer(request.WalkName, entries).Profile
	profile.Role = strings.TrimSpace(request.Role)
	profile.DeviceType = strings.TrimSpace(request.DeviceType)
	profile.Vendor = strings.TrimSpace(request.Vendor)
	profile.Model = strings.TrimSpace(request.Model)
	profile.Platform = strings.TrimSpace(request.Platform)
	profile.Software = strings.TrimSpace(request.Software)
	if err = scenario.SaveCustomProfile(s.library.Root(), profile); err != nil {
		writeAPIError(w, r, capturedProfileSaveFailure(err, profile.Role))
		return
	}
	s.logger.InfoContext(
		r.Context(), "[API] captured scenario profile created",
		"role", profile.Role, "walk", profile.WalkName,
	)
	w.WriteHeader(http.StatusCreated)
	s.writeJSON(w, profile)
}
