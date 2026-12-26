package api

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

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
		writeAPIError(w, r, apierr.Invalid("content", "Walk content must be between 1 byte and 16 MiB.",
			"Import a smaller capture, or trim it to the device you need."))
		return
	}
	s.createWalkReview(w, r, request.Name, []byte(request.Content))
}

func walkCaptureFailure(err error) *apierr.Error {
	if errors.Is(err, walkcapture.ErrInvalidRequest) {
		return apierr.Wrap(err, apierr.InvalidInput,
			"The capture request is not valid: "+strings.TrimSuffix(err.Error(), ".")+".",
			"Correct the target and credentials in the capture form and try again.").WithField("capture")
	}
	return apierr.Wrap(err, apierr.Unreachable, "The SNMP walk of the target failed.",
		"Check the target address, that it answers SNMP on UDP/161, and the community or SNMPv3 credentials.").
		WithDetails(walkCaptureFailureDetails(err)...)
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
		writeAPIError(w, r, apierr.Invalid("name",
			fmt.Sprintf("%q is not a usable walk name; it must be a plain .walk filename.", name),
			"Use letters, numbers, dots, dashes and underscores, and end the name in .walk."))
		return
	}
	sanitized, _, err := sanitize.Content(content, nil, sanitize.DefaultOptions())
	if err != nil {
		writeAPIError(w, r, apierr.Wrap(err, apierr.InvalidInput,
			"The walk content could not be sanitized, so it was not imported.",
			"Check that the file is plain net-snmp text from `snmpwalk -On`, then import it again.").
			WithField("content"))
		return
	}
	sanitized = niacsnmp.NormalizeKnownWalkOIDs(sanitized)
	entries, leftOut, err := niacsnmp.ReadWalk(sanitized)
	if len(entries) > 0 && leftOut.Rows > 0 {
		// The line itself is withheld: it is the uploaded text.
		writeAPIError(w, r, apierr.Invalid("content",
			fmt.Sprintf("The walk has rows that can't be read (%d, the first on line %d), so it was not imported.",
				leftOut.Rows, leftOut.Line),
			"If they name objects instead of numbers, take the walk again with `snmpwalk -On`. "+
				"Otherwise correct or remove those rows."))
		return
	}
	validation, validationErr := niacsnmp.ValidateWalkContent(name, sanitized)
	if validationErr != nil || !validation.Valid || validation.ValidLines == 0 {
		// The validator's issue list is withheld: it quotes the uploaded lines.
		writeAPIError(w, r, apierr.Invalid("content",
			"The walk content is not valid net-snmp output, so it was not imported.",
			"If it names objects symbolically, re-take the capture with `snmpwalk -On`: "+
				"a named OID cannot be encoded into an SNMP response."))
		return
	}
	if err != nil || len(entries) == 0 {
		writeAPIError(w, r, apierr.Invalid("content",
			"The walk content holds no SNMP data a device can answer with.",
			"Capture the whole device with `snmpwalk -On`, then import it again."))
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
		writeAPIError(w, r, walkReadFault(err, fmt.Sprintf("The sanitized walk %s could not be saved.", walkName)))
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
