package support

import (
	"io"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
)

// BackupWithLimits and RestoreWithLimits let the hostile-archive tests reach
// the caps without writing gigabytes.
func BackupWithLimits(root string, w io.Writer, lim supportbundle.Limits) ([]string, error) {
	return backup(root, w, lim)
}

func RestoreWithLimits(r io.Reader, root string, lim supportbundle.Limits) ([]string, error) {
	return restore(r, root, lim)
}

// BackupFormat lets a test hold the number of a backup beside the profiles' one.
func BackupFormat() fileformat.Format { return backupFormat() }
