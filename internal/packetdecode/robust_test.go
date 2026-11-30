package packetdecode_test

import (
	"math/rand/v2"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

// checkRanges asserts that no node points outside the frame, however mangled
// the frame was; the hex pane indexes into the bytes with these.
func checkRanges(t testing.TB, nodes []packetdecode.Node, size int) {
	t.Helper()
	for _, n := range nodes {
		if n.Start < 0 || n.End < n.Start || n.End > size {
			t.Fatalf("node %q (%s) spans [%d:%d] in a %d-byte frame", n.Label, n.Field, n.Start, n.End, size)
		}
		checkRanges(t, n.Children, size)
	}
}

// Every layer of every fixture frame must sit inside the frame, follow its
// predecessor, and contain its own fields.
func TestTreeRangesAreConsistent(t *testing.T) {
	for _, name := range fixtureNames() {
		t.Run(name, func(t *testing.T) {
			raw := frameBytes(t, name)
			tree := treeOf(t, decode(t, raw))
			checkRanges(t, tree, len(raw))

			prevEnd := 0
			for _, layer := range tree {
				if layer.Start < prevEnd {
					t.Errorf(
						"layer %s starts at %d, before the previous layer ended at %d",
						layer.Field,
						layer.Start,
						prevEnd,
					)
				}
				prevEnd = layer.End
				for _, c := range layer.Children {
					if c.Start < layer.Start || c.End > layer.End {
						t.Errorf("%s [%d:%d] escapes its layer %s [%d:%d]", c.Field, c.Start, c.End, layer.Field,
							layer.Start, layer.End)
					}
				}
			}
		})
	}
}

// Truncating a frame at every length, and corrupting it at random, must never
// panic and never produce a range outside the bytes that remain. A capture is
// untrusted input.
func TestTruncatedFramesNeverPanic(t *testing.T) {
	for _, name := range fixtureNames() {
		raw := frameBytes(t, name)
		for n := range len(raw) + 1 {
			out := map[string]any{"protocol": "Unknown", "summary": ""}
			packetdecode.Enrich(out, raw[:n])
			if tree, ok := out["tree"].([]packetdecode.Node); ok {
				checkRanges(t, tree, n)
			}
		}
	}
}

func TestTruncatedControlProtocolsAreMarkedMalformed(t *testing.T) {
	// Cut inside the first TLV of each: the header parsed, the TLV did not.
	tests := []struct {
		frame string
		cut   int
	}{
		{"lldp", 20},
		{"cdp", 30},
		{"stp", 40},
		{"snmpGet", 60},
		{"dnsQuery", 60},
	}
	for _, tt := range tests {
		t.Run(tt.frame, func(t *testing.T) {
			raw := frameBytes(t, tt.frame)[:tt.cut]
			out := decode(t, raw)
			tree := treeOf(t, out)
			if _, bad := find(tree, "_ws.malformed"); !bad {
				t.Errorf("a %s frame cut at %d is not marked malformed: %v", tt.frame, tt.cut, layerFields(tree))
			}
			checkRanges(t, tree, len(raw))
		})
	}
}

func TestMutatedFramesNeverPanic(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x4e494143, 2026))
	for _, name := range fixtureNames() {
		raw := frameBytes(t, name)
		for range 3000 {
			mutated := append([]byte(nil), raw...)
			for range 1 + rng.IntN(4) {
				mutated[rng.IntN(len(mutated))] = byte(rng.IntN(256))
			}
			if rng.IntN(4) == 0 {
				mutated = mutated[:rng.IntN(len(mutated)+1)]
			}
			out := map[string]any{"protocol": "Unknown", "summary": ""}
			packetdecode.Enrich(out, mutated)
			if tree, ok := out["tree"].([]packetdecode.Node); ok {
				checkRanges(t, tree, len(mutated))
			}
		}
	}
}

func FuzzEnrich(f *testing.F) {
	for _, name := range fixtureNames() {
		f.Add(frameBytes(f, name))
	}
	f.Fuzz(func(t *testing.T, frame []byte) {
		out := map[string]any{"protocol": "Unknown", "summary": ""}
		packetdecode.Enrich(out, frame)
		if tree, ok := out["tree"].([]packetdecode.Node); ok {
			checkRanges(t, tree, len(frame))
		}
	})
}
