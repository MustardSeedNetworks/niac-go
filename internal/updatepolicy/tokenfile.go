// SPDX-License-Identifier: BUSL-1.1

package updatepolicy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
	"github.com/MustardSeedNetworks/roots/pkg/runas"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
)

// The API token file is configured on the daemon, which the update verb is not:
// on Linux it runs in a unit of its own. The daemon therefore records where the
// file is, and the verb puts the current one back after it restores an older
// data directory, so a token removed since the update stays removed.

// recordName is the record in the data directory.
const recordName = "api-token-file.json"

const (
	tokenRecordMode = 0o600
	tokenDirMode    = 0o700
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

// ErrTokensDropped reports API tokens that could not be kept. The host went back
// to the older release without them.
var ErrTokensDropped = errors.New("not every API token was kept")

// noTokens is a token file every release loads and that accepts no token. An
// empty or missing one would stop the daemon at start.
const noTokens = `{"tokens":[]}` + "\n"

// KeepTokenFile is the update's AfterRestore: it puts the API token file of
// current, the data directory a rollback replaces, into prepared, the older one
// that is about to go live. When current has none, an older one in prepared
// goes.
//
// Every attempt gets a fresh prepared, one after a cut too. If that one has a copy
// to read, it runs a second time on the same prepared, with the live data directory
// as current. That run, again, only takes tokens away: a live file that still has
// one the copy does not have does not bring it back.
//
// A token file it cannot carry over does not stop the way back, and the older
// one never stands in for it: that may hold a token removed since. It is
// emptied and ErrTokensDropped returned. Any other error means it could not be.
//
// The service account can make a link in either directory, and this runs as root,
// so none that leads out of them is followed.
func KeepTokenFile(ctx context.Context, current, prepared string, again bool) error {
	to, err := os.OpenRoot(prepared)
	if err != nil {
		return fmt.Errorf("open the older data directory: %w", err)
	}
	defer func() { _ = to.Close() }()
	if current == "" {
		return dropTokens(ctx, to, errors.New("the newer data directory could not be copied"))
	}
	from, err := os.OpenRoot(current)
	if err != nil {
		return fmt.Errorf("open the newer data directory: %w", err)
	}
	defer func() { _ = from.Close() }()

	name, err := recordedName(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return dropTokens(ctx, to, err)
	}
	if staysCurrent(to, name) {
		return nil
	}
	lost, err := keepFile(from, to, name, again)
	if err != nil {
		return emptyTokenFile(ctx, to, name, err)
	}
	if len(lost) > 0 {
		return reportDropped(ctx, fmt.Errorf(
			"%w: entries NIAC cannot use, and tokens made before a rollback that was cut short had finished, "+
				"are not carried over, so these do not work: %s", ErrTokensDropped, strings.Join(lost, ", ")))
	}

	return nil
}

// ForwardTokens is the update's BeforeForward: a rollback failed after the older
// release was up on older, and the newer state in prepared goes live again. The
// older release started with the tokens prepared has (KeepTokenFile), so one it
// no longer has was removed meanwhile, and it must not come back. Neither must a
// higher scope.
func ForwardTokens(ctx context.Context, older, prepared string) error {
	to, err := os.OpenRoot(prepared)
	if err != nil {
		return fmt.Errorf("open the newer data directory: %w", err)
	}
	defer func() { _ = to.Close() }()
	name, err := recordedName(to)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		// The older release reads the same file, and recorded it at its start.
		var olderErr error
		if name, olderErr = recordedNameIn(older); olderErr != nil {
			return reportUnknown(ctx, errors.Join(err, olderErr))
		}
	}
	made, err := limitTokens(older, to, name)
	if err != nil {
		return emptyTokenFile(ctx, to, name, err)
	}
	if len(made) > 0 {
		return reportDropped(ctx, fmt.Errorf(
			"%w: entries NIAC cannot use, and tokens made while the older release was up, are not carried over, "+
				"so these do not work: %s",
			ErrTokensDropped, strings.Join(made, ", ")))
	}

	return nil
}

// limitTokens takes from the token file name in to what the one in older does
// not have, and returns the names of the tokens only older has. A file in older
// that is gone or does not load is an error: every token was removed with it, so
// the caller empties the one in to.
func limitTokens(older string, to *os.Root, name string) ([]string, error) {
	newer, err := readCapped(to, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	from, err := os.OpenRoot(older)
	if err != nil {
		return nil, fmt.Errorf("open the older data directory: %w", err)
	}
	defer func() { _ = from.Close() }()
	allowed, err := readCapped(from, name)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(newer, allowed) {
		return nil, nil
	}
	data, made, err := tokenfile.Narrow(newer, allowed)
	if err != nil {
		return nil, err
	}

	// In place, as in keepFile: nothing reads this directory yet.
	return made, to.WriteFile(name, data, tokenRecordMode)
}

// recordedName is the token file the daemon last recorded in root.
func recordedName(root *os.Root) (string, error) {
	data, err := readCapped(root, recordName)
	if err != nil {
		return "", fmt.Errorf("read the API token file record: %w", err)
	}

	return parseRecord(data)
}

func parseRecord(data []byte) (string, error) {
	var record tokenRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return "", fmt.Errorf("parse the API token file record: %w", err)
	}
	if record.Path == "" {
		return "", errors.New("the API token file record names no file")
	}

	path := filepath.Clean(filepath.FromSlash(record.Path))
	if !filepath.IsLocal(path) {
		return "", fmt.Errorf("the API token file record names %q, which is not in the data directory", record.Path)
	}

	return path, nil
}

func recordedNameIn(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()

	return recordedName(root)
}

// dropTokens empties the token file the older state itself records.
func dropTokens(ctx context.Context, to *os.Root, cause error) error {
	name, err := recordedName(to)
	if errors.Is(err, fs.ErrNotExist) {
		// The older release records none: it has no token file here, or it is
		// from before the record and only the operator knows which file it is.
		return reportUnknown(ctx, cause)
	}
	if err != nil {
		return reportUnknown(ctx, errors.Join(cause, err))
	}
	if staysCurrent(to, name) {
		return nil
	}

	return emptyTokenFile(ctx, to, name, cause)
}

// staysCurrent reports a token file in a directory that the update keeps as it is. The
// older state has none of it, so nothing older goes live.
func staysCurrent(to *os.Root, name string) bool {
	top, _, _ := strings.Cut(name, string(filepath.Separator))
	if !slices.Contains(keepOnRollback(), top) {
		return false
	}
	_, err := to.Lstat(top)

	return errors.Is(err, fs.ErrNotExist)
}

// emptyTokenFile leaves name without a token, by removing it if it cannot be
// written, on a full disk say. A daemon that is set to read it then does not
// start, which is better than one that accepts a removed token.
func emptyTokenFile(ctx context.Context, to *os.Root, name string, cause error) error {
	if _, err := to.Stat(name); err == nil {
		if err = to.WriteFile(name, []byte(noTokens), tokenRecordMode); err != nil {
			if removeErr := to.Remove(name); removeErr != nil {
				return fmt.Errorf("empty the API token file: %w", errors.Join(err, removeErr, cause))
			}

			return reportDropped(ctx, fmt.Errorf(
				"%w: %w: %s could not be written and was removed. NIAC does not start until you make it again "+
					"with `niac token create`",
				ErrTokensDropped, errors.Join(cause, err), name))
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return dropLink(ctx, to, name, errors.Join(err, cause))
	}

	return reportDropped(ctx, fmt.Errorf(
		"%w: %w. None works until you add tokens to %s again", ErrTokensDropped, cause, name))
}

// dropLink puts a token file without tokens at name, on whose path a link leads out
// of the directory. It does not follow the link, and leaving it could bring a removed
// token back: it may lead to an older file in the data directory by its full path.
func dropLink(ctx context.Context, to *os.Root, name string, cause error) error {
	link := linkOnPath(to, name)
	if link == "" {
		return fmt.Errorf("empty the API token file: %w", cause)
	}
	if err := to.Remove(link); err != nil {
		return fmt.Errorf("empty the API token file: %w", errors.Join(err, cause))
	}
	if err := makeEmpty(to, name, filepath.Dir(link)); err != nil {
		_ = to.Remove(name) // it may be one the service cannot read

		return reportDropped(ctx, fmt.Errorf(
			"%w: %w: %s was a link out of the data directory and was removed, and %s could not be written. "+
				"NIAC does not start until you make it again with `niac token create`",
			ErrTokensDropped, err, link, name))
	}

	return reportDropped(ctx, fmt.Errorf(
		"%w: %s was a link out of the data directory, which an update does not follow. What it led to is as it was, "+
			"and %s is now a token file without tokens. Make the link again, or add tokens to this file",
		ErrTokensDropped, link, name))
}

// linkOnPath is the link nearest to name on its path, or "".
func linkOnPath(root *os.Root, name string) string {
	for path := name; path != "."; path = filepath.Dir(path) {
		// What is below a link that leads out cannot be looked at.
		if info, err := root.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return path
		}
	}

	return ""
}

// makeEmpty makes the token file name, without tokens, and the directories to it
// that are not there below parent. The service gets them, as it has the root.
func makeEmpty(to *os.Root, name, parent string) error {
	if err := to.MkdirAll(filepath.Dir(name), tokenDirMode); err != nil {
		return err
	}
	if err := to.WriteFile(name, []byte(noTokens), tokenRecordMode); err != nil {
		return err
	}
	for path := name; path != parent; path = filepath.Dir(path) {
		if err := copyOwner(to, ".", to, path); err != nil {
			return err
		}
	}

	return nil
}

// reportUnknown is for a token file that nothing names, so that only the operator
// can check it.
func reportUnknown(ctx context.Context, cause error) error {
	return reportDropped(ctx, fmt.Errorf(
		"%w: %w. If NIAC uses a token file, check it for tokens you removed during the update",
		ErrTokensDropped, cause))
}

func reportDropped(ctx context.Context, dropped error) error {
	slog.Default().ErrorContext(ctx, "not every API token was kept",
		"event", "update.token_file_not_kept", "error", dropped)

	return dropped
}

// keepFile makes name in to what it is in from. Again, it only narrows what the
// first run left in to, and returns the names of the tokens that leaves out.
// Entries NIAC cannot use are left out and named either way.
// Both roots refuse a path that leaves them, by a link too.
func keepFile(from, to *os.Root, name string, again bool) ([]string, error) {
	data, err := readCapped(from, name)
	removed := errors.Is(err, fs.ErrNotExist)
	if err != nil && !removed {
		return nil, err
	}
	prepared, err := readCapped(to, name)
	isNew := errors.Is(err, fs.ErrNotExist)
	switch {
	case err == nil && !removed && bytes.Equal(data, prepared):
		// Nothing changed, so the older release keeps the file it ran on, whatever
		// this one makes of it.
		return nil, nil
	case err != nil && !isNew && again:
		return nil, err
	case removed && isNew:
		return nil, nil
	case removed:
		// Without a file, a daemon that is set to read one would not start.
		data = []byte(noTokens)
	}
	if isNew {
		prepared = []byte(noTokens)
	}
	data, lost, err := carriedOver(data, prepared, again)
	if err != nil {
		return nil, err
	}
	if isNew {
		if err = makeParents(from, to, filepath.Dir(name)); err != nil {
			return nil, err
		}
	}
	// Written in place, so a file that is there keeps its owner and access
	// list. Half a file is never read: nothing uses this directory yet, and an
	// update that is cut short here starts over from whole copies.
	if err = to.WriteFile(name, data, tokenRecordMode); err != nil {
		return nil, err
	}
	if isNew {
		err = copyOwner(from, name, to, name)
	}

	return lost, err
}

// carriedOver is what the older release gets of the token file newer, and the names
// of the tokens left out. A daemon does not start on a file that does not load,
// and 0.160.0 and 0.161.0 refuse one for a single unusable entry.
func carriedOver(newer, prepared []byte, again bool) ([]byte, []string, error) {
	if again {
		return tokenfile.Narrow(prepared, newer)
	}
	file, err := tokenfile.ParseFile(newer)
	if err != nil || len(file.Unusable) == 0 {
		return newer, nil, err
	}
	lost := make([]string, len(file.Unusable))
	for i, entry := range file.Unusable {
		lost[i] = entry.String()
	}
	data, err := file.Encode()

	return data, lost, err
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

	return copyOwner(from, dir, to, dir)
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
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	// One byte more than the limit, so that a longer file is seen, not cut.
	data, err := io.ReadAll(io.LimitReader(file, maxTokenFile+1))
	if err == nil && len(data) > maxTokenFile {
		err = fmt.Errorf("%s is larger than %d bytes", name, maxTokenFile)
	}
	if err != nil {
		return nil, err
	}

	return data, nil
}

// RecordedTokenFile is the token file the daemon last recorded in dataDir, or
// "". Only a file directly in dataDir is returned: the service account can write
// there, and a caller running as root must not be led through a link of its
// making.
func RecordedTokenFile(dataDir string) string {
	data, err := runas.ReadFile(filepath.Join(dataDir, recordName), maxTokenFile)
	if err != nil {
		return ""
	}
	name, err := parseRecord(data)
	if err != nil || name != filepath.Base(name) {
		return ""
	}

	return filepath.Join(dataDir, name)
}
