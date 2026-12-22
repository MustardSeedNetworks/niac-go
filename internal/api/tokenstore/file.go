// SPDX-License-Identifier: BUSL-1.1

package tokenstore

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
)

// The token file lists API tokens by name, scope and SHA-256 digest, never the
// token itself. A plain digest is enough because a token is a long random
// string: there is no dictionary to try against it.

var (
	// ErrTokenName is returned for a name the token file cannot hold.
	ErrTokenName = errors.New("a token name is 1 to 64 letters, digits, dots, dashes or underscores")
	// ErrTokenExists is returned when a name or a token is already in the file.
	ErrTokenExists = errors.New("the token file already has it")
	// ErrTokenTooShort is returned for a token too short to be kept as a digest.
	ErrTokenTooShort = errors.New("the token is too short to be safe; make a new one with `niac token create`")
	errTokenDigest   = errors.New("sha256 must be 64 hexadecimal digits")
)

const (
	// newTokenBytes is the entropy of a token NIAC makes.
	newTokenBytes = 32
	// minTokenLength is the shortest existing token accepted for hashing. A
	// digest of a short one could be reversed by trying them all.
	minTokenLength = 16
)

var tokenName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Entry is one token in the file.
type Entry struct {
	Name   string `json:"name,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Scope  string `json:"scope"`
	// Value is the token itself, which earlier releases kept. NIAC does not
	// accept such an entry; it is read so that it can be converted.
	Value string `json:"value,omitempty"`
}

// NewEntry is the entry for a token.
func NewEntry(name, token, scope string) (Entry, error) {
	if len(token) < minTokenLength {
		return Entry{}, ErrTokenTooShort
	}
	entry := Entry{Name: name, SHA256: hash(token), Scope: scope}

	return entry, entry.validate()
}

// Old reports an entry in the earlier format, which is not accepted.
func (e Entry) Old() bool { return e.Value != "" }

// digest identifies the token of either format.
func (e Entry) digest() string {
	if e.Old() {
		return hash(e.Value)
	}

	return e.SHA256
}

// File is the content of a token file.
type File struct {
	Tokens []Entry `json:"tokens"`
}

func hash(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

// NewToken makes a random token.
func NewToken() string {
	raw := make([]byte, newTokenBytes)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails

	return "niac_" + base64.RawURLEncoding.EncodeToString(raw)
}

// ReadFile reads and checks the token file at path. A file other accounts can
// read or write is refused; see readTokenFile for what each system can judge.
func ReadFile(path string) (File, error) {
	path = filepath.Clean(path)
	raw, err := readTokenFile(path)
	if err != nil {
		return File{}, err
	}
	file, err := ParseFile(raw)
	if err != nil {
		return File{}, fmt.Errorf("token file %q: %w", path, err)
	}

	return file, nil
}

// ParseFile decodes the content of a token file.
func ParseFile(raw []byte) (File, error) {
	var file File
	if err := json.Unmarshal(raw, &file); err != nil {
		return File{}, fmt.Errorf("parse: %w", err)
	}
	for i, entry := range file.Tokens {
		if err := entry.validate(); err != nil {
			return File{}, fmt.Errorf("entry %d: %w", i, err)
		}
	}

	return file, nil
}

func (e Entry) validate() error {
	if _, err := parseScope(e.Scope); err != nil {
		return err
	}
	if e.Old() {
		return nil
	}
	if e.Scope == "" {
		return fmt.Errorf("%w: %q has none", ErrInvalidTokenScope, e.Name)
	}
	if !tokenName.MatchString(e.Name) {
		return fmt.Errorf("%w: %q", ErrTokenName, e.Name)
	}
	if sum, err := hex.DecodeString(e.SHA256); err != nil || len(sum) != sha256.Size {
		return fmt.Errorf("%q: %w", e.Name, errTokenDigest)
	}

	return nil
}

// Accepted returns the tokens the daemon admits, and how many entries it does
// not because they are in the earlier format.
func (f *File) Accepted() ([]ScopedToken, int) {
	var tokens []ScopedToken
	old := 0
	for _, entry := range f.Tokens {
		if entry.Old() {
			old++
			continue
		}
		token := ScopedToken{}
		token.Scope, _ = parseScope(entry.Scope) // ParseFile checked both
		_, _ = hex.Decode(token.Digest[:], []byte(entry.SHA256))
		tokens = append(tokens, token)
	}

	return tokens, old
}

// Add puts entry in the file. An entry in the earlier format for the same token
// is replaced, which is how a file is converted.
func (f *File) Add(entry Entry) error {
	replaces := -1
	for i, held := range f.Tokens {
		switch {
		case held.Old() && held.digest() == entry.SHA256:
			replaces = i
		case !held.Old() && held.Name == entry.Name:
			return fmt.Errorf("%w: a token named %q", ErrTokenExists, entry.Name)
		case held.digest() == entry.SHA256:
			return fmt.Errorf("%w: the same token, named %q", ErrTokenExists, held.Name)
		}
	}
	if replaces >= 0 {
		f.Tokens[replaces] = entry
	} else {
		f.Tokens = append(f.Tokens, entry)
	}

	return nil
}

// Revoke removes the token called name and reports whether there was one.
func (f *File) Revoke(name string) bool {
	before := len(f.Tokens)
	f.Tokens = slices.DeleteFunc(f.Tokens, func(entry Entry) bool { return !entry.Old() && entry.Name == name })

	return len(f.Tokens) < before
}

// Encode is the file as it is stored.
func (f *File) Encode() ([]byte, error) {
	tokens := f.Tokens
	if tokens == nil {
		tokens = []Entry{}
	}
	raw, err := json.MarshalIndent(File{Tokens: tokens}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the token file: %w", err)
	}

	return append(raw, '\n'), nil
}

// ForRestored is what the token file must hold once an update has put back the
// data directory of an older release. That is current, unless restored is in the
// earlier format: the release that wrote it reads no other, so then it is
// restored without the tokens current no longer has.
func ForRestored(current, restored []byte) ([]byte, error) {
	// A restored file that does not parse has no old entry to keep.
	if older, err := ParseFile(restored); err == nil && slices.ContainsFunc(older.Tokens, Entry.Old) {
		return withoutRevoked(older, current)
	}

	return current, nil
}

// withoutRevoked is older without the tokens current no longer has.
func withoutRevoked(older File, current []byte) ([]byte, error) {
	now, err := ParseFile(current)
	if err != nil {
		return nil, err
	}
	scopes := make(map[string]string, len(now.Tokens))
	for _, entry := range now.Tokens {
		scopes[entry.digest()] = entry.Scope
	}
	var kept File
	for _, entry := range older.Tokens {
		if scope, ok := scopes[entry.digest()]; ok && entry.Old() {
			kept.Tokens = append(kept.Tokens, Entry{Value: entry.Value, Scope: scope})
		}
	}

	return kept.Encode()
}
