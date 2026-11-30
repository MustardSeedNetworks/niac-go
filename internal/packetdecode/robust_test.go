package packetdecode_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/gopacket/gopacket/layers"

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
			packetdecode.Enrich(out, raw[:n], layers.LinkTypeEthernet)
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
			packetdecode.Enrich(out, mutated, layers.LinkTypeEthernet)
			if tree, ok := out["tree"].([]packetdecode.Node); ok {
				checkRanges(t, tree, len(mutated))
			}
		}
	}
}

// fuzzLinks are the link types FuzzEnrich drives each input through: every
// one the dissector reads, and one it does not, which must still be bounded.
func fuzzLinks() []layers.LinkType {
	return []layers.LinkType{
		layers.LinkTypeEthernet,
		layers.LinkTypeNull,
		layers.LinkTypeLoop,
		layers.LinkTypeLinuxSLL,
		layers.LinkTypeLinuxSLL2,
		layers.LinkTypeRaw,
		layers.LinkTypeIPv4,
		layers.LinkTypeIPv6,
		layers.LinkTypeIEEE802_11,
	}
}

func FuzzEnrich(f *testing.F) {
	links := fuzzLinks()
	for _, name := range fixtureNames() {
		f.Add(uint8(0), frameBytes(f, name))
	}
	for _, frame := range craftedFrames() {
		f.Add(uint8(0), frame)
	}
	for _, lf := range linkFrames() {
		f.Add(uint8(slices.Index(links, lf.link)), lf.frame)
	}
	f.Fuzz(func(t *testing.T, link uint8, frame []byte) {
		out := map[string]any{"protocol": "Unknown", "summary": ""}
		packetdecode.Enrich(out, frame, links[int(link)%len(links)])
		assertBounded(t, out, len(frame))
	})
}

const (
	nodeBudget = 512
	infoCap    = 256 + len("\u2026")
)

func countNodes(nodes []packetdecode.Node) int {
	total := len(nodes)
	for _, n := range nodes {
		total += countNodes(n.Children)
	}

	return total
}

// assertBounded checks what the limits promise for any input: a bounded tree
// of in-range nodes and a bounded Info string.
func assertBounded(t testing.TB, out map[string]any, size int) {
	t.Helper()
	if tree, ok := out["tree"].([]packetdecode.Node); ok {
		checkRanges(t, tree, size)
		if n := countNodes(tree); n > nodeBudget {
			t.Fatalf("tree has %d nodes, budget %d", n, nodeBudget)
		}
	}
	if info, _ := out["summary"].(string); len(info) > infoCap {
		t.Fatalf("summary is %d bytes, cap %d", len(info), infoCap)
	}
}

func dnsMessage(questions int, declared uint16, name []byte) []byte {
	msg := []byte{0x12, 0x34, 0x01, 0x00, byte(declared >> 8), byte(declared), 0, 0, 0, 0, 0, 0}
	for range questions {
		msg = append(msg, name...)
		msg = append(msg, 0, 1, 0, 1)
	}

	return msg
}

func ethFrame(etherType uint16, payload []byte) []byte {
	frame := []byte{0x01, 0x80, 0xc2, 0, 0, 0x0e, 0x02, 0, 0, 0, 0, 0x02, byte(etherType >> 8), byte(etherType)}

	return append(frame, payload...)
}

// craftedFrames are the hostile shapes the limits exist for.
func craftedFrames() map[string][]byte {
	longName := append([]byte{60}, make([]byte, 60)...)
	for i := 1; i <= 60; i++ {
		longName[i] = 'a'
	}
	longName = append(longName, 0)

	var nest []byte
	for range 3000 {
		nest = append(nest, 0x30, 0x82, 0xff, 0xff)
	}
	var tinyTLVs []byte
	for range 3000 {
		tinyTLVs = append(tinyTLVs, 0x0a, 0x00)
	}
	cdpPDU := []byte{0xaa, 0xaa, 0x03, 0, 0, 0x0c, 0x20, 0x00, 2, 180, 0, 0, 0x00, 0x01, 0xff, 0xff, 'x'}
	cdpFrame := append([]byte{0x01, 0, 0x0c, 0xcc, 0xcc, 0xcc, 0x02, 0, 0, 0, 0, 0x0a, 0, byte(len(cdpPDU))}, cdpPDU...)

	return map[string][]byte{
		"dns pointer loop":      udpFrame(50002, 53, append(dnsMessage(0, 1, nil), 0xc0, 0x0c, 0, 1, 0, 1)),
		"dns 10k questions":     udpFrame(50002, 53, dnsMessage(100, 10000, []byte{1, 'a', 0})),
		"dns long info":         udpFrame(50002, 53, dnsMessage(64, 64, longName)),
		"snmp deep nesting":     udpFrame(50000, 161, nest),
		"snmp huge length":      udpFrame(50000, 161, []byte{0x30, 0x84, 0xff, 0xff, 0xff, 0xff, 0x02, 0x01, 0x01}),
		"lldp thousands of tlv": ethFrame(0x88cc, tinyTLVs),
		"cdp length past end":   cdpFrame,
	}
}

func TestCraftedFramesAreBounded(t *testing.T) {
	tests := []struct {
		name          string
		wantTruncated bool
		wantMalformed bool
	}{
		{"dns pointer loop", false, true},
		{"dns 10k questions", true, false},
		{"dns long info", false, false},
		{"snmp deep nesting", false, true},
		{"snmp huge length", false, true},
		{"lldp thousands of tlv", true, false},
		{"cdp length past end", false, true},
	}
	frames := craftedFrames()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame := frames[tt.name]
			out := decode(t, frame)
			assertBounded(t, out, len(frame))
			tree := treeOf(t, out)
			if n, ok := find(tree, "_ws.expert"); ok != tt.wantTruncated ||
				ok && n.Label != "[Dissection truncated: node budget reached]" {
				t.Errorf("truncated marker present = %v (%q), want %v", ok, n.Label, tt.wantTruncated)
			}
			if _, ok := find(tree, "_ws.malformed"); ok != tt.wantMalformed {
				t.Errorf("malformed marker present = %v, want %v", ok, tt.wantMalformed)
			}
		})
	}
}

func TestDNSInfoIsCappedWithEllipsis(t *testing.T) {
	out := decode(t, craftedFrames()["dns long info"])
	info, _ := out["summary"].(string)
	if len(info) <= 256 || !strings.HasSuffix(info, "\u2026") {
		t.Errorf("info = %d bytes %q, want a cut string ending in an ellipsis", len(info), info[len(info)-8:])
	}
}

func TestNodeBudgetCutsAnOversizedTree(t *testing.T) {
	// 128 TLVs at 2-3 nodes each is under the budget by TLV count alone; the
	// central budget is what guarantees the bound, so check the marker and the
	// count on a frame that reaches it.
	var payload []byte
	for range 200 {
		payload = append(payload, 0x0a, 0x01, 'x') // System Name, one byte
	}
	out := decode(t, ethFrame(0x88cc, payload))
	assertBounded(t, out, len(payload)+14)
	if _, ok := find(treeOf(t, out), "_ws.expert"); !ok {
		t.Error("no truncation marker on a 200-TLV frame")
	}
}
