package sflow

import (
	"encoding/binary"
	"math"
	"net/netip"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	version = 5

	addressUnknown = 0
	addressIPv4    = 1
	addressIPv6    = 2

	flowSampleFormat       = 1
	counterSampleFormat    = 2
	expandedFlowSample     = 3
	expandedCounterSample  = 4
	sampledHeaderFormat    = 1
	extendedSwitchFormat   = 1001
	interfaceCounterFormat = 1
	headerEthernet         = 1

	// thisDevice is the output of a packet that was for the device itself.
	thisDevice = 0x3fffffff

	wordLength = 4
	// maxDatagram keeps a datagram clear of fragmentation behind a tunnel, and
	// longestHead is what precedes its samples.
	maxDatagram = 1400
	longestHead = 40
)

// Counters are an interface's rows in IF-MIB. A counter the device does not
// have is Unknown.
type Counters struct {
	Type                                              uint64
	Speed                                             uint64
	Direction                                         Direction
	AdminUp, OperUp                                   bool
	InOctets, InUnicast, InMulticast, InBroadcast     uint64
	InDiscards, InErrors, InUnknownProtocols          uint64
	OutOctets, OutUnicast, OutMulticast, OutBroadcast uint64
	OutDiscards, OutErrors                            uint64
	Promiscuous                                       uint64
}

// Unknown is the value of a counter that is not available.
const Unknown = math.MaxUint64

// Direction is an interface's duplex mode.
type Direction uint32

// The duplex modes. Zero is not known.
const (
	FullDuplex Direction = 1
	HalfDuplex Direction = 2
)

// words writes XDR: everything is in words of four octets.
type words []byte

func (w *words) word(value uint32) { *w = binary.BigEndian.AppendUint32(*w, value) }

// counter keeps a counter's low 32 bits, as Counter32 does, and all ones for an
// unknown one.
func (w *words) counter(value uint64) { w.word(low32(value)) }

func (w *words) long(value uint64) { *w = binary.BigEndian.AppendUint64(*w, value) }

func (w *words) opaque(data []byte) {
	w.word(safeconv.Uint32(len(data)))
	*w = append(*w, data...)
	for len(*w)%wordLength != 0 {
		*w = append(*w, 0)
	}
}

func (w *words) record(format uint32, data words) {
	w.word(format)
	w.opaque(data)
}

func (w *words) address(address netip.Addr) {
	switch {
	case address.Is4():
		w.word(addressIPv4)
	case address.Is6():
		w.word(addressIPv6)
	default:
		w.word(addressUnknown)
	}
	*w = append(*w, address.AsSlice()...)
}

// indexed writes an interface number. Its kind is zero, a plain number, and
// takes a word of its own only in the expanded encoding.
func (a *Agent) indexed(w *words, index uint32) {
	if a.expanded {
		w.word(0)
	}
	w.word(index)
}

func (a *Agent) flowSample(from *source, index int, sampled packet) []byte {
	port := a.device.Ports[index]
	var body words
	body.word(from.flowSequence)
	a.indexed(&body, port.Index)
	body.word(a.rate)
	body.word(from.pool)
	body.word(from.drops)
	a.indexed(&body, port.Index)
	switch {
	case sampled.unknownWay:
		a.indexed(&body, 0)
	case sampled.toItself:
		a.indexed(&body, thisDevice)
	default:
		a.indexed(&body, sampled.output)
	}

	var header words
	header.word(headerEthernet)
	header.word(safeconv.Uint32(sampled.frameLength))
	header.word(frameCheck)
	header.opaque(sampled.header)
	records := uint32(1)
	var vlans words
	if port.VLAN != 0 || sampled.outputVLAN != 0 {
		records++
		vlans.word(uint32(port.VLAN))
		vlans.word(0)
		vlans.word(uint32(sampled.outputVLAN))
		vlans.word(0)
	}
	body.word(records)
	body.record(sampledHeaderFormat, header)
	if vlans != nil {
		body.record(extendedSwitchFormat, vlans)
	}

	format := uint32(flowSampleFormat)
	if a.expanded {
		format = expandedFlowSample
	}
	var sample words
	sample.record(format, body)
	return sample
}

func (a *Agent) counterSample(from *source, index int, counters Counters) []byte {
	port := a.device.Ports[index]
	var row words
	row.word(port.Index)
	row.counter(counters.Type)
	row.long(counters.Speed)
	row.word(uint32(counters.Direction))
	row.word(status(counters))
	row.long(counters.InOctets)
	for _, value := range []uint64{
		counters.InUnicast, counters.InMulticast, counters.InBroadcast,
		counters.InDiscards, counters.InErrors, counters.InUnknownProtocols,
	} {
		row.counter(value)
	}
	row.long(counters.OutOctets)
	for _, value := range []uint64{
		counters.OutUnicast, counters.OutMulticast, counters.OutBroadcast,
		counters.OutDiscards, counters.OutErrors, counters.Promiscuous,
	} {
		row.counter(value)
	}

	var body words
	body.word(from.counterSequence)
	a.indexed(&body, port.Index)
	body.word(1)
	body.record(interfaceCounterFormat, row)
	format := uint32(counterSampleFormat)
	if a.expanded {
		format = expandedCounterSample
	}
	var sample words
	sample.record(format, body)
	return sample
}

func status(counters Counters) uint32 {
	const adminUp, operUp = 1, 2
	var bits uint32
	if counters.AdminUp {
		bits |= adminUp
	}
	if counters.OperUp {
		bits |= operUp
	}
	return bits
}

// Datagrams returns what was sampled since the last call. The uptime is the
// device's, in milliseconds.
func (a *Agent) Datagrams(uptime uint64) [][]byte {
	var result [][]byte
	for len(a.pending) > 0 {
		count, size := 0, longestHead
		for count < len(a.pending) && (count == 0 || size+len(a.pending[count]) <= maxDatagram) {
			size += len(a.pending[count])
			count++
		}
		a.sequence++
		datagram := make(words, 0, size)
		datagram.word(version)
		datagram.address(a.agentAddress())
		datagram.word(0) // the only sub-agent
		datagram.word(a.sequence)
		datagram.word(low32(uptime))
		datagram.word(safeconv.Uint32(count))
		for _, sample := range a.pending[:count] {
			datagram = append(datagram, sample...)
		}
		result = append(result, datagram)
		a.pending = a.pending[count:]
	}
	a.pending = nil
	return result
}

func (a *Agent) agentAddress() netip.Addr {
	if len(a.device.Addresses) == 0 {
		return netip.Addr{}
	}
	return a.device.Addresses[0]
}
