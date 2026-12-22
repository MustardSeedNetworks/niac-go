// SPDX-License-Identifier: BUSL-1.1

package updatepolicy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
)

// The API token file is configured on the daemon, which the update verb is not:
// on Linux it runs in a unit of its own. The daemon therefore records where the
// file is, and the verb puts the current one back after it restores an older
// data directory, so a token removed since the update stays removed.

// recordName is the record in the data directory.
const recordName = "api-token-file.json"

const (
	tokenRecordMode = 0o600
	// maxTokenFile is far above any real token file. The verb runs as root and
	// the service account owns the directory it reads from.
	maxTokenFile = 1 << 20
)

type tokenRecord struct {
	// Path is relative to the data directory, with forward slashes.
	Path string `json:"path"`
}

// RecordTokenFile notes that the daemon reads its API tokens from tokenFile. A
// file outside dataDir, or none, is not noted: an update does not touch it.
func RecordTokenFile(dataDir, tokenFile string) error {
	root, err := os.OpenRoot(dataDir)
	if err != nil {
		return fmt.Errorf("open the data directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	path, inside := within(dataDir, tokenFile)
	if !inside {
		if err = root.Remove(recordName); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear the API token file record: %w", err)
		}
		return nil
	}
	data, err := json.Marshal(tokenRecord{Path: path})
	if err != nil {
		return fmt.Errorf("encode the API token file record: %w", err)
	}
	if err = atomicfile.WriteFileIn(root, recordName, append(data, '\n'), tokenRecordMode); err != nil {
		return fmt.Errorf("record the API token file: %w", err)
	}

	return nil
}

// within is file relative to dir, and whether it is inside it. Links in the
// directories are resolved, since either may be reached through one.
func within(dir, file string) (string, bool) {
	if file == "" {
		return "", false
	}
	resolve := func(path string) string {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			path = resolved
		}
		return path
	}
	rel, err := filepath.Rel(resolve(dir), filepath.Join(resolve(filepath.Dir(file)), filepath.Base(file)))
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", false
	}

	return filepath.ToSlash(rel), true
}

// KeepTokenFile is the update's AfterRestore: it puts the API token file of
// current, the data directory a rollback replaced, back into dataDir. When
// current has none, an older one in dataDir goes.
func KeepTokenFile(ctx context.Context, current, dataDir string) error {
	if current == "" {
		// The update could not copy the newer state, and going back matters more.
		slog.Default().WarnContext(ctx,
			"the current API tokens could not be kept: check the token file for removed ones",
			"event", "update.token_file_not_kept")
		return nil
	}
	from, err := os.OpenRoot(current)
	if err != nil {
		return fmt.Errorf("open the newer data directory: %w", err)
	}
	defer func() { _ = from.Close() }()

	data, err := readCapped(from, recordName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the API token file record: %w", err)
	}
	var record tokenRecord
	if err = json.Unmarshal(data, &record); err != nil {
		return fmt.Errorf("parse the API token file record: %w", err)
	}

	to, err := os.OpenRoot(dataDir)
	if err != nil {
		return fmt.Errorf("open the data directory: %w", err)
	}
	defer func() { _ = to.Close() }()
	if err = keepFile(from, to, filepath.FromSlash(record.Path)); err != nil {
		return fmt.Errorf("keep the current API token file: %w", err)
	}

	return nil
}

// keepFile makes name in to what it is in from. Both roots refuse a path that
// leaves them, by a link too.
func keepFile(from, to *os.Root, name string) error {
	data, err := readCapped(from, name)
	if errors.Is(err, fs.ErrNotExist) {
		if err = to.Remove(name); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if err != nil {
		return err
	}
	if err = makeParents(from, to, filepath.Dir(name)); err != nil {
		return err
	}
	// Written in place: a file that is there keeps its owner and access list.
	_, statErr := to.Stat(name)
	if err = to.WriteFile(name, data, tokenRecordMode); err != nil || statErr == nil {
		return err
	}

	return copyOwner(from, to, name)
}

func makeParents(from, to *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	if _, err := to.Stat(dir); err == nil {
		return nil
	}
	if err := makeParents(from, to, filepath.Dir(dir)); err != nil {
		return err
	}
	info, err := from.Stat(dir)
	if err != nil {
		return err
	}
	if err = to.Mkdir(dir, info.Mode().Perm()); err != nil {
		return err
	}

	return copyOwner(from, to, dir)
}

func readCapped(root *os.Root, name string) ([]byte, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxTokenFile {
		return nil, fmt.Errorf("%s is not a file of at most %d bytes", name, maxTokenFile)
	}

	return io.ReadAll(io.LimitReader(file, maxTokenFile))
}
