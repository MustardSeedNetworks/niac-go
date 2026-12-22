//go:build windows

package tokenfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"golang.org/x/sys/windows"
)

// readTokenFile opens the file through securedir, which refuses it unless it
// and every directory above it belong to SYSTEM or Administrators, no one else
// can write, delete or re-ACL it, and nothing on the path is a link. That is
// the Windows form of the Unix mode check, which has nothing to read here.
//
// securedir judges who can change the file, not who can read it. The token file
// belongs in a directory whose ACL admits only SYSTEM and Administrators (the
// installer's %ProgramData%\NiAC), which is what keeps other accounts from
// reading it.
func readTokenFile(path string) ([]byte, error) {
	return readPrivateFile(path, securedir.Options{})
}

// readPrivateFile is readTokenFile with the trusted principals chosen by the
// caller. The service trusts SYSTEM and Administrators only; tests add the
// account that owns their temporary files.
func readPrivateFile(path string, opts securedir.Options) ([]byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve token file %q: %w", path, err)
	}
	dir, err := securedir.Canonical(filepath.Dir(abs), opts)
	if err != nil {
		return nil, fmt.Errorf("token file %q: %w", path, err)
	}
	file, err := securedir.OpenFile(filepath.Join(dir, filepath.Base(abs)), os.O_RDONLY, opts)
	if err != nil {
		return nil, fmt.Errorf("token file %q is not private to SYSTEM and Administrators: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	return readAll(file, path)
}

// ownLikeDirectory has nothing to do: the file inherits the access list of its
// directory.
func ownLikeDirectory(*os.Root, string) error { return nil }

// keepAccess gives scratch the access list of name, which it replaces: the
// operator may have set one narrower than the directory's.
func keepAccess(dir *os.Root, name, scratch string) error {
	from, to := filepath.Join(dir.Name(), name), filepath.Join(dir.Name(), scratch)
	held, err := windows.GetNamedSecurityInfo(from, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read the access list of %s: %w", from, err)
	}
	control, _, err := held.Control()
	if err != nil {
		return fmt.Errorf("read the access list of %s: %w", from, err)
	}
	dacl, _, err := held.DACL()
	if err != nil {
		return fmt.Errorf("read the access list of %s: %w", from, err)
	}
	var parts windows.SECURITY_INFORMATION = windows.DACL_SECURITY_INFORMATION
	if control&windows.SE_DACL_PROTECTED != 0 {
		parts |= windows.PROTECTED_DACL_SECURITY_INFORMATION
	} else {
		parts |= windows.UNPROTECTED_DACL_SECURITY_INFORMATION
	}
	if err = windows.SetNamedSecurityInfo(to, windows.SE_FILE_OBJECT, parts, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("set the access list of %s: %w", to, err)
	}

	return nil
}

// syncDirectory has nothing to do: NTFS journals a rename itself.
func syncDirectory(*os.Root) error { return nil }

// renameOver renames from to to, which the daemon may be reading: Windows
// refuses that until it has closed the file, a moment later.
func renameOver(dir *os.Root, from, to string) error {
	const (
		attempts = 100
		pause    = 20 * time.Millisecond
	)
	var err error
	for range attempts {
		err = dir.Rename(from, to)
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(pause)
	}

	return err
}
