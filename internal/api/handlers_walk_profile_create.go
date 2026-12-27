package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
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
	return i18n.RefusedCapturedWalkUnavailable.
		Refuse(apierr.InvalidInput, apierr.Values{"name": walkName}).WithField("walkName").WithCause(cause)
}

func capturedProfileSaveFailure(err error, role string) *apierr.Error {
	switch {
	case errors.Is(err, scenario.ErrInvalidProfile):
		_, finding, _ := strings.Cut(err.Error(), ": ")
		return i18n.RefusedProfileInvalid.Refuse(apierr.InvalidInput, nil).
			WithDetails(apierr.Detail{Reason: finding}).WithCause(err)
	case errors.Is(err, scenario.ErrProfileExists):
		return i18n.RefusedProfileRoleTaken.
			Refuse(apierr.Conflict, apierr.Values{"role": role}).WithField("role").WithCause(err)
	default:
		return hostFault(err, i18n.RefusedProfileNotSaved, nil)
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
		writeAPIError(w, r,
			hostFault(err, i18n.RefusedCapturedWalkNotRead, apierr.Values{"name": request.WalkName}))
		return
	}
	entries, err := niacsnmp.ParseWalkContent(content)
	if err != nil || len(entries) == 0 {
		writeAPIError(w, r, i18n.RefusedCapturedWalkWithoutProfileData.
			Refuse(apierr.InvalidInput, apierr.Values{"name": request.WalkName}).WithField("walkName").WithCause(err))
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
	resolver().WriteJSON(w, r, http.StatusCreated, profile)
}
