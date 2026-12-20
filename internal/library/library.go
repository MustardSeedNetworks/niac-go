// Package library is the on-disk content store the daemon serves to
// the UI. It owns three sibling directories:
//
//	<root>/networks/   YAML network configs (replaces "templates" + "user configs")
//	<root>/walks/      SNMP walk files
//	<root>/pcaps/      PCAP captures
//
// The library is the single source of truth at runtime — every entry
// the picker / browser sees comes from here. Content arrives via three
// optional ingress paths:
//
//  1. Embedded content — the starter walks are unpacked into walks/ on
//     first run if it is empty, and the shipped scenarios (templates and
//     scenario packs) are served read-only from the binary as Examples
//     beside whatever networks/ holds, so the daemon works out of the box
//     and an upgrade refreshes them.
//  2. CLI: `niac content install` downloads a versioned tarball from
//     the GitHub release and extracts it here (PR 2).
//  3. UI upload: POST /api/v1/library/install accepts a tarball via
//     multipart and unpacks it (PR 2).
//
// See issue #548 for the full architecture.
package library

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
)

// Sentinel errors.
var (
	ErrNotFound        = errors.New("library entry not found")
	ErrInvalidName     = errors.New("invalid name: only [a-zA-Z0-9._-] allowed, no path traversal")
	ErrUnsupportedKind = errors.New("unsupported library kind")
	ErrEmptyContent    = errors.New("content is empty")
	ErrAlreadyExists   = errors.New("library entry already exists")
	ErrNoOriginal      = errors.New("no preserved original to revert to")
)

// Kind is one of the three top-level subdirectories of the library.
type Kind string

// The three library subdirectory kinds.
const (
	KindNetworks Kind = "networks"
	KindWalks    Kind = "walks"
	KindPcaps    Kind = "pcaps"
)

// AllKinds returns the canonical kind list in stable order.
func AllKinds() []Kind { return []Kind{KindNetworks, KindWalks, KindPcaps} }

// Source describes where a given entry came from. Stamped onto every
// returned record so the UI can render small "Starter" / "User" /
// "Bundle" / "Example" badges. An Example is served from the binary and is
// read-only; a starter is a walk unpacked on first run.
type Source string

// The entry sources tracked by Source. SourceStarter applies to walks only.
const (
	SourceStarter Source = "starter"
	SourceBundle  Source = "bundle"
	SourceUser    Source = "user"
	// SourceExample marks a shipped scenario served from the binary.
	SourceExample Source = "example"
)

// Library is the runtime handle for the on-disk store. Create one per
// daemon process via Open(); the root path is resolved once and reused.
// Methods are concurrency-safe via simple read-the-disk semantics —
// every call to List or Read hits the filesystem so user-dropped files
// appear immediately without an explicit watcher.
type Library struct {
	root      string
	draftRoot *os.Root
	draftMu   draftNameLocks
	// bundles records which entries a content bundle installed, so they are
	// reported as bundle content instead of as the operator's own.
	bundles bundleIndex
	// checks caches what loading each networks/ file found (see
	// networkChecks).
	checks networkChecks
}

// Open resolves the library root, ensures the three subdirectories
// exist, and unpacks the starter walks into walks/ if that directory is
// brand new. The returned Library is ready for List/Read calls; callers
// MUST handle the returned error before using it.
func Open(root string) (*Library, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve library root: %w", err)
	}

	lib := &Library{root: abs}

	if layoutErr := lib.ensureLayout(); layoutErr != nil {
		return nil, layoutErr
	}

	if bootstrapErr := lib.bootstrapWalks(); bootstrapErr != nil {
		_ = lib.draftRoot.Close()
		return nil, fmt.Errorf("bootstrap starter walks: %w", bootstrapErr)
	}
	// After the starter bootstrap, which only fills an empty walks/. The
	// scenario packs replay these, so every open brings them to the shipped
	// content, which is how a library from an earlier release gains them.
	if installErr := packwalks.Install(lib.SubDir(KindWalks)); installErr != nil {
		_ = lib.draftRoot.Close()
		return nil, fmt.Errorf("install pack walks: %w", installErr)
	}

	return lib, nil
}

// Root returns the absolute path the library is rooted at.
func (l *Library) Root() string { return l.root }

// SubDir returns the absolute path of the directory backing a kind.
// Used by handlers that need to stream raw bytes back to the client.
func (l *Library) SubDir(kind Kind) string {
	return filepath.Join(l.root, string(kind))
}

// ensureLayout makes sure all three subdirectories exist with safe
// permissions. Existing dirs are left alone.
func (l *Library) ensureLayout() error {
	if err := os.MkdirAll(l.root, libraryDirMode); err != nil {
		return fmt.Errorf("create library root %s: %w", l.root, err)
	}
	root, err := os.OpenRoot(l.root)
	if err != nil {
		return fmt.Errorf("open library root %s: %w", l.root, err)
	}
	defer func() { _ = root.Close() }()

	for _, kind := range AllKinds() {
		if mkdirErr := root.MkdirAll(string(kind), libraryDirMode); mkdirErr != nil {
			return fmt.Errorf("create library subdir %s: %w", l.SubDir(kind), mkdirErr)
		}
	}

	info, statErr := root.Lstat(draftsDirName)
	if errors.Is(statErr, os.ErrNotExist) {
		if mkdirErr := root.Mkdir(draftsDirName, draftDirMode); mkdirErr != nil && !errors.Is(mkdirErr, os.ErrExist) {
			return fmt.Errorf("create library drafts dir %s: %w", l.draftsDir(), mkdirErr)
		}
		info, statErr = root.Lstat(draftsDirName)
	}
	if statErr != nil {
		return fmt.Errorf("inspect library drafts dir %s: %w", l.draftsDir(), statErr)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("library drafts path must be a real directory: %s", l.draftsDir())
	}

	draftRoot, openErr := root.OpenRoot(draftsDirName)
	if openErr != nil {
		return fmt.Errorf("open library drafts dir %s: %w", l.draftsDir(), openErr)
	}
	if chmodErr := draftRoot.Chmod(".", draftDirMode); chmodErr != nil {
		_ = draftRoot.Close()
		return fmt.Errorf("protect library drafts dir %s: %w", l.draftsDir(), chmodErr)
	}
	// No lock file is pre-created here: draft cross-process locks are
	// per-name (see acquireDraftLock) and created lazily on first use of
	// that name, so bootstrap has nothing to reserve up front.
	l.draftRoot = draftRoot
	return nil
}

// FileMode is the mode the library writes the file at rel (slash-separated,
// library-relative) with, for a restore to put it back the same way: drafts
// and the bundle index are private to the owner, everything else is readable
// by a daemon running as another user.
func FileMode(rel string) fs.FileMode {
	switch {
	case strings.HasPrefix(rel, BundleIndexName): // the index and its dated copies
		return bundleIndexMode
	case isDraftPath(rel):
		return draftFileMode
	default:
		return libraryFileMode
	}
}

// DirMode is FileMode for the directory at rel.
func DirMode(rel string) fs.FileMode {
	if isDraftPath(rel) {
		return draftDirMode
	}
	return libraryDirMode
}

func isDraftPath(rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	return first == draftsDirName
}

// libraryDirMode is the default mode for created library directories.
// 0o755 lets the user own it while still letting the daemon read it
// when it runs as a different user via /var/lib/niac/library.
const libraryDirMode = 0o755

// libraryFileMode is the default mode for files written to the
// library (uploads, starter-pack extracts).
const libraryFileMode = 0o644

// validateName rejects anything that could escape its kind directory.
// Names must be a bare filename (no slashes, no '..', no leading dot)
// composed of letters, digits, '.', '_', or '-'.
func validateName(name string) error {
	if name == "" {
		return ErrInvalidName
	}
	if strings.ContainsAny(name, "/\\") {
		return ErrInvalidName
	}
	if name == "." || name == ".." || strings.HasPrefix(name, "..") {
		return ErrInvalidName
	}
	if strings.HasPrefix(name, ".") {
		return ErrInvalidName
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return ErrInvalidName
		}
	}
	return nil
}

// validateRelPath validates a walks/pcaps relative name that may
// include one level of vendor subdirectory (e.g.
// "cisco/cisco-c3900-01.walk"): each '/'-separated segment is checked
// individually via validateName, so a crafted ".." segment anywhere
// in the path is rejected the same way a bare invalid filename would
// be. Shared by WriteFile and the PreserveOriginal/HasOriginal/
// RevertToOriginal family in original.go.
func validateRelPath(relPath string) error {
	for segment := range strings.SplitSeq(filepath.ToSlash(relPath), "/") {
		if err := validateName(segment); err != nil {
			return err
		}
	}
	return nil
}
