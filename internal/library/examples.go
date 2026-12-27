package library

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"

	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
	"github.com/MustardSeedNetworks/niac-go/internal/templates"
)

// ErrReadOnlyExample is returned for a write or delete aimed at a shipped
// example. Examples live in the binary, so there is nothing on disk to change;
// Duplicate saves an editable copy into the library instead.
var ErrReadOnlyExample = errors.New("shipped examples are read-only; duplicate one to edit it")

// exampleCopySuffix names a duplicate when the caller gives no name.
const exampleCopySuffix = "-copy"

// maxDefaultCopies bounds the unnamed copies of one example.
const maxDefaultCopies = 99

// example is one shipped scenario served from the binary: a hand-written
// template, or a scenario pack generated on first use.
type example struct {
	name        string
	description string
	useCase     string
	deviceCount int
	// sizeBytes is the YAML size for a template, and zero for a pack, whose
	// document is generated on first use (a second or more for the larger ones)
	// and so is not known when the library is listed.
	sizeBytes int64
	modified  time.Time
	content   func() ([]byte, error)
}

// exampleCatalog lists the shipped examples. It reads only metadata that is
// already in the binary, so listing is cheap: no pack is generated until
// something asks for its document.
func exampleCatalog() []example {
	built := binaryModTime()
	var out []example
	for _, meta := range templates.List() {
		tmpl, err := templates.Get(meta.Name)
		if err != nil {
			// The registry just listed this name from the same embedded tree.
			continue
		}
		data := []byte(tmpl.Content)
		out = append(out, example{
			name:        meta.Name,
			description: meta.Description,
			useCase:     meta.UseCase,
			deviceCount: countDevices(data),
			sizeBytes:   int64(len(data)),
			modified:    built,
			content:     func() ([]byte, error) { return data, nil },
		})
	}
	for _, pack := range scenario.Packs() {
		out = append(out, example{
			name:        pack.ID,
			description: pack.Description,
			useCase:     pack.Name,
			deviceCount: pack.Manifest.DeviceCount,
			modified:    built,
			content:     packContent(pack),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// Examples serves the shipped examples' documents and keeps each generated one
// after its first use. Generating a pack takes a second or more, and it depends
// only on the binary, so it never goes stale. The zero value is ready to use.
type Examples struct {
	mu     sync.Mutex
	loaded map[string]func() ([]byte, error)
}

// Content returns a copy of a shipped example's unmodified document. Callers
// that ask for a pack at once share one generation.
func (e *Examples) Content(name string) ([]byte, error) {
	found, ok := findExample(name)
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, trimYAMLExt(name))
	}
	e.mu.Lock()
	load, ok := e.loaded[found.name]
	if !ok {
		load = sync.OnceValues(found.content)
		if e.loaded == nil {
			e.loaded = make(map[string]func() ([]byte, error))
		}
		e.loaded[found.name] = load
	}
	e.mu.Unlock()
	document, err := load()

	return bytes.Clone(document), err
}

// packContent generates a pack's scenario document.
func packContent(pack scenario.Pack) func() ([]byte, error) {
	return func() ([]byte, error) {
		result, err := scenario.Generate(pack.Request)
		if err != nil {
			return nil, fmt.Errorf("generate example %s: %w", pack.ID, err)
		}
		return result.YAML, nil
	}
}

// binaryModTime is when the binary holding the examples was built, which is
// the only honest "modified" an embedded document has.
func binaryModTime() time.Time {
	exe, err := os.Executable()
	if err != nil {
		return time.Time{}
	}
	info, err := os.Stat(exe)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime().UTC()
}

func findExample(name string) (example, bool) {
	name = trimYAMLExt(name)
	for _, candidate := range exampleCatalog() {
		if candidate.name == name {
			return candidate, true
		}
	}
	return example{}, false
}

// IsExample reports whether name is a shipped example, whether or not a file
// in the library shadows it.
func IsExample(name string) bool {
	_, ok := findExample(name)
	return ok
}

// IsExampleDocument reports whether data is a shipped example's unmodified document. Only
// a pack with as many devices is generated for it.
func IsExampleDocument(data []byte) bool {
	devices := countDevices(data)
	return slices.ContainsFunc(exampleCatalog(), func(shipped example) bool {
		if shipped.deviceCount != devices {
			return false
		}
		document, err := shipped.content()
		return err == nil && bytes.Equal(document, data)
	})
}

// exampleEntries lists the examples of catalog that no file in the library
// shadows. A file of the same name wins everywhere a bare name is resolved, so
// showing the example beside it would list one name twice. It reads only the
// catalog's metadata: no example's document is read or generated.
func exampleEntries(catalog []example, onDisk map[string]bool) []NetworkEntry {
	var out []NetworkEntry
	for _, shipped := range catalog {
		if onDisk[shipped.name] {
			continue
		}
		out = append(out, NetworkEntry{
			Name:        shipped.name,
			Description: shipped.description,
			UseCase:     shipped.useCase,
			DeviceCount: shipped.deviceCount,
			ModifiedAt:  shipped.modified,
			SizeBytes:   shipped.sizeBytes,
			Source:      SourceExample,
			Valid:       true,
		})
	}
	return out
}

// exampleOnly reports whether name is a shipped example that no library file
// stands behind: the case where there is nothing to write over or remove.
func (l *Library) exampleOnly(name string) bool {
	if !IsExample(name) {
		return false
	}
	root, err := l.openNetworksRoot()
	if err != nil {
		return true
	}
	defer func() { _ = root.Close() }()
	_, statErr := root.Stat(trimYAMLExt(name) + ".yaml")
	return statErr != nil
}

// DuplicateExample saves a copy of a shipped example into the library under
// newName, or the first free "<example>-copy[-N]" when newName is empty, and
// returns the name it used. The copy is created exclusively: an existing network is never replaced.
func (l *Library) DuplicateExample(example, newName string) (string, error) {
	if !IsExample(example) {
		return "", fmt.Errorf("%w: %s", ErrNotFound, trimYAMLExt(example))
	}
	data, err := l.examples.Content(example)
	if err != nil {
		return "", err
	}
	if newName != "" {
		return l.SaveNew(newName, data)
	}
	// No name given: the first free of <example>-copy, -copy-2, -copy-3...,
	// so Duplicate works every time it is pressed rather than only once.
	base := trimYAMLExt(example) + exampleCopySuffix
	for n := 1; n <= maxDefaultCopies; n++ {
		candidate := base
		if n > 1 {
			candidate = fmt.Sprintf("%s-%d", base, n)
		}
		name, saveErr := l.SaveNew(candidate, data)
		if !errors.Is(saveErr, ErrAlreadyExists) {
			return name, saveErr
		}
	}
	return "", fmt.Errorf("%w: %s through %s-%d", ErrAlreadyExists, base, base, maxDefaultCopies)
}

// SaveNew writes data as the library network name, refusing a name
// that is taken or belongs to a shipped example. It returns the name it used.
func (l *Library) SaveNew(name string, data []byte) (string, error) {
	trimmed, leaf, err := networkFilename(name)
	if err != nil {
		return "", err
	}
	if l.exampleOnly(trimmed) {
		return "", fmt.Errorf("%w: %s", ErrAlreadyExists, trimmed)
	}
	if err = l.createNetworkExclusive(leaf, data); err != nil {
		if errors.Is(err, ErrAlreadyExists) {
			return "", fmt.Errorf("%w: %s", ErrAlreadyExists, trimmed)
		}
		return "", err
	}
	return trimmed, nil
}

// createNetworkExclusive answers once the file and its name are on the disk: a session's own
// copy of the scenario may go right after it.
func (l *Library) createNetworkExclusive(leaf string, data []byte) error {
	root, err := l.openNetworksRoot()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	// The empty file takes the name, so the write replaces nothing else.
	claim, err := root.OpenFile(leaf, os.O_WRONLY|os.O_CREATE|os.O_EXCL, libraryFileMode)
	if errors.Is(err, os.ErrExist) {
		return ErrAlreadyExists
	}
	if err != nil {
		return fmt.Errorf("create network: %w", err)
	}
	if err = claim.Close(); err == nil {
		err = atomicfile.WriteFileIn(root, leaf, data, libraryFileMode)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("write network: %w", err), root.Remove(leaf))
	}
	return nil
}
