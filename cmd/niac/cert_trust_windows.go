//go:build windows

package main

import (
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
	"golang.org/x/sys/windows"
)

// certTrust says whose files count as a daemon's certificate. securedir judges
// the file and every directory above it: owned by SYSTEM, Administrators,
// TrustedInstaller or this user, nobody else able to write, delete or re-ACL
// it, and no link anywhere on the path. The Windows service runs as
// LocalSystem, so its certificate directory is already inside that set.
type certTrust struct{ opts securedir.Options }

func localCertTrust() certTrust {
	var trust certTrust
	if tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		trust.opts.ExtraTrustedSIDs = []string{tokenUser.User.Sid.String()}
	}

	return trust
}

// check reports whether path is a certificate this trust accepts. A path that
// does not exist is fs.ErrNotExist; anything else that stops it being accepted
// is an error naming why.
func (t certTrust) check(path string) error {
	// securedir reports a missing path as an NT status, which is not
	// fs.ErrNotExist, so absence is established first.
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	dir, err := securedir.Canonical(filepath.Dir(path), t.opts)
	if err != nil {
		return err
	}
	file, err := securedir.OpenFile(filepath.Join(dir, filepath.Base(path)), os.O_RDONLY, t.opts)
	if err != nil {
		return err
	}

	return file.Close()
}
