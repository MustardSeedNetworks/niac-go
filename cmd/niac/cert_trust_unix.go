//go:build unix

package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// writableByOthers is any group or world write bit.
const writableByOthers = 0o022

// serviceAccount is the account the Linux package creates and runs the daemon
// as (deploy/nfpm/preinstall.sh, deploy/systemd/niac.service).
const serviceAccount = "niac"

// certTrust says whose files count as a daemon's certificate. A certificate
// and every directory above it must be owned by one of owners, and nobody else
// may be able to write to them, so whoever could have placed or replaced the
// file is someone the caller already trusts. The only links on the way that
// are followed are root's.
//
// roots' securedir makes the same judgement but trusts only root and the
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

// maxLinkHops bounds how many root-owned links read follows.
const maxLinkHops = 40

// read returns the certificate at path if this trust accepts it. A path that
// does not exist is fs.ErrNotExist; anything else that stops it being accepted,
// including this user being unable to reach it, is an error naming why.
//
// Every component is examined without following it, from / down: each
// directory must pass judge, and a link is followed only when root owns it
// (the macOS /var and /tmp links), in which case the walk starts again on the
// target. A link anyone else made is refused rather than followed. The file is
// then opened without following a link, judged through that open descriptor
// and read from it, so the bytes returned are the bytes judged. Nothing on the
// path can change in between: every directory on it was just shown to be
// writable only by trusted owners.
func (t certTrust) read(path string) ([]byte, error) {
	for range maxLinkHops {
		pem, next, err := t.readOnce(path)
		if err != nil || next == "" {
			return pem, err
		}
		path = next
	}

	return nil, fmt.Errorf("too many links in %s", path)
}

// readOnce walks path. It returns the certificate, or the path to walk
// instead when it meets a root-owned link.
func (t certTrust) readOnce(path string) ([]byte, string, error) {
	if !filepath.IsAbs(path) {
		return nil, "", fmt.Errorf("%s is not an absolute path", path)
	}
	parts := strings.FieldsFunc(filepath.Clean(path), func(r rune) bool { return r == filepath.Separator })
	if len(parts) == 0 {
		return nil, "", fmt.Errorf("%s is not a file", path)
	}
	current := string(filepath.Separator)
	info, err := os.Lstat(current)
	if err == nil {
		err = t.judge(current, info, true)
	}
	if err != nil {
		return nil, "", err
	}

	for i, name := range parts {
		next := filepath.Join(current, name)
		if info, err = os.Lstat(next); err != nil {
			return nil, "", err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			restart, linkErr := followLink(current, name, info, parts[i+1:])
			return nil, restart, linkErr
		}
		if i == len(parts)-1 {
			pem, readErr := t.readFile(next)
			return pem, "", readErr
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("%s is not a directory", next)
		}
		// The directory holding the certificate gets the file's rule. Above it
		// a sticky world-writable directory such as /tmp is allowed: nobody can
		// remove or rename an entry there they do not own, and the next
		// directory down is checked for its owner.
		if err = t.judge(next, info, i < len(parts)-2); err != nil {
			return nil, "", err
		}
		current = next
	}

	return nil, "", fmt.Errorf("%s is not a file", path)
}

// followLink returns the path to walk instead of dir/name/rest..., where name
// is a link, or an error when someone other than root made the link.
func followLink(dir, name string, info fs.FileInfo, rest []string) (string, error) {
	path := filepath.Join(dir, name)
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return "", fmt.Errorf("%s is a link not owned by root; links are followed only "+
			"when root made them", path)
	}
	target, err := os.Readlink(path)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}

	return filepath.Join(append([]string{target}, rest...)...), nil
}

// readFile opens the certificate without following a link, judges it through
// the descriptor and returns what that descriptor reads.
func (t certTrust) readFile(path string) ([]byte, error) {
	// O_NONBLOCK keeps a planted FIFO from blocking the open before the type
	// check can refuse it; it does not affect reading a regular file.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if err = t.judge(path, info, false); err != nil {
		return nil, err
	}
	pem, err := io.ReadAll(io.LimitReader(file, maxCertBytes+1))
	if err != nil {
		return nil, err
	}
	if len(pem) > maxCertBytes {
		return nil, fmt.Errorf("%s is larger than a certificate", path)
	}

	return pem, nil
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

// vouchesFor reports whether certTrust may overrule securedir's refusal of
// path: securedir does not know the packaged service account, so a file in
// that account's directory, on a host where the account exists, is judged by
// certTrust alone.
func (t certTrust) vouchesFor(path string) bool {
	return t.hasService && withinDir(path, t.serviceRoot)
}

// readerTrust adds the packaged service account to trust when dataDir is that
// account's state directory, for a root verb that only reads it, such as the
// setup-complete check. It must not reach anything that writes there: a file
// root created would be one the daemon cannot read.
func readerTrust(dataDir string, trust securedir.Options) securedir.Options {
	return localCertTrust().reader(dataDir, trust)
}

func (t certTrust) reader(dataDir string, trust securedir.Options) securedir.Options {
	if t.hasService && withinDir(filepath.Clean(dataDir), t.serviceRoot) {
		trust.ExtraTrustedUIDs = append(slices.Clone(trust.ExtraTrustedUIDs), t.serviceUID)
	}
	return trust
}
