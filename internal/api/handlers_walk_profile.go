package api

import (
	"errors"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	niacsnmp "github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
	"github.com/MustardSeedNetworks/niac-go/internal/walkcapture"
	"github.com/MustardSeedNetworks/niac-go/internal/walkprofile"
)

var importedWalkNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,126}\.walk$`)

const captureWriteDeadline = 65 * time.Second

type walkImportRequest struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type walkCaptureRequest struct {
	Name    string              `json:"name"`
	Capture walkcapture.Request `json:"capture"`
}

func (s *Server) handleWalkImport(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	var request walkImportRequest
	if !decodeRechecked(w, r, &request, MaxWalkImportBodySize) {
		return
	}
	if len(request.Content) == 0 || len(request.Content) > MaxWalkImportSize {
		writeAPIError(w, r, i18n.RefusedWalkSize.Refuse(apierr.InvalidInput, nil).WithField("content"))
		return
	}
	s.createWalkReview(w, r, request.Name, []byte(request.Content))
}

func walkCaptureFailure(err error) *apierr.Error {
	if errors.Is(err, walkcapture.ErrInvalidRequest) {
		_, finding, _ := strings.Cut(err.Error(), ": ")
		return i18n.RefusedWalkCaptureInvalid.Refuse(apierr.InvalidInput, nil).WithField("capture").
			WithDetails(apierr.Detail{Reason: finding}).WithCause(err)
	}
	return i18n.RefusedWalkCaptureFailed.Refuse(apierr.Unreachable, nil).
		WithDetails(walkCaptureFailureDetails(err)...).WithCause(err)
}

func (s *Server) handleWalkCaptureProfile(w http.ResponseWriter, r *http.Request) {
	if !s.libraryReady() {
		s.writeLibraryUnavailable(w, r)
		return
	}
	var request walkCaptureRequest
	if !decodeJSONStrict(w, r, &request, MaxRequestBodySize) {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(
		time.Now().Add(captureWriteDeadline),
	); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.logger.WarnContext(r.Context(), "[API] extend walk capture response deadline", "error", err)
	}
	content, err := walkcapture.Capture(r.Context(), request.Capture)
	if err != nil {
		writeAPIError(w, r, walkCaptureFailure(err))
		return
	}
	s.createWalkReview(w, r, request.Name, content)
}

// walkCaptureFailureDetails names which capture failure happened. Every
// non-validation failure used to collapse into one opaque string with no
// details, so a timeout, a wrong community, an unreachable host and a walk that
// blew a size limit were indistinguishable to the operator (#1488).
//
// The text is curated per case rather than echoed from the upstream error, so
// the client learns which situation it is without receiving gosnmp internals.
func walkCaptureFailureDetails(err error) []apierr.Detail {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, walkcapture.ErrEntryLimit):
		return []apierr.Detail{{Reason: "walk capture exceeded 100000 entries"}}
	case errors.Is(err, walkcapture.ErrSizeLimit):
		return []apierr.Detail{{Reason: "walk capture exceeded 16 MiB"}}
	case strings.Contains(err.Error(), "connect to SNMP target"):
		return []apierr.Detail{{Field: "target", Reason: "could not reach the target on UDP/161"}}
	default:
		return []apierr.Detail{
			{Reason: "no response from the target: it did not answer, " +
				"or the community or SNMPv3 credentials are wrong"},
		}
	}
}

func (s *Server) createWalkReview(
	w http.ResponseWriter,
	r *http.Request,
	rawName string,
	content []byte,
) {
	name := strings.TrimSpace(rawName)
	if !importedWalkNameRE.MatchString(name) || filepath.Base(name) != name {
		writeAPIError(w, r, i18n.RefusedWalkNameInvalid.
			Refuse(apierr.InvalidInput, apierr.Values{"name": name}).WithField("name"))
		return
	}
	sanitized, _, err := sanitize.Content(content, nil, sanitize.DefaultOptions())
	if err != nil {
		writeAPIError(w, r, i18n.RefusedWalkNotCleaned.Refuse(apierr.InvalidInput, nil).
			WithField("content").WithCause(err))
		return
	}
	sanitized = niacsnmp.NormalizeKnownWalkOIDs(sanitized)
	entries, leftOut, err := niacsnmp.ReadWalk(sanitized)
	if len(entries) > 0 && leftOut.Rows > 0 {
		// The line itself is withheld: it is the uploaded text.
		writeAPIError(w, r, i18n.RefusedWalkRowsUnreadable.Refuse(apierr.InvalidInput,
			apierr.Values{"rows": leftOut.Rows, "line": leftOut.Line}).WithField("content"))
		return
	}
	validation, validationErr := niacsnmp.ValidateWalkContent(name, sanitized)
	if validationErr != nil || !validation.Valid || validation.ValidLines == 0 {
		// The validator's issue list is withheld: it quotes the uploaded lines.
		writeAPIError(w, r, i18n.RefusedWalkContentInvalid.Refuse(apierr.InvalidInput, nil).WithField("content"))
		return
	}
	if err != nil || len(entries) == 0 {
		writeAPIError(w, r, i18n.RefusedWalkWithoutData.Refuse(apierr.InvalidInput, nil).WithField("content"))
		return
	}
	walkName := "captured/" + name
	if err = s.library.WriteFileNew(library.KindWalks, walkName, sanitized); errors.Is(
		err,
		library.ErrAlreadyExists,
	) {
		s.writeExistingWalkReview(w, r, walkName, sanitized)
		return
	} else if err != nil {
		writeAPIError(w, r, hostFault(err, i18n.RefusedWalkNotSaved, apierr.Values{"name": walkName}))
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, walkprofile.Infer(walkName, entries))
}

func validCapturedWalkName(name string) bool {
	const prefix = "captured/"
	return strings.HasPrefix(name, prefix) &&
		importedWalkNameRE.MatchString(strings.TrimPrefix(name, prefix)) &&
		filepath.ToSlash(name) == name
}
