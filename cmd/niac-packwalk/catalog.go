package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

var errRecordingNotFound = errors.New("no catalog recording has the digest")

// locate finds the recording each source names by digest under walks, and
// returns its path relative to walks keyed by that digest. A file too large
// to be a recording the tool would read is not hashed.
func locate(walks *os.Root, sources []packSource) (map[string]string, error) {
	wanted := map[string]bool{}
	for _, source := range sources {
		wanted[source.recording] = true
	}
	located := map[string]string{}
	err := fs.WalkDir(walks.FS(), ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || !entry.Type().IsRegular() || len(located) == len(wanted) {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil || info.Size() > maxRecordingBytes {
			return err
		}
		digest, err := fileDigest(walks, name)
		if err != nil {
			return err
		}
		if wanted[digest] {
			located[digest] = name
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("search catalog: %w", err)
	}
	var missing []string
	for digest := range wanted {
		if _, ok := located[digest]; !ok {
			missing = append(missing, digest)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("%w: %s", errRecordingNotFound, strings.Join(missing, ", "))
	}
	return located, nil
}

func fileDigest(walks *os.Root, name string) (string, error) {
	file, err := walks.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, copyErr := io.Copy(hash, file); copyErr != nil {
		return "", copyErr
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
