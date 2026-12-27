package api

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// Every failed request is answered through roots apierr (ADR 0006): a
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
	if _, known := apierr.As(err); !known {
		err = fault(err, i18n.RefusedDaemonFault, nil)
	}
	resolver().Write(w, r, err)
}

// errorFunc puts middleware refusals on the apierr shape. The middleware's
// own code goes to the log. NIAC words here only what the shared layer cannot say.
func errorFunc(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	if code == route.CodeCORSRefused { // roots' hint offers to allow the origin, which NIAC has no setting for
		writeAPIError(w, r, i18n.Refusal(code).Refuse(apierr.PermissionDenied, nil).
			WithCause(errors.New("middleware code "+code)))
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

// findingAt is what err says is wrong with field: worded for the page when err was
// made of an [i18n.Finding], and otherwise in err's own English.
func findingAt(field string, err error) apierr.Detail {
	if finding, ok := i18n.FindingOf(err, field); ok {
		return finding
	}
	return apierr.Detail{Field: field, Reason: err.Error()}
}

// markedFinding is [findingAt] for an error that its package marked with a sentinel, so
// that a caller can tell its kind. The mark says nothing about what is wrong.
func markedFinding(err error) apierr.Detail {
	finding := findingAt("", err)
	if mark := errors.Unwrap(err); mark != nil && finding.Text == nil {
		finding.Reason = strings.TrimPrefix(finding.Reason, mark.Error()+": ")
	}
	return finding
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
	errorFunc(w, r, http.StatusMethodNotAllowed, route.CodeMethodNotAllowed,
		"This endpoint does not accept "+r.Method+".")
}

// errDaemonRequired refuses an action only the daemon can take, when NIAC was
// started some other way.
var errDaemonRequired = i18n.RefusedNotADaemon.Refuse(apierr.Precondition, nil)

// errNoSimulation refuses an action that needs a running simulation.
var errNoSimulation = i18n.RefusedNoSimulation.Refuse(apierr.Precondition, nil)

// daemonLogPlace is where the daemon's log is on this platform.
func daemonLogPlace() string { return logging.DaemonLogPlace(runtime.GOOS) }

// daemonLog names the daemon's log and where it is.
func daemonLog() string { return "daemon log (" + daemonLogPlace() + ")" }

// fault is a fault inside the daemon: why says what could not be done. The
// cause is logged under the request ID the response quotes, never sent.
func fault(cause error, why i18n.Refusal, values apierr.Values) *apierr.Error {
	return why.Fault(cause, daemonLogPlace(), values)
}

// internalFault is a fault inside the daemon, said in the operator's terms:
// what could not be done. The cause is logged under the request ID the
// response quotes, never sent.
func internalFault(cause error, message string) *apierr.Error {
	return apierr.Wrap(cause, apierr.Internal, message,
		"Retry once. If it fails again, report the request ID shown with this error; "+
			"the "+daemonLog()+" records the cause under it.")
}

// sessionIDHint is the rule a scenario (session) ID must follow.
const sessionIDHint = "Use 1 to 40 lowercase letters, numbers or hyphens, starting and ending with a letter or number."

// hostFailure classifies an OS failure on the daemon's own storage: a full
// disk, a permission or a missing path becomes the refusal that names it, and
// anything else is an internal fault saying what could not be done.
func hostFailure(err error, message string) *apierr.Error {
	if refusal := storageRefusal(err); refusal != nil {
		return refusal
	}
	return internalFault(err, message)
}

// hostFault is hostFailure for a failure that has a text code.
func hostFault(err error, why i18n.Refusal, values apierr.Values) *apierr.Error {
	if refusal := storageRefusal(err); refusal != nil {
		return refusal
	}
	return fault(err, why, values)
}

// storageRefusal is what the operator can fix about a failure on the daemon's
// own storage, or nil when it is something else. Only a failure that names its
// path is classified: classify reads a permission error without one as a
// raw-socket privilege, which storage never is.
func storageRefusal(err error) *apierr.Error {
	if diskFull(err) {
		return i18n.RefusedDiskFull.Refuse(apierr.Precondition, nil).WithCause(err)
	}
	failed, onPath := errors.AsType[*fs.PathError](err)
	if !onPath {
		return nil
	}
	cause := classify.Cause(err)
	if cause == nil {
		return nil
	}
	var why i18n.Refusal
	values := apierr.Values{"path": failed.Path}
	switch cause.Text.Code {
	case classify.TextReadOnly:
		why = i18n.RefusedPathReadOnly
	case classify.TextNotFound:
		why = i18n.RefusedPathMissing
	case classify.TextAccessDenied:
		why = i18n.RefusedPathDenied
		values["command"] = accessCommand(runtime.GOOS, failed.Path)
	default:
		return nil // a cause of a network, which storage does not have
	}
	return why.Refuse(cause.Code, values).WithCause(err)
}

// accessCommand is the command that shows who may use path, quoted so that it
// can be pasted: a path may hold spaces and characters that a shell acts on. On
// Windows a path cannot hold the quote itself.
func accessCommand(goos, path string) string {
	if goos == "windows" {
		return `icacls "` + path + `"`
	}
	return "ls -ld '" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
