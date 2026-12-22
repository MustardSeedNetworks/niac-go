package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/pathconfine"
)

// ErrPathOutsideManagedRoots identifies an API/runtime path outside NIAC-owned storage.
// It never says whether the path exists.
var ErrPathOutsideManagedRoots = errors.New(
	"the scenario, or a file it names, is outside NIAC-managed storage; put scenarios in the content library's " +
		"networks folder, walks in its walks folder and captures in its pcaps folder")

// ResolveManagedConfigPath resolves a configuration file and permits it only
// when its real path remains inside one of the supplied managed roots.
func ResolveManagedConfigPath(path string, roots []string) (string, error) {
	if hasParentTraversal(path) {
		return "", fmt.Errorf("%w: traversal is not allowed", ErrPathOutsideManagedRoots)
	}
	absPath, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolve configuration path: %w", err)
	}
	if bare, ok := resolveBareNameInRoots(path, roots); ok {
		absPath = bare
	}
	scope := newPathScope(roots)
	if scope == nil {
		return "", ErrPathOutsideManagedRoots
	}
	realPath, err := scope.resolve(absPath)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return "", fmt.Errorf("stat configuration path: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: configuration must be a regular file", ErrPathOutsideManagedRoots)
	}

	return realPath, nil
}

// resolveBareNameInRoots searches the managed roots for a configuration named
// without any directory part, which is the only spelling an operator has: the
// roots hold the shipped scenarios, and where they live is the daemon's own
// business. Without this a bare name was made absolute against the daemon's
// working directory, so on an installed host (cwd /var/lib/niac, library under
// the service user's home) nothing shipped could be named at all and `--config
// basic-network.yaml` was refused as outside managed storage.
//
// Anything that is not a plain filename is left alone for the caller's own
// path handling to resolve and the containment checks to judge. Roots are
// searched in order, so a user config shadows a starter of the same name. The
// match is made against each root's own directory entries, so the path handed
// back is one the root already held rather than one built from the request.
func resolveBareNameInRoots(name string, roots []string) (string, bool) {
	if !isPlainFileName(name) {
		return "", false
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.Name() != name || !entry.Type().IsRegular() {
				continue
			}
			// Joined with the directory entry's own name rather than the
			// caller's string: what is returned is a file this root was
			// already holding, which is what "selected from NIAC-managed
			// storage" means, and no path is ever built out of the request.
			candidate, absErr := filepath.Abs(filepath.Join(root, entry.Name()))
			if absErr != nil {
				continue
			}
			return candidate, true
		}
	}
	return "", false
}

// isPlainFileName reports whether name is a bare filename that cannot leave the
// directory it is joined to: no separator, no "." or ".." spelling, no leading
// dot, and only the characters the library already allows a stored file to
// carry (internal/library.validateName). Stated as one predicate so the barrier
// is visible to a reader and to static analysis, rather than inferred from the
// join.
func isPlainFileName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

// PlainConfigName returns the bare name a configuration reference spells, with
// any .yaml or .yml extension removed, when the reference is a plain filename
// (see isPlainFileName). It is how a caller recognises "name the scenario", as
// opposed to "open this path", before consulting a source that is not a
// directory of files.
func PlainConfigName(reference string) (string, bool) {
	if !isPlainFileName(reference) {
		return "", false
	}
	for _, ext := range []string{".yaml", ".yml"} {
		if name, ok := strings.CutSuffix(reference, ext); ok {
			return name, name != ""
		}
	}
	return reference, true
}

func hasParentTraversal(path string) bool {
	components := strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	return slices.Contains(components, "..")
}

// pathScope is the set of directories a scenario loaded for an API caller may
// name files in. A nil scope confines nothing: it is the CLI, run by an
// operator on files they can read anyway.
type pathScope struct {
	// literal holds the roots as spelled and with links resolved. The roots are
	// operator-trusted, so resolving them says nothing about the caller's path.
	literal []string
	real    []string
}

func newPathScope(roots []string) *pathScope {
	if roots == nil {
		return nil
	}
	scope := &pathScope{}
	for _, root := range roots {
		absRoot, err := filepath.Abs(root)
		if root == "" || err != nil {
			continue
		}
		scope.literal = append(scope.literal, absRoot)
		if realRoot, evalErr := filepath.EvalSymlinks(absRoot); evalErr == nil {
			scope.real = append(scope.real, realRoot)
		}
	}
	return scope
}

// resolve returns the real path of a file inside the scope. A path that leads
// outside is ErrPathOutsideManagedRoots whether or not anything is there, so
// the answer never describes a file the caller may not name.
func (s *pathScope) resolve(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve configuration path: %w", err)
	}
	// The literal path is judged before anything touches it. A resolved root is
	// accepted too, so a real path handed back by an earlier call passes again
	// when its root is reached through a link.
	if !s.contains(absPath) {
		return "", ErrPathOutsideManagedRoots
	}
	realPath, evalErr := filepath.EvalSymlinks(absPath)
	if evalErr == nil {
		if !within(realPath, s.real) {
			return "", ErrPathOutsideManagedRoots
		}
		return realPath, nil
	}
	// The path does not resolve. That may be said only when the part that does
	// resolve is still inside and no link hides where the rest leads.
	for current := absPath; ; {
		if info, lstatErr := pathconfine.Lstat(current); lstatErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", ErrPathOutsideManagedRoots
		}
		parent := filepath.Dir(current)
		if realParent, parentErr := filepath.EvalSymlinks(parent); parentErr == nil {
			if !within(realParent, s.real) {
				return "", ErrPathOutsideManagedRoots
			}
			return "", fmt.Errorf("resolve configuration path: %w", evalErr)
		}
		if parent == current {
			return "", ErrPathOutsideManagedRoots
		}
		current = parent
	}
}

// confine refuses a path that leads outside the scope. A file missing inside it
// is the reader's to report.
func (s *pathScope) confine(path string) error {
	if s == nil {
		return nil
	}
	if _, err := s.resolve(path); errors.Is(err, ErrPathOutsideManagedRoots) {
		return err
	}
	return nil
}

// ConfinePath refuses a path that leads outside roots, links resolved, without
// saying whether anything is there. A file missing inside them passes.
func ConfinePath(path string, roots []string) error {
	return newPathScope(append([]string{}, roots...)).confine(path)
}

// confineReference confines a path the document in configDir names. A relative
// path in a document with no location leads nowhere until the document is
// loaded from one, and is judged then.
func (s *pathScope) confineReference(field, configDir, path string) error {
	if s == nil || path == "" {
		return nil
	}
	if !filepath.IsAbs(path) {
		if configDir == "" {
			return nil
		}
		path = filepath.Join(configDir, path)
	}
	if err := s.confine(path); err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	return nil
}

// relocate reads a relative path that leads out of the scope from configDir as
// one written for the content library's networks folder instead. That is where
// the shipped scenarios live, so `include_path: ../walks` names the library's
// walks wherever a copy of one is loaded from. The answer depends on the words
// alone, never on what exists, and confineReference still judges it.
func (s *pathScope) relocate(configDir, path string) string {
	if s == nil || path == "" || configDir == "" || filepath.IsAbs(path) {
		return path
	}
	own, err := filepath.Abs(filepath.Join(configDir, path))
	if err != nil || s.contains(own) {
		return path
	}
	inLibrary, err := filepath.Abs(filepath.Join(libraryroot.Networks(libraryroot.Default()), path))
	if err != nil || !s.contains(inLibrary) {
		return path
	}
	return inLibrary
}

// contains judges an absolute path by its spelling alone.
func (s *pathScope) contains(path string) bool {
	return within(path, s.literal) || within(path, s.real)
}

func within(path string, roots []string) bool {
	return slices.ContainsFunc(roots, func(root string) bool {
		relative, err := filepath.Rel(root, path)
		return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
	})
}
