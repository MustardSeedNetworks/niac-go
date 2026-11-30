package packetdecode

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// Sizes and bases the field readers need; named so the dissectors read as the
// protocol specs do rather than as offset arithmetic.
const (
	byteBits   = 8
	hexPerByte = 2
	macLen     = 6
	ipv6Len    = 16
	u16Len     = 2
	u32Len     = 4
	decimal    = 10
	hexBase    = 16
	nibbleBits = 4
	bitsPerU32 = 32

	// The halves of a byte that share one, as IP version and header length do.
	highNibble = 0xf0
	lowNibble  = 0x0f

	maxFieldSize = 1<<31 - 1
)

// span is a run of frame bytes together with where it sits in the frame, so a
// node built from it carries the offsets the hex pane highlights.
type span struct {
	b          []byte
	start, end int
}

// num reads the span as a big-endian unsigned integer.
func (s span) num() uint64 {
	var v uint64
	for _, b := range s.b {
		v = v<<byteBits | uint64(b)
	}

	return v
}

// size reads the span as a length. Values beyond what any frame can hold are
// clamped, so a hostile length field fails the bounds check instead of
// wrapping negative.
func (s span) size() int {
	v := s.num()
	if v > maxFieldSize {
		return maxFieldSize
	}

	return int(v)
}

func (s span) dec() string { return strconv.FormatUint(s.num(), decimal) }

// hex renders 0x followed by two digits per byte, the form Wireshark shows for
// checksums and flag bytes.
func (s span) hex() string { return "0x" + hexDigits(s.num(), len(s.b)*hexPerByte) }

func hexDigits(v uint64, width int) string {
	h := strconv.FormatUint(v, hexBase)
	if pad := width - len(h); pad > 0 {
		h = strings.Repeat("0", pad) + h
	}

	return h
}

func (s span) mac() string { return net.HardwareAddr(s.b).String() }

// ip4 and ip6 return "" for a span of the wrong size rather than panicking on
// the array conversion; a short read never reaches a node anyway.
func (s span) ip4() string {
	if len(s.b) != ipv4Len {
		return ""
	}

	return netip.AddrFrom4([ipv4Len]byte(s.b)).String()
}

func (s span) ip6() string {
	if len(s.b) != ipv6Len {
		return ""
	}

	return netip.AddrFrom16([ipv6Len]byte(s.b)).String()
}

func (s span) node(field, label, value string) Node {
	return Node{Label: label, Field: field, Value: value, Start: s.start, End: s.end}
}

// last narrows a span to its final n bytes, for a field Wireshark places in
// the low byte of a wider read (the TCP flag bits).
func (s span) last(n int) span {
	if n >= len(s.b) {
		return s
	}

	return span{b: s.b[len(s.b)-n:], start: s.end - n, end: s.end}
}

// first narrows a span to its leading n bytes.
func (s span) first(n int) span {
	if n >= len(s.b) {
		return s
	}

	return span{b: s.b[:n], start: s.start, end: s.start + n}
}

// join covers two adjacent spans, for bit fields that straddle byte reads.
func join(a, b span) span {
	if a.end != b.start || len(a.b) == 0 {
		return a
	}

	return span{b: a.b[:len(a.b)+len(b.b)], start: a.start, end: b.end}
}

func numNode(s span, field, name string) Node {
	v := s.dec()

	return s.node(field, name+": "+v, v)
}

func hexNode(s span, field, name string) Node {
	v := s.hex()

	return s.node(field, name+": "+v, v)
}

func macNode(s span, field, name string) Node {
	v := s.mac()

	return s.node(field, name+": "+v, v)
}

func ip4Node(s span, field, name string) Node {
	v := s.ip4()

	return s.node(field, name+": "+v, v)
}

func ip6Node(s span, field, name string) Node {
	v := s.ip6()

	return s.node(field, name+": "+v, v)
}

func textNode(s span, field, name string) Node {
	v := clip(s.b)

	return s.node(field, name+": "+v, v)
}

// derivedNode is a value the dissector computed rather than read; Start == End
// tells the UI there are no bytes to highlight.
func derivedNode(at int, field, label, value string) Node {
	return Node{Label: label, Field: field, Value: value, Start: at, End: at}
}

func group(label, field string, start, end int, kids ...Node) Node {
	return Node{Label: label, Field: field, Start: start, End: end, Children: kids}
}

// named renders Wireshark's "Name (value)" form, or the bare value when the
// dissector has no name for it.
func named(name, value string) string {
	if name == "" {
		return value
	}

	return name + " (" + value + ")"
}

// bitPattern draws a field's bits in Wireshark's dotted form: the field's own
// bits as 0/1, every other bit of the width as a dot, grouped by nibble.
func bitPattern(value, mask uint64, width int) string {
	var sb strings.Builder
	for i := width - 1; i >= 0; i-- {
		bit := uint64(1) << i
		switch {
		case mask&bit == 0:
			sb.WriteByte('.')
		case value&bit != 0:
			sb.WriteByte('1')
		default:
			sb.WriteByte('0')
		}
		if i%nibbleBits == 0 && i > 0 {
			sb.WriteByte(' ')
		}
	}

	return sb.String()
}

// reader walks a frame region front to back. A read past the limit flips short
// and yields empty spans, so a dissector reads its whole fixed header and tests
// short once instead of bounds-checking every field.
type reader struct {
	buf   []byte
	pos   int
	limit int
	short bool
}

func newReader(buf []byte, pos, limit int) *reader {
	limit = min(limit, len(buf))

	return &reader{buf: buf, pos: pos, limit: limit, short: pos < 0 || pos > limit}
}

func (r *reader) take(n int) span {
	if r.short || n < 0 || n > r.limit-r.pos {
		r.short = true

		return span{start: r.pos, end: r.pos}
	}
	s := span{b: r.buf[r.pos : r.pos+n], start: r.pos, end: r.pos + n}
	r.pos += n

	return s
}

func (r *reader) left() int { return r.limit - r.pos }

func (r *reader) u8() span  { return r.take(1) }
func (r *reader) u16() span { return r.take(u16Len) }
func (r *reader) u32() span { return r.take(u32Len) }
func (r *reader) mac() span { return r.take(macLen) }
func (r *reader) ip4() span { return r.take(ipv4Len) }
func (r *reader) ip6() span { return r.take(ipv6Len) }
func (r *reader) rest() span {
	if r.short {
		return span{start: r.pos, end: r.pos}
	}

	return r.take(r.left())
}
