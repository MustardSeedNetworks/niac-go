//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"golang.org/x/sys/windows"
)

// certTrust says whose files count as a daemon's certificate. securedir judges
// the file and every directory above it: owned by SYSTEM, Administrators,
// TrustedInstaller or this user, nobody else able to write, delete or re-ACL
// it, and no link anywhere on the path. The Windows service runs as
// LocalSystem, so its certificate directory is already inside that set.
type certTrust struct{ opts securedir.Options }

// readerTrust is trust unchanged: the Windows service runs as LocalSystem,
// which securedir already trusts.
func readerTrust(_ string, trust securedir.Options) securedir.Options { return trust }

func localCertTrust() certTrust {
	var trust certTrust
	if tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		trust.opts.ExtraTrustedSIDs = []string{tokenUser.User.Sid.String()}
	}

	return trust
}

// read returns the certificate at path if this trust accepts it, read through
// the handle securedir judged, so the bytes returned are the bytes judged. A
// path that does not exist is fs.ErrNotExist; anything else that stops it
// being accepted is an error naming why.
func (t certTrust) read(path string) ([]byte, error) {
	// securedir reports a missing path as an NT status, which is not
	// fs.ErrNotExist, so absence is established first.
	if _, err := os.Lstat(path); err != nil {
		return nil, err
	}
	dir, err := securedir.Canonical(filepath.Dir(path), t.opts)
	if err != nil {
		return nil, err
	}
	file, err := securedir.OpenFile(filepath.Join(dir, filepath.Base(path)), os.O_RDONLY, t.opts)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	pem, err := io.ReadAll(io.LimitReader(file, maxCertBytes+1))
	if err != nil {
		return nil, err
	}
	if len(pem) > maxCertBytes {
		return nil, fmt.Errorf("%s is larger than a certificate", path)
	}

	return pem, nil
}

// vouchesFor is always false: certTrust here is securedir's own judgement, so
// it has nothing to add to a securedir refusal.
func (certTrust) vouchesFor(string) bool { return false }
