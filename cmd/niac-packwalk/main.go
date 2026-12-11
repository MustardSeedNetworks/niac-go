// Command niac-packwalk prepares the walks the shipped scenario packs replay,
// from the recordings in a niac-demo-catalog checkout, into
// internal/packwalks/walks.
//
// A pack walk is the recording's own MIB content with nothing the pack authors
// and nothing that must not ship: the system group, interfaces, addresses,
// neighbours, inventory, SNMP security tables and process arguments are cut,
// then what remains goes through the same sanitizer `niac sanitize` uses and
// must pass its check. Each source names its recording by the SHA-256 of the
// file as the catalog stores it, so a walk is reproducible from exactly the
// bytes it was prepared from. Run it again whenever a source or the cut list
// changes:
//
//	go run ./cmd/niac-packwalk -catalog ../niac-demo-catalog
package main

import (
	"bytes"
	"cmp"
	"compress/bzip2"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/niac-go/internal/sanitize"
)

const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2

	defaultOut = "internal/packwalks/walks"
	walkMode   = 0o644
	// maxRecordingBytes bounds an expanded recording. The largest source a pack
	// uses is well under 4 MiB; a decompression bomb is not.
	maxRecordingBytes = 64 << 20
	// sanitizedCapture ends every walk's device line: the walk is device data
	// with everything identifying removed, not a copy of its recording.
	sanitizedCapture = "sanitized capture"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("niac-packwalk", flag.ContinueOnError)
	flags.SetOutput(stderr)
	catalog := flags.String("catalog", "", "niac-demo-catalog checkout to read recordings from (required)")
	out := flags.String("out", defaultOut, "directory to write the prepared walks to")
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}
	if *catalog == "" || flags.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, "usage: niac-packwalk -catalog <niac-demo-catalog checkout> [-out dir]")
		return exitUsage
	}

	walks, err := os.OpenRoot(filepath.Join(*catalog, "walks"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "open catalog: %v\n", err)
		return exitFailed
	}
	defer func() { _ = walks.Close() }()
	located, err := locate(walks, sources())
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n", err)
		return exitFailed
	}

	failed := false
	for _, source := range sources() {
		if prepareErr := prepareOne(walks, located[source.recording], *out, source); prepareErr != nil {
			_, _ = fmt.Fprintf(stderr, "%s: %v\n", source.name, prepareErr)
			failed = true
			continue
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", filepath.Join(*out, source.name))
	}
	if failed {
		return exitFailed
	}
	return exitOK
}

func prepareOne(walks *os.Root, name, out string, source packSource) error {
	recording, err := readRecording(walks, name)
	if err != nil {
		return err
	}
	walk, err := prepare(recording, source)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, source.name), walk, walkMode)
}

func readRecording(walks *os.Root, name string) ([]byte, error) {
	file, err := walks.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open recording: %w", err)
	}
	defer func() { _ = file.Close() }()

	var reader io.Reader = file
	if strings.HasSuffix(name, ".bz2") {
		reader = bzip2.NewReader(file)
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxRecordingBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read recording: %w", err)
	}
	if len(data) > maxRecordingBytes {
		return nil, errRecordingTooLarge
	}
	return data, nil
}

var (
	errRecordingTooLarge = errors.New("recording expands past the size bound")
	errNotSafe           = errors.New("prepared walk is not safe to ship")
	errEmptyAfterCut     = errors.New("nothing of the recording is left once the authored subtrees are cut")
)

// prepare cuts what the pack authors and what must not ship, sanitizes the
// rest and refuses a result the sanitizer's own check would not pass.
func prepare(recording []byte, source packSource) ([]byte, error) {
	entries, err := snmp.ParseWalkContent(recording)
	if err != nil {
		return nil, fmt.Errorf("parse recording: %w", err)
	}
	cut := append(append([]string(nil), packwalks.Cuts()...), source.cuts...)
	kept := entries[:0]
	for _, entry := range entries {
		if !underAny(entry.OID, cut) && (len(source.keep) == 0 || underAny(entry.OID, source.keep)) {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		return nil, errEmptyAfterCut
	}

	sanitized, _, err := sanitize.Content(
		rename(snmp.FormatWalkEntries(kept), source.renames), sanitize.NewMapping(), sanitize.DefaultOptions(),
	)
	if err != nil {
		return nil, fmt.Errorf("sanitize: %w", err)
	}

	var walk bytes.Buffer
	walk.WriteString("# Source: captured\n")
	_, _ = fmt.Fprintf(&walk, "# Device: %s, %s\n", source.device, sanitizedCapture)
	walk.Write(sanitized)
	if findings := sanitize.Check(walk.Bytes()); len(findings) > 0 {
		return nil, fmt.Errorf("%w: %s", errNotSafe, findings[0])
	}
	if findings := packwalks.Findings(walk.Bytes()); len(findings) > 0 {
		return nil, fmt.Errorf("%w: %s", errNotSafe, findings[0])
	}
	return walk.Bytes(), nil
}

// rename applies renames to the value side of every line, longest name first
// so a name that prefixes another cannot claim part of it.
func rename(walk []byte, renames map[string]string) []byte {
	if len(renames) == 0 {
		return walk
	}
	names := slices.SortedFunc(maps.Keys(renames), func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
	})
	var pairs []string
	for _, name := range names {
		pairs = append(pairs, name, renames[name])
	}
	replacer := strings.NewReplacer(pairs...)

	lines := strings.SplitAfter(string(walk), "\n")
	for i, line := range lines {
		if oid, value, found := strings.Cut(line, " = "); found {
			lines[i] = oid + " = " + replacer.Replace(value)
		}
	}
	return []byte(strings.Join(lines, ""))
}

// underAny reports whether oid is one of roots or inside one.
func underAny(oid string, roots []string) bool {
	oid = strings.TrimPrefix(oid, ".")
	for _, root := range roots {
		if oid == root || strings.HasPrefix(oid, root+".") {
			return true
		}
	}
	return false
}
