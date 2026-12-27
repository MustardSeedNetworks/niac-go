// SPDX-License-Identifier: BUSL-1.1

// Package tokenfile reads and changes the file that lists the API tokens the
// daemon accepts. The daemon, `niac token` and the update that puts back an
// older release share it.
package tokenfile

import (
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
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/storedfile"
)

// The token file lists API tokens by name, scope and SHA-256 digest, never the
// token itself. A plain digest is enough because a token is a long random
// string: there is no dictionary to try against it.

var (
	// ErrTokenName is returned for a name the token file cannot hold.
	ErrTokenName = errors.New("a token name is 1 to 64 letters, digits, dots, dashes or underscores")
	// ErrTokenExists is returned when a name is already in the file.
	ErrTokenExists = errors.New("the token file already has it")
	// ErrWorldReadable is returned for a file other accounts can open: it is not
	// loaded.
	ErrWorldReadable = errors.New("token file has wider-than-0600 permissions; refusing to load")
	// ErrScope is returned for a scope the daemon does not know.
	// Like every error about an entry it leaves the value out: it is logged, and
	// a token may have been pasted into the wrong field.
	ErrScope = errors.New("a token's scope is read-only, read-write or admin")
	// ErrEntryShape is returned for an entry that is not the JSON NIAC writes.
	ErrEntryShape = errors.New("a token entry is an object, and its fields are text")
	// ErrTokenDigest is returned for an entry without a usable digest.
	ErrTokenDigest = errors.New("sha256 must be 64 hexadecimal digits")
)

const (
	// newTokenBytes is the entropy of a token NIAC makes.
	newTokenBytes = 32
	tokenPrefix   = "niac_"
	// shownNameRunes is how much of an unusable entry's name is shown.
	shownNameRunes = 8
	// maxTokenFileBytes bounds what is read; a token file is a few short lines.
	maxTokenFileBytes = 1 << 20
)

// TokenShape finds a token that [NewToken] made in text.
var TokenShape = regexp.MustCompile(`\b` + tokenPrefix + `[A-Za-z0-9_-]{43}`)

var tokenName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Entry is one token in the file.
type Entry struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Scope  string `json:"scope"`
}

// NewEntry is the entry for a token.
func NewEntry(name, token, scope string) (Entry, error) {
	sum := sha256.Sum256([]byte(token))
	entry := Entry{Name: name, SHA256: hex.EncodeToString(sum[:]), Scope: scope}

	return entry, entry.validate()
}

// File is the content of a token file.
type File struct {
	Tokens []Entry `json:"tokens"`
	// Unusable are the entries NIAC cannot use. Their tokens do not work. EditFile
	// keeps them, so that a typo can be corrected; Encode leaves them out.
	Unusable []Unusable `json:"-"`
	// Version tells one content of the file from another.
	Version [sha256.Size]byte `json:"-"`
	// unnumbered is a file as versions before the number wrote it. Encode keeps it so.
	unnumbered bool
}

// Unusable is an entry of the file that is none NIAC knows.
type Unusable struct {
	Name string
	// position is the entry's place in the file, from 1: it may have no name.
	position int
	reason   error
	raw      json.RawMessage
}

// String is safe to log: the name may be a token pasted into the wrong field, so
// only its start is shown, and nothing of one that looks like a token.
func (u Unusable) String() string {
	name := ""
	if runes := []rune(u.Name); strings.Contains(u.Name, tokenPrefix) {
		name = ", with a token as its name"
	} else if len(runes) > shownNameRunes {
		name = ", " + strconv.Quote(string(runes[:shownNameRunes])+"...")
	} else if len(runes) > 0 {
		name = ", " + strconv.Quote(u.Name)
	}

	return fmt.Sprintf("entry %d%s (%v)", u.position, name, u.reason)
}

// NewToken makes a random token.
func NewToken() string {
	raw := make([]byte, newTokenBytes)
	_, _ = rand.Read(raw) // crypto/rand.Read never fails

	return tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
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
		return File{}, storedfile.Advise(path, "`niac token create` begins a new one", err)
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

// Format is the token file's number. An earlier version refuses a field it does not know,
// since that may be a restriction. So every change to the file raises the number, and the
// version that makes it hands an earlier one the form that one reads when an update is
// taken back (updatepolicy.KeepTokenFile).
func Format() fileformat.Format { return storedfile.Format(1) }

// ParseFile decodes the content of a token file. An entry that is none NIAC knows
// is set aside: refusing the file for it would keep the daemon, and an update to
// a release that no longer knows it, from starting.
func ParseFile(raw []byte) (File, error) { return parse(raw, Format()) }

// ParseOtherRelease is [ParseFile] for an update that is taken back: the version on its
// other side may be one whose token file has no number yet.
func ParseOtherRelease(raw []byte) (File, error) {
	format := Format()
	format.FirstUnnumbered = true
	file, err := parse(raw, format)
	_, strictErr := ParseFile(raw)
	file.unnumbered = err == nil && strictErr != nil

	return file, err
}

func parse(raw []byte, format fileformat.Format) (File, error) {
	var held struct {
		Tokens []json.RawMessage `json:"tokens"`
	}
	if err := format.Decode(raw, &held); err != nil {
		return File{}, err
	}
	var file File
	for i, rawEntry := range held.Tokens {
		var entry Entry
		err := ErrEntryShape
		// A field of the wrong type does not keep the others from being read.
		if json.Unmarshal(rawEntry, &entry) == nil {
			err = entry.validate()
		}
		if err != nil {
			file.Unusable = append(file.Unusable,
				Unusable{Name: entry.Name, position: i + 1, reason: err, raw: rawEntry})
			continue
		}
		entry.SHA256 = strings.ToLower(entry.SHA256) // Narrow compares them
		file.Tokens = append(file.Tokens, entry)
	}

	return file, nil
}

func (e Entry) validate() error {
	if sum, err := hex.DecodeString(e.SHA256); err != nil || len(sum) != sha256.Size {
		return ErrTokenDigest
	}
	if !tokenName.MatchString(e.Name) {
		return ErrTokenName
	}
	_, err := canonicalScope(e.Scope)

	return err
}

// canonicalScope is the one spelling of a scope. Hyphen and underscore forms are
// accepted because operators often write the value by hand.
func canonicalScope(scope string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "read-only", "readonly", "read_only", "ro":
		return "read-only", nil
	case "read-write", "readwrite", "read_write", "rw":
		return "read-write", nil
	case "admin":
		return "admin", nil
	default:
		return "", ErrScope
	}
}

// Token is an entry the daemon admits.
type Token struct {
	Digest [sha256.Size]byte
	// Scope is read-only, read-write or admin.
	Scope string
}

// Accepted returns the tokens the daemon admits.
func (f *File) Accepted() []Token {
	tokens := make([]Token, len(f.Tokens))
	for i, entry := range f.Tokens {
		tokens[i].Scope, _ = canonicalScope(entry.Scope) // ParseFile checked both
		_, _ = hex.Decode(tokens[i].Digest[:], []byte(entry.SHA256))
	}

	return tokens
}

// Add puts entry in the file, in place of an unusable one of that name.
func (f *File) Add(entry Entry) error {
	if slices.ContainsFunc(f.Tokens, func(held Entry) bool { return held.Name == entry.Name }) {
		return fmt.Errorf("%w: a token named %q", ErrTokenExists, entry.Name)
	}
	f.dropUnusable(entry.Name)
	f.Tokens = append(f.Tokens, entry)

	return nil
}

// Revoke removes the token called name, also an unusable one, and reports whether
// there was one.
func (f *File) Revoke(name string) bool {
	before := len(f.Tokens)
	f.Tokens = slices.DeleteFunc(f.Tokens, func(entry Entry) bool { return entry.Name == name })

	return f.dropUnusable(name) || len(f.Tokens) < before
}

func (f *File) dropUnusable(name string) bool {
	before := len(f.Unusable)
	f.Unusable = slices.DeleteFunc(f.Unusable, func(entry Unusable) bool { return entry.Name == name })

	return len(f.Unusable) < before
}

// Encode is the file as it is stored, less its unusable entries: other releases
// refuse a file that has one.
func (f *File) Encode() ([]byte, error) {
	format := Format()
	format.FirstUnnumbered = f.unnumbered

	return encode(format, f.Tokens, nil)
}

func encode(format fileformat.Format, tokens []Entry, unusable []Unusable) ([]byte, error) {
	entries := make([]any, 0, len(tokens)+len(unusable))
	for _, entry := range tokens {
		entries = append(entries, entry)
	}
	for _, entry := range unusable {
		entries = append(entries, entry.raw)
	}
	raw, err := format.Encode(map[string]any{"tokens": entries})
	if err != nil {
		return nil, fmt.Errorf("encode the token file: %w", err)
	}

	return raw, nil
}

// Narrow is the token file raw, less the tokens that by does not have and each
// with the narrower of its two scopes, and the names of those only by has and of
// raw's unusable entries, which are left out too.
func Narrow(raw, by []byte) ([]byte, []string, error) {
	file, err := ParseOtherRelease(raw)
	if err != nil {
		return nil, nil, err
	}
	other, err := ParseOtherRelease(by)
	if err != nil {
		return nil, nil, err
	}
	allowed := make(map[string]string, len(other.Tokens))
	for _, entry := range other.Tokens {
		if held, ok := allowed[entry.SHA256]; !ok || scopeRank(entry.Scope) < scopeRank(held) {
			allowed[entry.SHA256] = entry.Scope
		}
	}
	file.Tokens = slices.DeleteFunc(file.Tokens, func(entry Entry) bool { return allowed[entry.SHA256] == "" })
	mine := make(map[string]bool, len(file.Tokens))
	for i, entry := range file.Tokens {
		mine[entry.SHA256] = true
		if scope := allowed[entry.SHA256]; scopeRank(scope) < scopeRank(entry.Scope) {
			file.Tokens[i].Scope = scope
		}
	}
	var missing []string
	for _, entry := range file.Unusable {
		missing = append(missing, entry.String())
	}
	for _, entry := range other.Tokens {
		if !mine[entry.SHA256] {
			missing = append(missing, entry.Name)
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
