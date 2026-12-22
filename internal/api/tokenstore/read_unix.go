//go:build !windows

package tokenstore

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
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%w: %q has mode %o", ErrTokenFileWorldReadable, path, info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read token file %q: %w", path, err)
	}
	return raw, nil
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
