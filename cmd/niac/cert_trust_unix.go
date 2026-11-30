//go:build unix

package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// writableByOthers is any group or world write bit.
const writableByOthers = 0o022

// serviceAccount is the account the Linux package creates and runs the daemon
// as (deploy/nfpm/preinstall.sh, deploy/systemd/niac.service).
const serviceAccount = "niac"

// certTrust says whose files count as a daemon's certificate. A certificate
// and every directory above it must be owned by one of owners, and nobody else
// may be able to write to them, so whoever could have placed or replaced the
// file is someone the caller already trusts.
//
// foundation's securedir makes the same judgement but trusts only root and the
// effective user on unix, while the packaged Linux daemon runs as its own
// account and owns /var/lib/niac: under securedir `sudo niac install-ca` would
// refuse the very certificate it exists to install.
type certTrust struct {
	// owners are always trusted: root and the effective user.
	owners []int
	// serviceUID also owns files under serviceRoot, the packaged service's
	// state directory, and nowhere else. hasService is false when the account
	// does not exist on this host.
	serviceUID  int
	hasService  bool
	serviceRoot string
}

func localCertTrust() certTrust {
	trust := certTrust{owners: []int{0, os.Geteuid()}, serviceRoot: packagedDataDir}
	if account, err := user.Lookup(serviceAccount); err == nil {
		if uid, parseErr := strconv.Atoi(account.Uid); parseErr == nil {
			trust.serviceUID, trust.hasService = uid, true
		}
	}

	return trust
}

// check reports whether path is a certificate this trust accepts. A path that
// does not exist is fs.ErrNotExist; anything else that stops it being accepted,
// including this user being unable to reach it, is an error naming why.
func (t certTrust) check(path string) error {
	// Links are resolved first so the judgement is about where the file really
	// is. A link an untrusted user planted points somewhere they control, and
	// that location fails the ownership walk below.
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(resolved, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", resolved)
	}
	if err = t.judge(resolved, info, false); err != nil {
		return err
	}

	// The directory holding the certificate gets the file's rule. Above it a
	// sticky world-writable directory such as /tmp is allowed: nobody can
	// remove or rename an entry there they do not own, and the next directory
	// down is checked for its owner.
	ancestor := false
	for dir := filepath.Dir(resolved); ; dir = filepath.Dir(dir) {
		dirInfo, statErr := os.Lstat(dir)
		if statErr != nil {
			return statErr
		}
		if err = t.judge(dir, dirInfo, ancestor); err != nil {
			return err
		}
		if parent := filepath.Dir(dir); parent == dir {
			return nil
		}
		ancestor = true
	}
}

func (t certTrust) judge(path string, info fs.FileInfo, allowSticky bool) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("cannot read the owner of %s", path)
	}
	if !t.trusts(int(stat.Uid), path) {
		return fmt.Errorf("%s is owned by uid %d, not root, this user or the %s service account",
			path, stat.Uid, serviceAccount)
	}
	mode := info.Mode()
	if mode.Perm()&writableByOthers != 0 && (!allowSticky || mode&fs.ModeSticky == 0) {
		return fmt.Errorf("%s is writable by group or others (mode %04o); remove that with chmod go-w",
			path, mode.Perm())
	}

	return nil
}

func (t certTrust) trusts(uid int, path string) bool {
	if slices.Contains(t.owners, uid) {
		return true
	}

	return t.hasService && uid == t.serviceUID && withinDir(path, t.serviceRoot)
}

func withinDir(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}
