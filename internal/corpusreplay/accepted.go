package corpusreplay

import (
	"crypto/sha256"
	_ "embed"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// acceptedCSV lists the results that NIAC changed on purpose since the
// recordings qualified. The catalog's manifest is the record of that
// qualification and stays as it was, so the commit that changes a result
// accepts it here, with the reason.
//
//go:embed accepted.csv
var acceptedCSV string

// The names of the private legacy recordings hold addresses, so the public list
// names them by the hash of their path.
const (
	legacyPrefix = "legacy/"
	hashPrefix   = "sha256:"
)

// Columns of accepted.csv.
const (
	acceptedPath = iota
	acceptedColumn
	acceptedValue
	acceptedReason
	acceptedColumns
)

// ErrAccepted reports an accepted result that cannot be applied.
var ErrAccepted = errors.New("accepted result does not apply")

// applyAccepted replaces the baseline of every accepted result among rows. An
// entry that names no manifest column, gives no reason, or repeats what the
// recording qualified with is an error.
func applyAccepted(rows []Row, accepted string) error {
	records, err := csv.NewReader(strings.NewReader(accepted)).ReadAll()
	if err != nil {
		return fmt.Errorf("parse accepted results: %w", err)
	}
	if len(records) == 0 || len(records[0]) != acceptedColumns {
		return fmt.Errorf("%w: want the columns path, column, value and reason", ErrAccepted)
	}
	baselines := make(map[string]map[string]string, len(rows))
	for _, row := range rows {
		baselines[row.Path] = row.Baseline
		baselines[pathHash(row.Path)] = row.Baseline
	}
	for index, record := range records[1:] {
		path, column, value := record[acceptedPath], record[acceptedColumn], record[acceptedValue]
		if strings.HasPrefix(path, legacyPrefix) {
			return fmt.Errorf("%w: line %d names a legacy recording; give the SHA-256 of its path as %s<hash>",
				ErrAccepted, index+firstDataLine, hashPrefix)
		}
		baseline := baselines[path]
		if baseline == nil {
			continue
		}
		was, found := baseline[column]
		if !found || was == value || record[acceptedReason] == "" {
			return fmt.Errorf("%w: %s, %s: qualified %q, accepted %q, reason %q",
				ErrAccepted, path, column, was, value, record[acceptedReason])
		}
		baseline[column] = value
	}

	return nil
}

func pathHash(path string) string {
	sum := sha256.Sum256([]byte(path))

	return hashPrefix + hex.EncodeToString(sum[:])
}
