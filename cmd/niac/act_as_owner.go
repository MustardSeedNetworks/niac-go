// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/daemon"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

// actAsOwner makes a command that root runs continue as the account dirs belong
// to, for good: that account can put a link where NIAC's files are, and the
// command would follow it as root. The administrator's own files have to be open
// by now. Any other caller keeps the rights it has.
func actAsOwner(dirs ...string) error {
	if os.Geteuid() != 0 {
		return nil
	}

	if err := runas.OwnerOf(dirs...); err != nil {
		return err
	}
	for _, dir := range dirs {
		if err := checkNoPipe(dir); err != nil {
			return err
		}
	}

	return nil
}

// checkNoPipe refuses anything but a directory at dir, which may not exist yet.
// Opening a pipe there would wait for its other end.
func checkNoPipe(dir string) error {
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}

	return nil
}

// A command that changes the data directory calls, in this order, checkForChange,
// actAsOwner and holdForChange. It opens the administrator's own files before
// actAsOwner, and creates nothing in the data directory before it.

// checkForChange refuses while NIAC runs, and while an update has to be finished:
// undoing that would undo the change as well. It only reads. The update's record
// is root's, so it cannot wait until after actAsOwner.
func checkForChange(dataDir string) error {
	if err := checkNoPipe(dataDir); err != nil {
		return err
	}
	info, held, err := instance.Probe(dataDir)
	if err != nil {
		return fmt.Errorf("check for a running instance: %w", err)
	}
	if held {
		return &instance.HeldError{Dir: dataDir, PID: info.PID, Port: info.Port}
	}

	return checkUpdateFinished(dataDir)
}

// holdForChange keeps updates and NIAC itself away from dataDir until release is
// called.
func holdForChange(dataDir string) (func(), error) {
	releaseData, err := update.HoldData(updatepolicy.Product(), dataDir)
	if err != nil {
		return nil, err
	}
	lock, err := instance.Acquire(dataDir)
	if err != nil {
		releaseData()
		return nil, err
	}

	return func() { _ = lock.Release(); releaseData() }, nil
}

// isServicePath reports whether path is in NIAC's data directory, as it is
// spelled or once the links in its directory are followed. The account that owns
// the data decides what such a path leads to.
func isServicePath(path string) (bool, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	for _, dataDir := range []string{daemon.DefaultDataDir(), adminDataDir()} {
		if withinDir(absolute, dataDir) {
			return true, nil
		}
	}
	_, inside, err := dataDirOf(filepath.Dir(absolute))

	return inside, err
}

// operatorFile is an archive the administrator asked for, opened with their
// rights and written after the process has given them up.
type operatorFile struct {
	*os.File
}

// createOperatorFile creates path, which must not exist, so that only the
// operator and the system's administrators can open it.
func createOperatorFile(path string) (operatorFile, error) {
	file, err := securedir.CreateFile(path, installedServiceDirs().all())
	if err != nil {
		return operatorFile{}, fmt.Errorf("create %s: %w", path, err)
	}

	return operatorFile{File: file}, nil
}

// finish closes the file. After a failure it leaves none behind, or an empty one
// where the data's owner may not remove it: nobody must take a truncated archive
// for a complete one.
func (f operatorFile) finish(err error) error {
	if err == nil {
		if err = f.Close(); err == nil {
			return nil
		}
	}
	cut := f.Truncate(0)
	_ = f.Close()
	if os.Remove(f.Name()) == nil {
		return err
	}

	return errors.Join(fmt.Errorf("%w (delete the unfinished %s)", err, f.Name()), cut)
}

// openLogInData opens a log in the data directory. The account that owns the data
// may have put a pipe there.
func openLogInData(path string) (*os.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", path)
	}

	return os.Open(path) // #nosec G304 -- the operator's own --log path
}

// openNamedLog opens the log the administrator named for a support bundle. One
// in the data directory is opened later, with the rights of the data's owner.
func openNamedLog(path string) (*os.File, bool, error) {
	if path == "" {
		return nil, false, nil
	}
	inside, err := isServicePath(path)
	if err != nil || inside {
		return nil, inside, err
	}
	file, err := os.Open(path) // #nosec G304 -- the operator's own --log path
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}

	return file, false, err
}
