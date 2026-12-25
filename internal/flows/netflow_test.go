package flows_test

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/flows"
)

// message is what a collector reads out of one datagram, using only the
// templates it was sent.
type message struct {
	version, count uint16
	uptime         uint32
	seconds        uint32
	sequence       uint32
	domain         uint32
	flows          []map[uint16][]byte
}

type collector struct {
	t         *testing.T
	templates map[uint16][][2]uint16
}

func (c *collector) read(data []byte) message {
	c.t.Helper()
	order := binary.BigEndian
	m := message{version: order.Uint16(data), count: order.Uint16(data[2:])}
	body, templateSet := data[20:], uint16(0)
	if m.version == 10 {
		if int(m.count) != len(data) {
			c.t.Fatalf("message says %d octets, has %d", m.count, len(data))
		}
		m.seconds, m.sequence, m.domain = order.Uint32(data[4:]), order.Uint32(data[8:]), order.Uint32(data[12:])
		body, templateSet = data[16:], 2
	} else {
		m.uptime, m.seconds = order.Uint32(data[4:]), order.Uint32(data[8:])
		m.sequence, m.domain = order.Uint32(data[12:]), order.Uint32(data[16:])
	}
	for len(body) > 0 {
		id, length := order.Uint16(body), int(order.Uint16(body[2:]))
		if length%4 != 0 {
			c.t.Fatalf("set of %d octets is not aligned", length)
		}
		set := body[4:length]
		body = body[length:]
		if id == templateSet {
			c.learn(set)
			continue
		}
		m.flows = append(m.flows, c.records(id, set)...)
	}
	return m
}

func (c *collector) learn(set []byte) {
	order := binary.BigEndian
	for len(set) >= 4 {
		id, count := order.Uint16(set), int(order.Uint16(set[2:]))
		set = set[4:]
		c.templates[id] = nil
		for range count {
			c.templates[id] = append(c.templates[id], [2]uint16{order.Uint16(set), order.Uint16(set[2:])})
			set = set[4:]
		}
	}
}

func (c *collector) records(id uint16, set []byte) []map[uint16][]byte {
	c.t.Helper()
	template, known := c.templates[id]
	if !known {
		c.t.Fatalf("data for template %d before the template", id)
	}
	size := 0
	for _, field := range template {
		size += int(field[1])
	}
	var records []map[uint16][]byte
	for len(set) >= size {
		record := make(map[uint16][]byte)
		for _, field := range template {
			record[field[0]] = set[:field[1]]
			set = set[field[1]:]
		}
		records = append(records, record)
	}
	return records
}

func number(value []byte) uint64 {
	var result uint64
	for _, octet := range value {
		result = result<<8 | uint64(octet)
	}
	return result
}

func decoded(record map[uint16][]byte) flows.Flow {
	source, destination := record[8], record[12]
	if source == nil {
		source, destination = record[27], record[28]
	}
	from, _ := netip.AddrFromSlice(source)
	to, _ := netip.AddrFromSlice(destination)
	return flows.Flow{
		Source: from, Destination: to,
		SourcePort: uint16(number(record[7])), DestinationPort: uint16(number(record[11])),
		Protocol: uint8(number(record[4])), TCPFlags: uint8(number(record[6])),
		Input: uint32(number(record[10])), Output: uint32(number(record[14])),
		Packets: number(record[2]), Octets: number(record[1]),
	}
}

func exportedFlows(count int) []flows.Flow {
	return flows.Split(flows.Device{Name: "edge-1"}, []flows.Port{
		{
			Index: 1, InOctets: 9e11, InPackets: 1e9, InUnicast: 1e9, OutOctets: 5e6,
			Hosts: addresses("10.0.0.5", "fd00::5"),
		},
		{
			Index: 70000, InOctets: 9e11, InPackets: 1e9, InUnicast: 1e9, OutOctets: 5e6,
			Hosts: addresses("10.1.0.5", "fd00:1::5"),
		},
	}, count)
}

func testInterval(uptime time.Duration) flows.Interval {
	end := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	return flows.Interval{Boot: end.Add(-uptime), Start: end.Add(-time.Minute), End: end}
}

func TestACollectorReadsEveryFlowBack(t *testing.T) {
	for format, version := range map[flows.Format]uint16{flows.NetFlow9: 9, flows.IPFIX: 10} {
		for _, count := range []int{1, 21, 600} {
			sent := exportedFlows(count)
			got := readBack(t, format, version, sent)
			// IPv4 goes first; within a family the order stays.
			want := slices.Clone(sent)
			slices.SortStableFunc(want, func(a, b flows.Flow) int {
				return a.Source.BitLen() - b.Source.BitLen()
			})
			if !slices.Equal(got, want) {
				t.Errorf("version %d: read %d flows back, not the %d sent", version, len(got), len(want))
			}
		}
	}
}

// Where a datagram changes from IPv4 to IPv6 flows, two sets are padded.
func TestNoDatagramIsTooLong(t *testing.T) {
	for format, version := range map[flows.Format]uint16{flows.NetFlow9: 9, flows.IPFIX: 10} {
		for ipv4 := range 121 {
			sent := slices.Concat(
				slices.Repeat([]flows.Flow{testFlow("10.0.0.5", "10.1.0.5")}, ipv4),
				slices.Repeat([]flows.Flow{testFlow("fd00::5", "fd00:1::5")}, 121-ipv4),
			)
			if got := readBack(t, format, version, sent); !slices.Equal(got, sent) {
				t.Fatalf("version %d, %d IPv4 flows: read %d back, sent %d", version, ipv4, len(got), len(sent))
			}
		}
	}
}

func TestAFlowBetweenFamiliesIsLeftOut(t *testing.T) {
	good := []flows.Flow{testFlow("10.0.0.5", "10.1.0.5"), testFlow("fd00::5", "fd00:1::5")}
	bad := []flows.Flow{testFlow("10.0.0.5", "fd00:1::5"), testFlow("fd00::5", "10.1.0.5"), {Packets: 1}}
	for format, version := range map[flows.Format]uint16{flows.NetFlow9: 9, flows.IPFIX: 10} {
		if got := readBack(t, format, version, slices.Concat(bad, good, bad)); !slices.Equal(got, good) {
			t.Errorf("version %d: read %+v", version, got)
		}
		if got := flows.NewEncoder(format, 1).Encode(bad, testInterval(time.Hour)); len(got) != 0 {
			t.Errorf("version %d: %d datagrams without a flow", version, len(got))
		}
	}
}

func testFlow(source, destination string) flows.Flow {
	return flows.Flow{
		Source: netip.MustParseAddr(source), Destination: netip.MustParseAddr(destination),
		Protocol: 6, SourcePort: 50000, DestinationPort: 443, Input: 1, Output: 2, Packets: 3, Octets: 3000,
	}
}

func readBack(t *testing.T, format flows.Format, version uint16, sent []flows.Flow) []flows.Flow {
	t.Helper()
	interval := testInterval(time.Hour)
	reader := &collector{t: t, templates: make(map[uint16][][2]uint16)}
	var got []flows.Flow
	for _, datagram := range flows.NewEncoder(format, 42).Encode(sent, interval) {
		data := datagram.Data
		if len(data) > 1400 {
			t.Fatalf("version %d: datagram of %d octets", version, len(data))
		}
		m := reader.read(data)
		if datagram.Flows != len(m.flows) {
			t.Fatalf("version %d: %d flows in a datagram said to have %d", version, len(m.flows), datagram.Flows)
		}
		if m.version != version || m.domain != 42 || int64(m.seconds) != interval.End.Unix() {
			t.Fatalf("header %+v", m)
		}
		for _, record := range m.flows {
			got = append(got, decoded(record))
		}
	}
	return got
}

// A collector finds lost datagrams by the sequence: NetFlow v9 numbers the
// datagrams, IPFIX says how many flows came before.
func TestTheSequenceGoesOnAcrossIntervals(t *testing.T) {
	for _, format := range []flows.Format{flows.NetFlow9, flows.IPFIX} {
		encoder := flows.NewEncoder(format, 1)
		reader := &collector{t: t, templates: make(map[uint16][][2]uint16)}
		var want uint32
		for range 3 {
			for _, datagram := range encoder.Encode(exportedFlows(100), testInterval(time.Hour)) {
				m := reader.read(datagram.Data)
				if m.sequence != want {
					t.Fatalf("format %d: sequence %d, want %d", format, m.sequence, want)
				}
				if format == flows.IPFIX {
					want += uint32(len(m.flows))
				} else {
					want++
				}
			}
		}
	}
}

// A collector that missed an interval, templates included, reads the next one.
func TestEveryIntervalBringsItsTemplates(t *testing.T) {
	for _, format := range []flows.Format{flows.NetFlow9, flows.IPFIX} {
		encoder := flows.NewEncoder(format, 1)
		encoder.Encode(exportedFlows(100), testInterval(time.Hour))
		reader := &collector{t: t, templates: make(map[uint16][][2]uint16)}
		read := 0
		for _, datagram := range encoder.Encode(exportedFlows(100), testInterval(time.Hour)) {
			read += len(reader.read(datagram.Data).flows)
		}
		if read != 100 {
			t.Errorf("format %d: read %d flows, want 100", format, read)
		}
	}
}

func TestTimesFollowTheDevice(t *testing.T) {
	const wrap = 1 << 32 * time.Millisecond
	for _, uptime := range []time.Duration{time.Hour, wrap + 30*time.Second} {
		interval := testInterval(uptime)
		reader := &collector{t: t, templates: make(map[uint16][][2]uint16)}
		m := reader.read(flows.NewEncoder(flows.NetFlow9, 1).Encode(exportedFlows(1), interval)[0].Data)
		first, last := uint32(number(m.flows[0][22])), uint32(number(m.flows[0][21]))
		if m.uptime != uint32(uptime.Milliseconds()%(1<<32)) || last != m.uptime || last-first != 60_000 {
			t.Errorf("uptime %s: header %d, flow from %d to %d", uptime, m.uptime, first, last)
		}

		m = reader.read(flows.NewEncoder(flows.IPFIX, 1).Encode(exportedFlows(1), interval)[0].Data)
		start, end := int64(number(m.flows[0][152])), int64(number(m.flows[0][153]))
		if start != interval.Start.UnixMilli() || end != interval.End.UnixMilli() {
			t.Errorf("IPFIX flow from %d to %d", start, end)
		}
	}
}

func TestNoFlowsSendNothing(t *testing.T) {
	if got := flows.NewEncoder(flows.IPFIX, 1).Encode(nil, testInterval(time.Hour)); got != nil {
		t.Errorf("%d datagrams without a flow", len(got))
	}
}
