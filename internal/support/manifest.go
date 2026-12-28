// SPDX-License-Identifier: BUSL-1.1

package support

import (
	"errors"
	"fmt"
	"io"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// backupManifestName is the first member of every backup.
const backupManifestName = "backup.json"

const maxBackupManifestBytes = 4 << 10

// ErrLaterBackup reports a backup that a later version of NIAC made.
var ErrLaterBackup = errors.New("a later version of NIAC made this backup: restore it with that version")

// backupFormat numbers the layout of a backup and the files in it. It goes up when the
// number of a device profile does, so that a restore refuses as a whole what this version
// could not use. The manifest holds nothing else: two backups of an unchanged library are
// the same.
func backupFormat() fileformat.Format { return storedfile.Format(1) }

// checkBackupManifest reads the first member of an archive.
func checkBackupManifest(first supportbundle.Entry) error {
	if first.Name != backupManifestName {
		return fmt.Errorf("%w: it does not begin with %s: a version from before backups had a number made it, "+
			"or it is no NIAC backup", supportbundle.ErrArchive, backupManifestName)
	}
	data, err := io.ReadAll(io.LimitReader(first.Body, maxBackupManifestBytes))
	if err != nil {
		return err
	}
	err = backupFormat().Decode(data, &struct{}{})
	if storedfile.Later(err) {
		return ErrLaterBackup
	}
	if err != nil {
		return fmt.Errorf("%w: %s %w", supportbundle.ErrArchive, backupManifestName, err)
	}
	return nil
}
