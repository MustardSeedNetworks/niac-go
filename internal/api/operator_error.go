package api

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// Stable codes for a refused simulation start or preflight. Clients branch on
// these, so they never change meaning; the message and hint are for people.
const (
	CodeInterfaceNotFound    = "interface_not_found"
	CodeInterfaceNotApproved = "interface_not_approved"
	CodeInterfaceDown        = "interface_down"
	CodePermissionDenied     = "permission_denied"
	CodeConfigInvalid        = "config_invalid"
	CodeSessionConflict      = "session_conflict"
)

// ErrSimulationConfigInvalid marks a configuration that loaded or validated
// badly. The error text is the finding, shown to the operator as-is.
var ErrSimulationConfigInvalid = errors.New("simulation configuration is invalid")

// OperatorError is a refusal the operator can act on: a stable code, what
// happened in their terms, and the next step. Cause is the underlying error,
// which is logged with the request ID and never sent to the client.
type OperatorError struct {
	Status  int
	Code    string
	Message string
	Hint    string
	Details []ErrorDetail
	Cause   error
}

func (e *OperatorError) Error() string {
	if e.Cause == nil {
		return e.Message
	}
	return e.Message + ": " + e.Cause.Error()
}

func (e *OperatorError) Unwrap() error { return e.Cause }

// writeOperatorError logs the refusal with its cause and request ID, then
// answers it with the code, message, hint and details.
func writeOperatorError(w http.ResponseWriter, r *http.Request, e *OperatorError) {
	slog.Default().WarnContext(r.Context(), "[API] Request refused",
		"requestID", r.Header.Get("X-Request-ID"),
		"path", r.URL.Path,
		"errorCode", e.Code,
		"message", e.Message,
		"cause", redactedCause(e.Cause),
	)
	writeErrorResponse(w, r, e.Status, ErrorResponse{
		Error:   e.Code,
		Message: e.Message,
		Hint:    e.Hint,
		Details: e.Details,
	})
}

// spokenCredential catches a credential named in prose ("password hunter2"),
// which support.ScrubText's key=value form does not.
var spokenCredential = regexp.MustCompile(
	`(?i)\b(token|community|password|passphrase|secret|api[_-]?key)(\s+)[^\s,;:]+`)

// redactedCause is err's text with anything shaped like a credential masked.
// A cause can quote configuration values, and the log outlives the request.
func redactedCause(err error) string {
	if err == nil {
		return ""
	}
	text := support.ScrubText(err.Error(), nil)
	return spokenCredential.ReplaceAllString(text, "$1$2"+support.Placeholder)
}
