// SPDX-License-Identifier: BUSL-1.1

//go:build !race

// The largest pack takes minutes to generate under the race detector, which has
// nothing to add to a time limit.

package library_test

import (
	"cmp"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// A shipped pack is generated once: later reads only copy it, and a caller that
// changes its copy changes nobody else's. The first limit is wide enough for a
// busy runner; the rest are measured against the first read.
func TestLargestPackIsGeneratedOnce(t *testing.T) {
	largest := slices.MaxFunc(scenario.Packs(), func(a, b scenario.Pack) int {
		return cmp.Compare(a.Manifest.DeviceCount, b.Manifest.DeviceCount)
	})
	var examples library.Examples
	read := func() []byte {
		t.Helper()
		data, err := examples.Content(largest.ID)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	start := time.Now()
	document := read()
	first := time.Since(start)
	t.Logf("%s: %d bytes in %v", largest.ID, len(document), first)
	if first > time.Minute {
		t.Errorf("the first read took %v", first)
	}

	document[0] = '#'
	start = time.Now()
	for range 10 {
		if again := read(); again[0] == '#' {
			t.Fatal("a caller's change reached the next caller")
		}
	}
	if ten := time.Since(start); ten > first {
		t.Errorf("ten more reads took %v, the first %v: the pack was generated again", ten, first)
	}
}
