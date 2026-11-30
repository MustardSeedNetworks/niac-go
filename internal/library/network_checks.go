package library

import (
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// networkChecks remembers what loading each networks/ file found, so a list
// only loads a file again when something its verdict depends on has changed.
//
// Loading is the whole cost of a list: a saved copy of a scenario pack is
// several megabytes and takes the strict loader about a second, and the list
// used to load every file on every request. With a few copies saved, one list
// outran the API write timeout, the browser retried, and each retry loaded
// everything again beside the first (#3207).
//
// mu is held for a whole list rather than per file: concurrent lists of a
// library that has not been checked yet then wait for one pass instead of each
// running their own, and the late arrivals find every row ready.
type networkChecks struct {
	mu      sync.Mutex
	entries map[string]cachedNetworkCheck
	// loads counts the files a list has had to load, which is what the
	// cache exists to keep down.
	loads int
}

// cachedNetworkCheck is one file's verdict and what it was reached against.
// The cache is keyed on stat rather than told about writes, so it stays right
// whoever changes the file: this daemon, a second Library over the same root,
// or an operator's editor.
type cachedNetworkCheck struct {
	size    int64
	modTime time.Time
	// walks fingerprints the library's walks/ tree, which a network names
	// its captures from (include_path: ../walks).
	walks uint64
	// siblings fingerprints the rest of networks/. Only a file whose verdict
	// can depend on another one is held to it: one that declares segments,
	// or one the loader refused, since the refusal may be a segment file it
	// could not find.
	siblings uint64
	check    networkCheck
}

// dependsOnSiblings reports whether check can change when another networks/
// file does.
func (c networkCheck) dependsOnSiblings() bool { return c.segments || c.problem != "" }

// networkStamps holds the fingerprints a cached verdict is compared against,
// computed once per list.
type networkStamps struct {
	walks    uint64
	siblings uint64
}

// lookup returns the cached verdict for filename when nothing it depends on
// has changed since it was reached.
func (n *networkChecks) lookup(filename string, info fs.FileInfo, stamps networkStamps) (networkCheck, bool) {
	cached, ok := n.entries[filename]
	if !ok || cached.size != info.Size() || !cached.modTime.Equal(info.ModTime()) || cached.walks != stamps.walks {
		return networkCheck{}, false
	}
	if cached.check.dependsOnSiblings() && cached.siblings != stamps.siblings {
		return networkCheck{}, false
	}
	return cached.check, true
}

func (n *networkChecks) store(filename string, info fs.FileInfo, stamps networkStamps, check networkCheck) {
	if n.entries == nil {
		n.entries = make(map[string]cachedNetworkCheck)
	}
	n.entries[filename] = cachedNetworkCheck{
		size:     info.Size(),
		modTime:  info.ModTime(),
		walks:    stamps.walks,
		siblings: stamps.siblings,
		check:    check,
	}
}

// forgetMissing drops the verdicts of files that are no longer in networks/.
func (n *networkChecks) forgetMissing(present map[string]os.FileInfo) {
	for filename := range n.entries {
		if _, ok := present[filename]; !ok {
			delete(n.entries, filename)
		}
	}
}

// siblingsStamp fingerprints the networks/ files by name, size and
// modification time.
func siblingsStamp(infos map[string]os.FileInfo, names []string) uint64 {
	h := fnv.New64a()
	for _, name := range names {
		info := infos[name]
		writeStampEntry(h, name, info.Size(), info.ModTime())
	}
	return h.Sum64()
}

// walksStamp fingerprints the walks/ tree the same way. A walk that cannot be
// read is left out, which is what the loader will also find.
func walksStamp(dir string) uint64 {
	h := fnv.New64a()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				writeStampEntry(h, path, info.Size(), info.ModTime())
			}
		}
		return nil
	})
	return h.Sum64()
}

func writeStampEntry(w io.Writer, name string, size int64, modTime time.Time) {
	_, _ = fmt.Fprintf(w, "%s\x00%d\x00%d\n", name, size, modTime.UnixNano())
}
