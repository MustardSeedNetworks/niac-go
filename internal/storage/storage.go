// Package storage provides persistent storage for NIAC run history using BoltDB.
//
// The storage layer records execution metadata for each NIAC run including:
//   - Start time and duration
//   - Network interface and configuration used
//   - Device count and packet statistics
//   - Error counts
//
// Features:
//   - BoltDB-based key-value storage
//   - Automatic bucket creation
//   - Sequential run ID generation
//   - Configurable via storage path (can be disabled)
//   - 5-second timeout on all operations to prevent API hangs
//
// Usage:
//
//	storage, err := storage.Open("/path/to/niac.db")
//	if err != nil {
//	    // Handle error or storage disabled
//	}
//	defer storage.Close()
//
//	// Record a run
//	storage.AddRun(storage.RunRecord{
//	    StartedAt: time.Now(),
//	    Interface: "en0",
//	    // ... other fields
//	})
//
//	// Retrieve recent runs
//	runs, err := storage.ListRuns(20)
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"go.etcd.io/bbolt"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// Sentinel errors for storage operations.
var (
	ErrStorageDisabled       = errors.New("storage disabled")
	ErrStorageNotInitialised = errors.New("storage not initialised")
)

const (
	runBucket = "runs"
	// aboutBucket holds the number of the database under formatKey.
	aboutBucket = "about"
	formatKey   = "format"
	// SECURITY FIX MEDIUM-2: Database operation timeout.
	dbOperationTimeout = 5 * time.Second
	// File permissions for database file (owner read/write only).
	dbFilePermissions = 0o600
	// Size of uint64 in bytes for key encoding.
	uint64ByteSize = 8
)

// DefaultRunRetention is how many run records are kept when a caller does not
// say otherwise. The history had no bound at all: a daemon that starts a
// session per CI run grew its BoltDB file for the life of the install, and
// nothing ever read a run that old.
const DefaultRunRetention = 500

// RetainAll disables pruning, for an operator who wants the whole history.
const RetainAll = 0

// Storage wraps a BoltDB instance for persisting NIAC run history.
type Storage struct {
	db   *bbolt.DB
	path string

	// writes is held for each write. After one that ended in ErrUnreadable, bbolt
	// may have kept its own lock, and the next would wait for ever, so none follow.
	writes sync.Mutex
	gaveUp bool
}

// RunRecord captures a single NIAC execution summary.
type RunRecord struct {
	ID              uint64        `json:"id"               yaml:"id"`
	StartedAt       time.Time     `json:"started_at"       yaml:"started_at"`
	Duration        time.Duration `json:"duration"         yaml:"duration"`
	Interface       string        `json:"interface"        yaml:"interface"`
	ConfigName      string        `json:"config_name"      yaml:"config_name"`
	DeviceCount     int           `json:"device_count"     yaml:"device_count"`
	PacketsSent     uint64        `json:"packets_sent"     yaml:"packets_sent"`
	PacketsReceived uint64        `json:"packets_received" yaml:"packets_received"`
	Errors          uint64        `json:"errors"           yaml:"errors"`
}

// Open opens (or creates) the storage database at the requested path and
// prunes it to keep runs, oldest first. Pass RetainAll to keep everything. One
// that [Check] refuses is not opened.
func Open(path string, keep int) (*Storage, error) {
	if disabled(path) {
		return nil, ErrStorageDisabled
	}

	if err := Check(path); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return nil, fmt.Errorf("failed to create storage directory: %w", err)
	}

	var store *Storage
	err := ReadDamaged(func() error {
		var openErr error
		store, openErr = open(path, keep)
		return openErr
	})
	if err != nil {
		return nil, err
	}
	return store, nil
}

func disabled(path string) bool { return strings.EqualFold(path, "disabled") || path == "" }

// Check refuses a database that this version cannot use, and changes nothing in it: one
// that a later version of NIAC wrote ([fileformat.ErrNewer]), and one that is damaged or
// has no number ([ErrUnreadable]). A missing one passes.
func Check(path string) error {
	if disabled(path) {
		return nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("failed to open database: %s is not a regular file", path)
	}
	if info.Size() == 0 { // bbolt was cut short when it made the file
		return nil
	}
	return ReadDamaged(func() error {
		// Opened to write, bbolt may already change the file.
		db, openErr := bbolt.Open(path, dbFilePermissions,
			&bbolt.Options{Timeout: time.Second, ReadOnly: true})
		if openErr != nil {
			return openError(openErr)
		}
		// Also after a panic: Windows does not rename a file that is open.
		defer func() { _ = db.Close() }()
		return db.View(checkFormat)
	})
}

// checkFormat reads the number of the database. One without any bucket is new: the first
// change makes the buckets and the number together.
func checkFormat(tx *bbolt.Tx) error {
	if first, _ := tx.Cursor().First(); first == nil {
		return nil
	}
	var number []byte
	if about := tx.Bucket([]byte(aboutBucket)); about != nil {
		number = about.Get([]byte(formatKey))
	}
	if number == nil {
		return fmt.Errorf("%w: it has no format", ErrUnreadable)
	}
	if err := databaseFormat().Decode(number, &struct{}{}); err != nil {
		return err
	}
	if runs := tx.Bucket([]byte(runBucket)); runs != nil {
		runs.Stats() // reads every page, as Prune will
	}
	return nil
}

// databaseFormat numbers the buckets and what is in them.
func databaseFormat() fileformat.Format { return storedfile.Format(1) }

func prepare(tx *bbolt.Tx) error {
	if _, err := tx.CreateBucketIfNotExists([]byte(runBucket)); err != nil {
		return fmt.Errorf("failed to create bucket: %w", err)
	}
	about, err := tx.CreateBucketIfNotExists([]byte(aboutBucket))
	if err != nil {
		return fmt.Errorf("failed to create bucket: %w", err)
	}
	if about.Get([]byte(formatKey)) != nil {
		return nil // also a later version's, which this one can read
	}
	number, err := databaseFormat().Encode(struct{}{})
	if err != nil {
		return err
	}
	return about.Put([]byte(formatKey), number)
}

func open(path string, keep int) (*Storage, error) {
	var file *os.File
	opened := false
	defer func() {
		// bbolt leaves it open when it panics, and Windows does not rename an open file.
		if !opened && file != nil {
			_ = file.Close()
		}
	}()
	db, err := bbolt.Open(path, dbFilePermissions, &bbolt.Options{
		Timeout: time.Second,
		OpenFile: func(name string, flag int, mode os.FileMode) (*os.File, error) {
			var openErr error
			file, openErr = os.OpenFile(name, flag, mode)
			return file, openErr
		},
	})
	if err != nil {
		return nil, openError(err)
	}

	if initErr := db.Update(prepare); initErr != nil {
		_ = db.Close()

		return nil, fmt.Errorf("failed to initialize database: %w", initErr)
	}

	store := &Storage{db: db, path: path}
	if _, pruneErr := store.Prune(keep); pruneErr != nil {
		_ = db.Close()

		return nil, pruneErr
	}

	opened = true
	return store, nil
}

// Prune deletes the oldest records so at most keep remain, and reports how
// many it removed. keep <= 0 (RetainAll) keeps everything.
//
// Records are keyed by an increasing sequence, so bbolt's cursor already walks
// them oldest-first and the ones to drop are a prefix -- there is no need to
// read or sort the values.
func (s *Storage) Prune(keep int) (int, error) {
	if s == nil || s.db == nil {
		return 0, ErrStorageNotInitialised
	}
	if keep <= RetainAll {
		return 0, nil
	}

	deleted := 0
	err := s.db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(runBucket))
		if bucket == nil {
			return nil
		}

		excess := bucket.Stats().KeyN - keep
		if excess <= 0 {
			return nil
		}

		cursor := bucket.Cursor()
		for key, _ := cursor.First(); key != nil && deleted < excess; key, _ = cursor.Next() {
			if delErr := cursor.Delete(); delErr != nil {
				return fmt.Errorf("failed to prune run record: %w", delErr)
			}
			deleted++
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return deleted, nil
}

// Close closes the underlying database.
func (s *Storage) Close() error {
	if s == nil || s.db == nil {
		return nil
	}

	s.writes.Lock()
	defer s.writes.Unlock()

	closed := make(chan error, 1)
	go func() { closed <- s.db.Close() }()
	var late <-chan time.Time
	if s.gaveUp {
		late = time.After(time.Second)
	}
	select {
	case err := <-closed:
		if err != nil {
			return fmt.Errorf("failed to close database: %w", err)
		}
	case <-late: // the end of the process closes it
	}
	return nil
}

// named adds which file it was, for the log.
func (s *Storage) named(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("the run history %s: %w", s.path, err)
}

// AddRun stores a run record. After [ErrUnreadable] it stores no more.
// Note: bbolt does not honor context cancellation mid-transaction, so a
// timeout wrapper would report failure while the goroutine still writes and
// consumes a sequence ID, creating caller/state desync. Callers should instead
// ensure bbolt's own file lock timeout (see bolt.Open) is tuned appropriately.
func (s *Storage) AddRun(record RunRecord) error {
	if s == nil || s.db == nil {
		return ErrStorageNotInitialised
	}

	s.writes.Lock()
	defer s.writes.Unlock()
	if s.gaveUp {
		return s.named(ErrUnreadable)
	}

	err := ReadDamaged(func() error {
		return s.db.Update(func(tx *bbolt.Tx) error {
			bucket := tx.Bucket([]byte(runBucket))
			id, _ := bucket.NextSequence()
			record.ID = id

			data, err := json.Marshal(record)
			if err != nil {
				return fmt.Errorf("failed to marshal record: %w", err)
			}

			return bucket.Put(itob(id), data)
		})
	})
	s.gaveUp = errors.Is(err, ErrUnreadable)
	return s.named(err)
}

// ListRuns returns the most recent run records up to the requested limit.
// SECURITY FIX MEDIUM-2: Add timeout to prevent API hangs on slow storage.
func (s *Storage) ListRuns(limit int) ([]RunRecord, error) {
	return s.ListRunsBefore(limit, 0)
}

// ListRunsBefore returns a bounded page older than before (zero starts at newest).
// Sequential IDs keep page boundaries stable when new runs arrive.
func (s *Storage) ListRunsBefore(limit int, before uint64) ([]RunRecord, error) {
	if s == nil || s.db == nil {
		return nil, ErrStorageNotInitialised
	}

	if limit <= 0 {
		limit = 20
	}

	ctx, cancel := context.WithTimeout(context.Background(), dbOperationTimeout)
	defer cancel()

	type result struct {
		records []RunRecord
		err     error
	}

	resultChan := make(chan result, 1)

	go func() {
		records := make([]RunRecord, 0, limit)

		page := func(tx *bbolt.Tx) error {
			cursor := tx.Bucket([]byte(runBucket)).Cursor()

			key, value := cursor.Last()
			if before > 0 {
				key, _ = cursor.Seek(itob(before))
				if key == nil {
					key, value = cursor.Last()
				} else {
					key, value = cursor.Prev()
				}
			}

			for ; key != nil && len(records) < limit; key, value = cursor.Prev() {
				var rec RunRecord
				err := json.Unmarshal(value, &rec)
				if err != nil {
					return fmt.Errorf("failed to unmarshal record: %w", err)
				}

				records = append(records, rec)
			}

			return nil
		}
		err := ReadDamaged(func() error { return s.db.View(page) })
		resultChan <- result{records: records, err: err}
	}()

	select {
	case res := <-resultChan:
		return res.records, s.named(res.err)
	case <-ctx.Done():
		return nil, fmt.Errorf("database operation timeout after %v: %w", dbOperationTimeout, ctx.Err())
	}
}

func itob(v uint64) []byte {
	b := make([]byte, uint64ByteSize)

	for i := range uint64ByteSize {
		b[uint64ByteSize-1-i] = safeconv.ByteFromUint64(v >> (i * uint64ByteSize))
	}

	return b
}
