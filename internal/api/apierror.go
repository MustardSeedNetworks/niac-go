package api

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"syscall"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/foundation/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
)

// Every failed request is answered through foundation apierr (ADR 0006): a
// code from the fleet's closed set, what happened, the next step, and the
// request ID of the log line that holds the cause. writeAPIError is the only
// way a handler answers a failure; errorFunc is the same for the registrar,
// auth, rate-limit, SSE and CSRF middleware.

// ErrSimulationConfigInvalid marks a configuration that loaded or validated
// badly. The error text is the finding, shown to the operator as-is.
var ErrSimulationConfigInvalid = errors.New("simulation configuration is invalid")

// resolver logs through the process logger (tests swap it with
// slog.SetDefault) and scrubs every cause of anything shaped like a
// credential. A configuration's own secret values are removed by the daemon,
// which knows them, before the cause reaches here.
func resolver() apierr.Resolver {
	return apierr.Resolver{Logger: slog.Default(), Scrub: redact.Cause}
}

// writeAPIError logs err's cause under the request ID and answers with the
// status its code maps to. An err that is not an *apierr.Error is an internal
// fault: the client gets a generic message and the request ID, never the text.
func writeAPIError(w http.ResponseWriter, r *http.Request, err error) {
	resolver().Write(w, r, err)
}

// csrfHeader is the input a CSRF refusal names in its field, so a client can
// tell a stale token (refetch it and retry once) from any other 403.
const csrfHeader = "X-CSRF-Token"

// errorFunc puts middleware refusals on the apierr shape. The middleware's
// own code goes to the log; a CSRF refusal also names the header at fault.
func errorFunc(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	if strings.HasPrefix(code, "csrf_token_") {
		writeAPIError(w, r, apierr.Wrap(errors.New("middleware code "+code), apierr.PermissionDenied, message,
			"Fetch a fresh token from /api/v1/csrf-token and retry; reloading the page does this.").
			WithField(csrfHeader))
		return
	}
	if code == auth.CodeSetupRequired {
		writeAPIError(w, r, apierr.Wrap(errors.New("middleware code "+code), apierr.Unauthenticated, message,
			"Stop the daemon, run `niac setup --generate-password` on this host as the daemon's account, "+
				"then start it again; or open the web UI and complete setup with the setup code."))
		return
	}
	if status == http.StatusUnauthorized && code == "unauthorized" {
		writeAPIError(w, r, apierr.Wrap(errors.New("middleware code "+code), apierr.Unauthenticated, message,
			"Sign in to the web UI; from the command line on this host, run as the daemon's account or root "+
				"so the CLI can read its local credential, or set NIAC_API_TOKEN."))
		return
	}
	if status == http.StatusForbidden && code == "forbidden" {
		writeAPIError(w, r, apierr.Wrap(errors.New("middleware code "+code), apierr.PermissionDenied,
			message, "Sign in to the web UI, or use a token with that scope: the daemon's local credential "+
				"(run the CLI as the daemon's account or root) or NIAC_API_TOKEN."))
		return
	}
	resolver().ErrorFunc()(w, r, status, code, message)
}

// invalid is an invalid_input refusal listing the inputs at fault.
func invalid(message, hint string, details ...apierr.Detail) *apierr.Error {
	return apierr.New(apierr.InvalidInput, message, hint).WithDetails(details...)
}

// detailAt names a finding's field and, when known, its 1-based source
// position, so a client can point at the line ("devices[0].ip (line 7,
// column 3)", or "line 7" with no field).
func detailAt(field, reason string, line, column int) apierr.Detail {
	if line <= 0 {
		return apierr.Detail{Field: field, Reason: reason}
	}
	position := fmt.Sprintf("line %d", line)
	if column > 0 {
		position += fmt.Sprintf(", column %d", column)
	}
	if field != "" {
		position = field + " (" + position + ")"
	}
	return apierr.Detail{Field: position, Reason: reason}
}

// ScrubbedError is a failure whose text the daemon has scrubbed of the loaded
// configuration's secret values, so the log may quote it. The daemon wraps
// every failure that happens once a configuration is loaded.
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

// withheldError stands in for a daemon failure that never passed the daemon's
// scrub: its text could quote a configuration value, so the log gets only its
// type. errors.Is and errors.As still see the original.
type withheldError struct{ err error }

func (e withheldError) Error() string {
	return fmt.Sprintf("%T (text withheld: no configuration to scrub it against)", e.err)
}

func (e withheldError) Unwrap() error { return e.err }

// daemonCause is what the log may say about a failure the daemon returned:
// the text the daemon scrubbed, or only the type of an error it did not.
func daemonCause(err error) error {
	if err == nil {
		return nil
	}
	if scrubbed, ok := errors.AsType[*ScrubbedError](err); ok {
		return scrubbed
	}
	return withheldError{err: err}
}

// daemonFailure makes a failure the daemon returned safe to resolve: a
// classified refusal keeps its code, message and hint with its cause reduced
// to daemonCause; anything else is an internal fault logged the same way.
func daemonFailure(err error) error {
	if e, ok := apierr.As(err); ok {
		return e.WithCause(daemonCause(e.Cause()))
	}
	return daemonCause(err)
}

// methodNotAllowed answers a method the handler does not serve. It keeps the
// 405 through errorFunc rather than the 400 invalid_input maps to.
func methodNotAllowed(w http.ResponseWriter, r *http.Request) {
	errorFunc(w, r, http.StatusMethodNotAllowed, "method_not_allowed",
		"This endpoint does not accept "+r.Method+".")
}

// errDaemonRequired refuses an action only the daemon can take, when NIAC was
// started some other way.
var errDaemonRequired = apierr.New(apierr.Precondition,
	"This action needs NIAC running as a daemon, and this server is not one.",
	"Start NIAC with `niac daemon` (the installed service does this), then retry.")

// errNoSimulation refuses an action that needs a running simulation.
var errNoSimulation = apierr.New(
	apierr.Precondition,
	"No simulation is running.",
	"Start a scenario on the Simulation page or with `niac simulation start -i <interface> --scenario <name>`, then retry.",
)

// internalFault is a fault inside the daemon, said in the operator's terms:
// what could not be done. The cause is logged under the request ID the
// response quotes, never sent.
func internalFault(cause error, message string) *apierr.Error {
	return apierr.Wrap(cause, apierr.Internal, message,
		"Retry once. If it fails again, report the request ID shown with this error; "+
			"the daemon log (niac.error.log) records the cause under it.")
}

// HostInterfaceListFailure classifies a failure to list the host's capture
// interfaces. A host without Npcap is the operator's to fix, so it is a
// precondition naming Npcap; anything else is an internal fault.
func HostInterfaceListFailure(err error) *apierr.Error {
	if errors.Is(err, capture.ErrCaptureLibraryMissing) {
		return apierr.Wrap(err, apierr.Precondition,
			"The network interfaces could not be listed because Npcap is not installed.",
			capture.CaptureLibraryHint)
	}
	return internalFault(err, "The network interfaces could not be listed.")
}

// sessionIDHint is the rule a scenario (session) ID must follow.
const sessionIDHint = "Use 1 to 40 lowercase letters, numbers or hyphens, starting and ending with a letter or number."

// hostFailure classifies an OS failure on the daemon's own storage: a full
// disk, a permission or a missing path becomes the refusal that names it, and
// anything else is an internal fault saying what could not be done. Only a
// failure that names its path is classified: classify reads a permission
// error without one as a raw-socket privilege, which storage never is.
func hostFailure(err error, message string) *apierr.Error {
	if errors.Is(err, syscall.ENOSPC) {
		return apierr.Wrap(err, apierr.Precondition, message+" The disk is full.",
			"Free space on the disk that holds the NIAC data directory, then retry.")
	}
	if _, onPath := errors.AsType[*fs.PathError](err); onPath {
		if refusal := classify.Cause(err); refusal != nil {
			return refusal
		}
	}
	return internalFault(err, message)
}
