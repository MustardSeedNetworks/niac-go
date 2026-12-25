package flows

import (
	"encoding/binary"
	"math"
	"net/netip"
	"slices"
	"time"
)

// Format is the protocol a device exports its flows in.
type Format uint8

// NetFlow v9 (RFC 3954) and IPFIX (RFC 7011) differ in their header, their
// template set and how they say when a flow happened.
const (
	NetFlow9 Format = iota
	IPFIX
)

const (
	netFlow9Version = 9
	ipfixVersion    = 10

	netFlow9HeaderLength = 20
	ipfixHeaderLength    = 16
	setHeaderLength      = 4
	setAlignment         = 4

	// maxDatagram keeps a datagram clear of fragmentation behind a tunnel.
	maxDatagram = 1400

	netFlow9TemplateSet = 0
	ipfixTemplateSet    = 2
	ipv4Template        = 256
	ipv6Template        = 257
)

// The field numbers are the same in both formats.
const (
	fieldOctets          = 1
	fieldPackets         = 2
	fieldProtocol        = 4
	fieldTCPFlags        = 6
	fieldSourcePort      = 7
	fieldSourceIPv4      = 8
	fieldInput           = 10
	fieldDestinationPort = 11
	fieldDestinationIPv4 = 12
	fieldOutput          = 14
	fieldLastUptime      = 21
	fieldFirstUptime     = 22
	fieldSourceIPv6      = 27
	fieldDestinationIPv6 = 28
	fieldDirection       = 61
	fieldStartMillis     = 152
	fieldEndMillis       = 153

	directionIngress = 0
)

// Interval is the time the flows cover. Boot is when the device's sysUpTime
// was zero.
type Interval struct {
	Boot, Start, End time.Time
}

func (i Interval) uptime(at time.Time) uint32 {
	return low32(at.Sub(i.Boot).Milliseconds())
}

// low32 and low16 keep the bits a field has room for: uptimes and sequences
// wrap, and nothing in a datagram is longer than it.
func low32(value int64) uint32 { return uint32(value & math.MaxUint32) }

func low16(value int) uint16 { return uint16(value & math.MaxUint16) }

// Datagram is one UDP payload and how many flows it carries.
type Datagram struct {
	Data  []byte
	Flows int
}

// Encoder writes one device's flows for its collectors. A new Encoder is what
// a collector sees as a restarted device.
type Encoder struct {
	format   Format
	domain   uint32
	sequence uint32
}

// NewEncoder returns an encoder whose datagrams carry domain, which tells
// devices apart that export from one address.
func NewEncoder(format Format, domain uint32) *Encoder {
	return &Encoder{format: format, domain: domain}
}

// Encode returns the datagrams for one interval. The first carries the
// templates, so a collector that starts late or loses one can read the next
// interval.
//
// A flow between an IPv4 and an IPv6 address fits no template and is left out.
func (e *Encoder) Encode(flows []Flow, interval Interval) []Datagram {
	if !slices.ContainsFunc(flows, func(flow Flow) bool { return inFamily(&flow, false) || inFamily(&flow, true) }) {
		return nil
	}
	var datagrams []Datagram
	current := e.begin(interval)
	current.addTemplates()
	for _, ipv6 := range []bool{false, true} {
		for index := range flows {
			if !inFamily(&flows[index], ipv6) {
				continue
			}
			if !current.fits(ipv6) {
				datagrams = append(datagrams, e.finish(current))
				current = e.begin(interval)
			}
			current.addFlow(&flows[index], ipv6)
		}
	}
	return append(datagrams, e.finish(current))
}

func inFamily(flow *Flow, ipv6 bool) bool {
	if ipv6 {
		return flow.Source.Is6() && flow.Destination.Is6()
	}
	return flow.Source.Is4() && flow.Destination.Is4()
}

func (e *Encoder) begin(interval Interval) *datagram {
	header := netFlow9HeaderLength
	if e.format == IPFIX {
		header = ipfixHeaderLength
	}
	return &datagram{
		format: e.format, interval: interval, data: make([]byte, header, maxDatagram),
	}
}

// finish writes the header. NetFlow v9 counts datagrams and IPFIX the flows
// sent before this one.
func (e *Encoder) finish(d *datagram) Datagram {
	d.closeSet()
	seconds := low32(d.interval.End.Unix())
	header := d.data[:0]
	if e.format == IPFIX {
		header = binary.BigEndian.AppendUint16(header, ipfixVersion)
		header = binary.BigEndian.AppendUint16(header, low16(len(d.data)))
		header = binary.BigEndian.AppendUint32(header, seconds)
		header = binary.BigEndian.AppendUint32(header, e.sequence)
		binary.BigEndian.AppendUint32(header, e.domain)
		e.sequence += low32(int64(d.flows))
		return Datagram{Data: d.data, Flows: d.flows}
	}
	header = binary.BigEndian.AppendUint16(header, netFlow9Version)
	header = binary.BigEndian.AppendUint16(header, low16(d.flows+d.templates))
	header = binary.BigEndian.AppendUint32(header, d.interval.uptime(d.interval.End))
	header = binary.BigEndian.AppendUint32(header, seconds)
	header = binary.BigEndian.AppendUint32(header, e.sequence)
	binary.BigEndian.AppendUint32(header, e.domain)
	e.sequence++
	return Datagram{Data: d.data, Flows: d.flows}
}

// datagram is one datagram being filled. A set holds records of one template
// and stays open until another kind follows.
type datagram struct {
	format    Format
	interval  Interval
	data      []byte
	set       uint16
	setStart  int
	templates int
	flows     int
}

func (d *datagram) openSet(id uint16) {
	d.set, d.setStart = id, len(d.data)
	d.data = binary.BigEndian.AppendUint16(d.data, id)
	d.data = binary.BigEndian.AppendUint16(d.data, 0)
}

func (d *datagram) closeSet() {
	if d.setStart == 0 {
		return
	}
	for (len(d.data)-d.setStart)%setAlignment != 0 {
		d.data = append(d.data, 0)
	}
	binary.BigEndian.PutUint16(d.data[d.setStart+2:], low16(len(d.data)-d.setStart))
	d.setStart = 0
}

func (d *datagram) addTemplates() {
	id := uint16(netFlow9TemplateSet)
	if d.format == IPFIX {
		id = ipfixTemplateSet
	}
	d.openSet(id)
	for _, ipv6 := range []bool{false, true} {
		fields := templateFields(d.format, ipv6)
		d.data = binary.BigEndian.AppendUint16(d.data, templateID(ipv6))
		d.data = binary.BigEndian.AppendUint16(d.data, low16(len(fields)))
		for _, field := range fields {
			d.data = binary.BigEndian.AppendUint16(d.data, field.id)
			d.data = binary.BigEndian.AppendUint16(d.data, field.length)
		}
		d.templates++
	}
	d.closeSet()
}

// fits reports whether one more flow still does. It may need a set of its own,
// and then the open set and the new one are both padded.
func (d *datagram) fits(ipv6 bool) bool {
	need := setHeaderLength + setAlignment + setAlignment
	for _, field := range templateFields(d.format, ipv6) {
		need += int(field.length)
	}
	return len(d.data)+need <= maxDatagram
}

func (d *datagram) addFlow(flow *Flow, ipv6 bool) {
	if d.setStart == 0 || d.set != templateID(ipv6) {
		d.closeSet()
		d.openSet(templateID(ipv6))
	}
	for _, field := range templateFields(d.format, ipv6) {
		d.appendField(field.id, flow)
	}
	d.flows++
}

func (d *datagram) appendField(id uint16, flow *Flow) {
	order := binary.BigEndian
	switch id {
	case fieldOctets:
		d.data = order.AppendUint64(d.data, flow.Octets)
	case fieldPackets:
		d.data = order.AppendUint64(d.data, flow.Packets)
	case fieldProtocol:
		d.data = append(d.data, flow.Protocol)
	case fieldTCPFlags:
		d.data = append(d.data, flow.TCPFlags)
	case fieldDirection:
		d.data = append(d.data, directionIngress)
	case fieldSourcePort:
		d.data = order.AppendUint16(d.data, flow.SourcePort)
	case fieldDestinationPort:
		d.data = order.AppendUint16(d.data, flow.DestinationPort)
	case fieldInput:
		d.data = order.AppendUint32(d.data, flow.Input)
	case fieldOutput:
		d.data = order.AppendUint32(d.data, flow.Output)
	case fieldSourceIPv4:
		d.appendIPv4(flow.Source)
	case fieldDestinationIPv4:
		d.appendIPv4(flow.Destination)
	case fieldSourceIPv6:
		d.appendIPv6(flow.Source)
	case fieldDestinationIPv6:
		d.appendIPv6(flow.Destination)
	case fieldFirstUptime:
		d.data = order.AppendUint32(d.data, d.interval.uptime(d.interval.Start))
	case fieldLastUptime:
		d.data = order.AppendUint32(d.data, d.interval.uptime(d.interval.End))
	case fieldStartMillis:
		d.data = order.AppendUint64(d.data, uint64(d.interval.Start.UnixMilli()))
	case fieldEndMillis:
		d.data = order.AppendUint64(d.data, uint64(d.interval.End.UnixMilli()))
	}
}

func (d *datagram) appendIPv4(address netip.Addr) {
	octets := address.As4()
	d.data = append(d.data, octets[:]...)
}

func (d *datagram) appendIPv6(address netip.Addr) {
	octets := address.As16()
	d.data = append(d.data, octets[:]...)
}

type templateField struct {
	id, length uint16
}

func templateID(ipv6 bool) uint16 {
	if ipv6 {
		return ipv6Template
	}
	return ipv4Template
}

func templateFields(format Format, ipv6 bool) []templateField {
	fields := []templateField{{fieldSourceIPv4, 4}, {fieldDestinationIPv4, 4}}
	if ipv6 {
		fields = []templateField{{fieldSourceIPv6, 16}, {fieldDestinationIPv6, 16}}
	}
	fields = append(fields,
		templateField{fieldInput, 4}, templateField{fieldOutput, 4},
		templateField{fieldPackets, 8}, templateField{fieldOctets, 8},
		templateField{fieldSourcePort, 2}, templateField{fieldDestinationPort, 2},
		templateField{fieldProtocol, 1}, templateField{fieldTCPFlags, 1}, templateField{fieldDirection, 1},
	)
	if format == IPFIX {
		return append(fields, templateField{fieldStartMillis, 8}, templateField{fieldEndMillis, 8})
	}
	return append(fields, templateField{fieldFirstUptime, 4}, templateField{fieldLastUptime, 4})
}
