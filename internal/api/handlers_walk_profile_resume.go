package api

import (
	"bytes"
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	niacsnmp "github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/walkprofile"
)

func (s *Server) writeExistingWalkReview(
	w http.ResponseWriter,
	r *http.Request,
	walkName string,
	requested []byte,
) {
	content, err := s.library.ReadFile(library.KindWalks, walkName)
	if err == nil && !bytes.Equal(content, requested) {
		writeAPIError(w, r, i18n.RefusedWalkNameTaken.
			Refuse(apierr.Conflict, apierr.Values{"name": walkName}).WithField("name"))
		return
	}
	if err == nil {
		entries, parseErr := niacsnmp.ParseWalkContent(content)
		if parseErr == nil && len(entries) > 0 {
			resolver().WriteJSON(w, r, http.StatusOK, walkprofile.Infer(walkName, entries))
			return
		}
		err = parseErr
		if err == nil {
			err = errors.New("saved walk holds no SNMP entries")
		}
	}
	writeAPIError(w, r, hostFault(err, i18n.RefusedSavedWalkNotReopened, apierr.Values{"name": walkName}))
}
