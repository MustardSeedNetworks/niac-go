//go:build !windows

package tokenfile

import (
	"fmt"
	"os"
	"syscall"
)

// readTokenFile refuses a file with any group or other permission bit, then
// reads it. The 0o077 mask tolerates the owner-execute bit (0o100), which
// would be unusual but harmless on a regular file.
func readTokenFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat token file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("token file %q is not a regular file", path)
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%w: %q has mode %o", ErrWorldReadable, path, info.Mode().Perm())
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open token file %q: %w", path, err)
	}
	defer func() { _ = file.Close() }()

	return readAll(file, path)
}

// ownLikeDirectory gives a new token file the owner of its directory: in the
// data directory that is the account the service runs as.
func ownLikeDirectory(dir *os.Root, name string) error {
	info, err := dir.Stat(".")
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) == os.Geteuid() {
		return nil
	}

	return dir.Lchown(name, int(stat.Uid), int(stat.Gid))
}

// keepAccess gives scratch the owner and mode of name, which it replaces.
func keepAccess(dir *os.Root, name, scratch string) error {
	info, err := dir.Lstat(name)
	if err != nil {
		return err
	}
	made, err := dir.Lstat(scratch)
	if err != nil {
		return err
	}
	want, wanted := info.Sys().(*syscall.Stat_t)
	has, known := made.Sys().(*syscall.Stat_t)
	if wanted && known && (want.Uid != has.Uid || want.Gid != has.Gid) {
		if err = dir.Lchown(scratch, int(want.Uid), int(want.Gid)); err != nil {
			return err
		}
	}

	return dir.Chmod(scratch, info.Mode().Perm())
}

// syncDirectory makes a rename in dir survive a power cut.
func syncDirectory(dir *os.Root) error {
	handle, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = handle.Close() }()

	return handle.Sync()
}

func renameOver(dir *os.Root, from, to string) error { return dir.Rename(from, to) }
