package main

import (
	"errors"
	"fmt"
	"net/netip"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// Single-instance guard.
//
// Nothing stopped two NIAC runtimes from starting side by side. The port is no
// guard: the API listener walks +1..+9 when its port is busy (#69), so a
// second start binds a neighbour and then opens the same SQLite database, the
// same library and the same recovery record underneath the first. `--once`
// reached that state by default, because it defaults `--storage` to the very
// file the daemon writes.
//
// The lock is keyed on the data directory rather than the port or the database
// path, because the data is what must not be shared, and because a key both
// processes derive the same way cannot disagree.

// acquireInstanceLock takes the single-instance lock on NIAC's data directory.
// It returns a *instance.HeldError naming the holder's pid and port when
// another runtime already has it.
//
// Data that an update left half replaced is refused first. Entries can be
// missing from it, which a start would read as a new install.
func acquireInstanceLock() (*instance.Lock, error) {
	return lockData(daemon.DefaultDataDir(), checkWholeData)
}

// lockData takes the instance lock on dataDir if check accepts it. It looks
// before, so that a refusal leaves nothing there, and again under the lock,
// since an update can begin in between.
func lockData(dataDir string, check func(string) error) (*instance.Lock, error) {
	if err := check(dataDir); err != nil {
		return nil, err
	}
	lock, err := instance.Acquire(dataDir)
	if err != nil {
		return nil, err
	}
	if err = check(dataDir); err != nil {
		return nil, errors.Join(err, lock.Release())
	}
	return lock, nil
}

// releaseInstance gives the lock back at the end of a run that ended with err.
// After daemon.ErrStillStopping this process may still write to the data
// directory, so it keeps the lock and only its end gives it back.
func releaseInstance(lock *instance.Lock, err error) {
	if !errors.Is(err, daemon.ErrStillStopping) {
		_ = lock.Release()
		return
	}
	go func() {
		// A lock that nothing refers to is closed by the garbage collector.
		defer runtime.KeepAlive(lock)
		select {}
	}()
}

func checkWholeData(dataDir string) error {
	return update.CheckState(updatepolicy.Product(), dataDir)
}

var errUpdateUnfinished = errors.New("an update has not finished: if none is running, run " +
	cliclient.AdminCommand(runtime.GOOS, "update") + " to finish it, then try again")

func checkUpdateFinished(dataDir string) error {
	if err := checkWholeData(dataDir); err != nil {
		return err
	}
	trust, err := dataDirTrust(dataDir)
	if err != nil {
		return err
	}
	if update.Unfinished(updatepolicy.Product(), dataDir, trust) {
		return errUpdateUnfinished
	}
	return nil
}

// onceInstanceLock is the lock for a one-shot run. It refuses while an update is
// unfinished, since undoing that would undo what the run saved, and reports a
// running daemon as a config refusal (exit 2) rather than a runtime failure: a
// script that cannot tell "I will not do that" from "it crashed" retries the
// unretryable. The refusal names the command that does work against a live
// daemon.
func onceInstanceLock() (*instance.Lock, error) {
	lock, err := lockData(daemon.DefaultDataDir(), checkUpdateFinished)
	if err == nil {
		return lock, nil
	}

	if _, held := errors.AsType[*instance.HeldError](err); held {
		return nil, withExitCode(onceExitConfig,
			fmt.Errorf("%w: a daemon is running, use `niac simulation start` to run against it", err))
	}
	return nil, withExitCode(onceExitRuntime, err)
}

// publishBoundAddr records where the listener settled in the lock file, and the
// certificate it serves there, so the next start names where the holder actually
// answers rather than where it was asked to, and an update asks the new release
// there. A record that cannot be
// written is not worth failing a started daemon over: the lock itself is held
// either way.
func publishBoundAddr(lock *instance.Lock, d *daemon.Daemon) {
	addr, err := netip.ParseAddrPort(d.BoundAddr())
	if err == nil {
		err = lock.Publish(addr, d.CertificateFingerprint())
	}
	if err != nil {
		logging.Warningf("could not record the listen address in the instance lock: %v", err)
	}
}
