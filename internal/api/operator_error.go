package api

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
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
// kept for errors.Is/As; it is never sent to the client.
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

// writeOperatorError logs the refusal's code and message under the request
// ID, then answers it with the code, message, hint and details. The cause is
// neither logged nor answered: the classified message already says what
// happened, and a cause can quote configuration values.
func writeOperatorError(w http.ResponseWriter, r *http.Request, e *OperatorError) {
	slog.Default().WarnContext(r.Context(), "[API] Request refused",
		"requestID", r.Header.Get("X-Request-ID"),
		"path", r.URL.Path,
		"errorCode", e.Code,
		"message", e.Message,
	)
	writeErrorResponse(w, r, e.Status, ErrorResponse{
		Error:   e.Code,
		Message: e.Message,
		Hint:    e.Hint,
		Details: e.Details,
	})
}

// ScrubbedError is a failure whose text the daemon has scrubbed of the loaded
// configuration's secret values, so the log may quote it when the failure is
// unclassified. The daemon wraps every failure that happens once a
// configuration is loaded.
type ScrubbedError struct {
	err  error
	text string
}

// NewScrubbedError pairs err with its scrubbed text.
func NewScrubbedError(err error, scrubbedText string) error {
	return &ScrubbedError{err: err, text: scrubbedText}
}

func (e *ScrubbedError) Error() string { return e.text }

func (e *ScrubbedError) Unwrap() error { return e.err }

// redactedCause is what the log may say about err: its scrubbed text, or, for
// a failure from before any configuration was loaded and so with no secret
// list to scrub against, only its type.
func redactedCause(err error) string {
	if err == nil {
		return ""
	}
	var scrubbed *ScrubbedError
	if !errors.As(err, &scrubbed) {
		return fmt.Sprintf("%T (text withheld: no configuration to scrub it against)", err)
	}
	return scrubbed.Error()
}
