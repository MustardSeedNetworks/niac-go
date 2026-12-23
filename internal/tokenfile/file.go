// SPDX-License-Identifier: BUSL-1.1

// Package tokenfile reads and changes the file that lists the API tokens the
// daemon accepts. The daemon, `niac token` and the update that puts back an
// older release share it.
package tokenfile

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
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
	ErrTokenTooShort = errors.New("the token has fewer than 32 characters, too few to be safe: " +
		"make a new one with `niac token create`")
	// ErrWorldReadable is returned for a file other accounts can open: it is not
	// loaded.
	ErrWorldReadable = errors.New("token file has wider-than-0600 permissions; refusing to load")
	// ErrScope is returned for a scope the daemon does not know.
	ErrScope = errors.New("invalid token scope")
	// ErrTokenDigest is returned for an entry without a usable digest.
	ErrTokenDigest = errors.New("sha256 must be 64 hexadecimal digits")
)

const (
	// newTokenBytes is the entropy of a token NIAC makes.
	newTokenBytes = 32
	// minTokenLength is the shortest existing token accepted for hashing. A
	// digest of a short one could be reversed by trying them all.
	minTokenLength = 32
	// maxTokenFileBytes bounds what is read; a token file is a few short lines.
	maxTokenFileBytes = 1 << 20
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
	// Version tells one content of the file from another.
	Version [sha256.Size]byte `json:"-"`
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
	file.Version = sha256.Sum256(raw)

	return file, nil
}

func readAll(from io.Reader, path string) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(from, maxTokenFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read token file %q: %w", path, err)
	}
	if len(raw) > maxTokenFileBytes {
		return nil, fmt.Errorf("token file %q is larger than %d bytes", path, maxTokenFileBytes)
	}

	return raw, nil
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
	if _, err := canonicalScope(e.Scope); err != nil {
		return err
	}
	if e.Old() {
		return nil
	}
	if e.Scope == "" {
		return fmt.Errorf("%w: %q has none", ErrScope, e.Name)
	}
	if !tokenName.MatchString(e.Name) {
		return fmt.Errorf("%w: %q", ErrTokenName, e.Name)
	}
	if sum, err := hex.DecodeString(e.SHA256); err != nil || len(sum) != sha256.Size {
		return fmt.Errorf("%q: %w", e.Name, ErrTokenDigest)
	}

	return nil
}

// canonicalScope is the one spelling of a scope. Hyphen and underscore forms are
// accepted because operators often write the value by hand.
func canonicalScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "read-only", "readonly", "read_only", "ro":
		return "read-only", nil
	case "read-write", "readwrite", "read_write", "rw", "":
		// Only an entry in the earlier format may leave it out.
		return "read-write", nil
	case "admin":
		return "admin", nil
	default:
		return "", fmt.Errorf("%w: %q", ErrScope, scope)
	}
}

// Token is an entry the daemon admits.
type Token struct {
	Digest [sha256.Size]byte
	// Scope is read-only, read-write or admin.
	Scope string
}

// Accepted returns the tokens the daemon admits, and how many entries it does
// not because they are in the earlier format.
func (f *File) Accepted() ([]Token, int) {
	var tokens []Token
	old := 0
	for _, entry := range f.Tokens {
		if entry.Old() {
			old++
			continue
		}
		token := Token{}
		token.Scope, _ = canonicalScope(entry.Scope) // ParseFile checked both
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
// data directory of an older release, and the names of the tokens of current that
// stop working with it. restored is the file that release had, nil for none.
//
// A release that kept digests gets current. Only a digest in restored shows
// that, since the releases before cannot read one: they get their own entries,
// less the tokens current no longer has, and otherwise a file without tokens.
func ForRestored(current, restored []byte) ([]byte, []string, error) {
	now, err := ParseFile(current)
	if err != nil {
		return nil, nil, err
	}
	// One that is missing or does not parse has no entry to keep.
	older, _ := ParseFile(restored)
	if slices.ContainsFunc(older.Tokens, func(entry Entry) bool { return !entry.Old() }) {
		return current, nil, nil
	}
	values := make(map[string]string, len(older.Tokens))
	for _, entry := range older.Tokens {
		values[entry.digest()] = entry.Value
	}
	var (
		kept File
		lost []string
	)
	for _, entry := range now.Tokens {
		if value, ok := values[entry.digest()]; ok {
			kept.Tokens = append(kept.Tokens, Entry{Value: value, Scope: entry.Scope})
		} else {
			lost = append(lost, cmp.Or(entry.Name, "a token without a name"))
		}
	}
	raw, err := kept.Encode()

	return raw, lost, err
}

// Narrow is the token file raw, less the tokens that by does not have and each
// with the narrower of its two scopes, and the names of those only by has. So a
// token that a release from before digests could not hold in by is not in the
// result either.
func Narrow(raw, by []byte) ([]byte, []string, error) {
	file, err := ParseFile(raw)
	if err != nil {
		return nil, nil, err
	}
	other, err := ParseFile(by)
	if err != nil {
		return nil, nil, err
	}
	allowed := make(map[string]string, len(other.Tokens))
	for _, entry := range other.Tokens {
		scope, _ := canonicalScope(entry.Scope) // ParseFile checked it
		if held, ok := allowed[entry.digest()]; !ok || scopeRank(scope) < scopeRank(held) {
			allowed[entry.digest()] = scope
		}
	}
	file.Tokens = slices.DeleteFunc(file.Tokens, func(entry Entry) bool { return allowed[entry.digest()] == "" })
	mine := make(map[string]bool, len(file.Tokens))
	for i, entry := range file.Tokens {
		mine[entry.digest()] = true
		if scope := allowed[entry.digest()]; scopeRank(scope) < scopeRank(entry.Scope) {
			file.Tokens[i].Scope = scope
		}
	}
	var missing []string
	for _, entry := range other.Tokens {
		if !mine[entry.digest()] {
			missing = append(missing, cmp.Or(entry.Name, "a token without a name"))
		}
	}
	narrowed, err := file.Encode()

	return narrowed, missing, err
}

// scopeRank orders the scopes ParseFile has checked, the narrowest first.
func scopeRank(scope string) int {
	canonical, _ := canonicalScope(scope)

	return slices.Index([]string{"read-only", "read-write", "admin"}, canonical)
}
