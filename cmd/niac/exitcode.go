package main

import (
	"errors"
	"os"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
)

// errReported is the error of a command that has already told the operator
// what happened. It carries an exit code; nothing prints it.
var errReported = errors.New("already reported")

// exitNeedsOperator is how the daemon ends when starting again would fail the
// same way until someone acts (EX_CONFIG in sysexits.h). niac.service names it
// in RestartPreventExitStatus.
const exitNeedsOperator = 78

// launchdLabel is the label in com.niac.plist. launchd puts it in XPC_SERVICE_NAME.
const launchdLabel = "com.niac"

// needsOperatorStatus is exitNeedsOperator, but 0 for the job in
// com.niac.plist: launchd has no such list, and starts the daemon again after
// every other status.
func needsOperatorStatus(launchdJob string) int {
	if launchdJob == launchdLabel {
		return 0
	}
	return exitNeedsOperator
}

// needsOperator tags the refusal of a start that only a person can put right.
func needsOperator(err error) error {
	return withExitCode(needsOperatorStatus(os.Getenv("XPC_SERVICE_NAME")), err)
}

// startRefusal tags the error of a start when only a person can put it right.
func startRefusal(err error) error {
	if errors.Is(err, daemon.ErrOperatorCertPair) || errors.Is(err, daemon.ErrStoragePath) ||
		errors.Is(err, daemon.ErrStateRefused) {
		return needsOperator(err)
	}
	return err
}

// codedError carries a specific process exit code out to the single exit point.
//
// Most commands only need to distinguish success from failure, and a plain
// error is enough. `status` does not: it reports "running" (0), "not running"
// (1) and "could not tell" (2), and scripts branch on the difference. Returning
// a bare error would collapse the last two.
type codedError struct {
	code int
	err  error
}

func (e codedError) Error() string { return e.err.Error() }

func (e codedError) Unwrap() error { return e.err }

// withExitCode tags err with the process exit code it should produce. A nil err
// stays nil, so callers can wrap unconditionally on a path that may have
// succeeded.
func withExitCode(code int, err error) error {
	if err == nil {
		return nil
	}

	return codedError{code: code, err: err}
}
