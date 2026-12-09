package api

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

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
		writeAPIError(w, r, apierr.New(apierr.Conflict,
			fmt.Sprintf("A different captured walk is already saved as %s.", walkName),
			"Rename the walk and import it again, or review the saved walk instead.").WithField("name"))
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
	writeAPIError(
		w,
		r,
		walkReadFault(err, fmt.Sprintf("The saved walk %s could not be reopened for review.", walkName)),
	)
}
