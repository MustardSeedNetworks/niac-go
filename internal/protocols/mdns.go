package protocols

import (
	"bytes"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	// MDNSPort carries multicast DNS.
	MDNSPort = 5353
	// mdnsDomain suffixes every multicast DNS name.
	mdnsDomain = ".local"
	// serviceEnumerationName lists the service types a host offers.
	serviceEnumerationName = "_services._dns-sd._udp.local"
	// mdnsTopBit of a record's class says that it replaces any cached copy
	// rather than adding to it, and of a question's that the answer may come
	// straight to the asking host.
	mdnsTopBit = 0x8000
	// mdnsTTL is the IP TTL of every answer (RFC 6762 section 11).
	mdnsTTL = 255
	// mdnsLegacyTTL is the most a resolver that never hears updates may keep.
	mdnsLegacyTTL = 10
	mdnsRepeat    = time.Second
	mdnsMinDelay  = 20 * time.Millisecond
	mdnsMaxDelay  = 120 * time.Millisecond

	dnsTypeAny layers.DNSType = 255
)

// MDNSHandler answers multicast DNS queries for simulated devices.
//
// Apple hardware, printers and most IoT gear announce themselves this way
// rather than through NetBIOS, so without it those devices are unnamed on a
// discovery map even when they answer everything else.
type MDNSHandler struct {
	stack      *Stack
	debugLevel int
	mu         sync.Mutex
	sent       map[mdnsKey]time.Time
}

// mdnsKey is a record one device tells the group.
type mdnsKey struct {
	device  *config.Device
	name    string
	kind    layers.DNSType
	pointer string
}

func newMDNSKey(device *config.Device, record layers.DNSResourceRecord) mdnsKey {
	return mdnsKey{device: device, name: string(record.Name), kind: record.Type, pointer: string(record.PTR)}
}

// NewMDNSHandler creates a multicast DNS responder.
func NewMDNSHandler(stack *Stack, debugLevel int) *MDNSHandler {
	return &MDNSHandler{stack: stack, debugLevel: debugLevel, sent: make(map[mdnsKey]time.Time)}
}

// SetDebugLevel adjusts responder logging.
func (h *MDNSHandler) SetDebugLevel(level int) {
	h.debugLevel = level
}

// HandleQuery answers a multicast DNS query for each of devices that knows
// something it asks for (RFC 6762 section 6).
func (h *MDNSHandler) HandleQuery(pkt *Packet, ipLayer *layers.IPv4, udp *layers.UDP, devices []*config.Device) {
	var query layers.DNS
	if err := query.DecodeFromBytes(udp.Payload, gopacket.NilDecodeFeedback); err != nil {
		return
	}
	if query.QR || len(query.Questions) == 0 {
		return
	}
	target, ok := netip.AddrFromSlice(ipLayer.DstIP)
	if !ok {
		return
	}

	for _, device := range devices {
		if device.MDNSConfig == nil || !device.MDNSConfig.Enabled {
			continue
		}
		address := target
		if pkt.group {
			address = h.stack.groupAddress(device, target)
		}
		answer := mdnsAnswers(device, address, query.Questions)
		answer.dropKnown(query.Answers)
		h.respond(pkt, ipLayer, udp, device, address, &query, answer)
	}
}

// respond sends one device's answer to the group, or to the host that asked
// when that host is no full responder or wants it so (RFC 6762 sections 5.4
// and 6.7).
func (h *MDNSHandler) respond(
	pkt *Packet, ipLayer *layers.IPv4, udp *layers.UDP,
	device *config.Device, source netip.Addr, query *layers.DNS, answer mdnsAnswer,
) {
	legacy := udp.SrcPort != MDNSPort
	toGroup := pkt.group && !legacy && slices.ContainsFunc(query.Questions, func(question layers.DNSQuestion) bool {
		return uint16(question.Class)&mdnsTopBit == 0
	})
	if toGroup && len(query.Authorities) == 0 {
		answer.records = h.notJustSent(device, answer.records)
	}
	if len(answer.records) == 0 {
		return
	}

	response := &layers.DNS{QR: true, AA: true, Answers: answer.records, Additionals: answer.additional}
	if legacy {
		response.ID, response.Questions = query.ID, query.Questions
		forLegacyResolver(response.Answers)
		forLegacyResolver(response.Additionals)
	}
	buf := gopacket.NewSerializeBuffer()
	if err := response.SerializeTo(buf, gopacket.SerializeOptions{FixLengths: true}); err != nil {
		return
	}
	identity, ok := h.stack.replyEthernet(pkt, device)
	if !ok {
		return
	}
	destination, port := ipLayer.SrcIP.To4(), uint16(udp.SrcPort)
	if toGroup {
		destination, port = net.IP(mdnsGroup().AsSlice()), MDNSPort
		identity.destination = net.HardwareAddr{0x01, 0x00, 0x5e, 0x00, 0x00, 0xfb}
	}

	send := func() {
		_ = h.stack.udpHandler.sendMarkedUDP(device, source.AsSlice(), destination, MDNSPort, port,
			buf.Bytes(), identity.source, identity.destination, identity.vlan, udpMarks{ttl: mdnsTTL})
	}
	if pkt.group && answer.shared {
		h.stack.udpHandler.deferSend(spreadReplies(mdnsMinDelay, mdnsMaxDelay), send)
	} else {
		send()
	}
	if h.debugLevel >= DebugLevelInfo {
		logging.Debugf("mDNS: %s answered %d record(s) sn=%d", device.Name, len(answer.records), pkt.SerialNumber)
	}
}

// notJustSent leaves out what device told the group within the last second
// (RFC 6762 section 6).
func (h *MDNSHandler) notJustSent(
	device *config.Device, records []layers.DNSResourceRecord,
) []layers.DNSResourceRecord {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	fresh := records[:0]
	for _, record := range records {
		if now.Sub(h.sent[newMDNSKey(device, record)]) >= mdnsRepeat {
			fresh = append(fresh, record)
		}
	}
	for _, record := range fresh {
		h.sent[newMDNSKey(device, record)] = now
	}
	return fresh
}

// Reset forgets what was sent, with the devices that sent it.
func (h *MDNSHandler) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	clear(h.sent)
}

// forLegacyResolver fits records for a resolver that knows only unicast DNS.
func forLegacyResolver(records []layers.DNSResourceRecord) {
	for index := range records {
		records[index].Class = layers.DNSClassIN
		records[index].TTL = min(records[index].TTL, mdnsLegacyTTL)
	}
}

// mdnsAnswer is what one device answers.
type mdnsAnswer struct {
	records, additional []layers.DNSResourceRecord
	// shared reports records that other devices may have too, so their
	// answers have to be spread.
	shared bool
}

// mdnsAnswers is what device, reached at address, knows of questions.
func mdnsAnswers(device *config.Device, address netip.Addr, questions []layers.DNSQuestion) mdnsAnswer {
	cfg := device.MDNSConfig
	host := mdnsHostname(cfg)
	if host == "" || !address.IsValid() {
		return mdnsAnswer{}
	}
	hostRecord := mdnsRecord(host, layers.DNSTypeA, cfg.TTL, func(r *layers.DNSResourceRecord) {
		r.IP = address.AsSlice()
	})

	var answer mdnsAnswer
	for _, question := range questions {
		name := strings.ToLower(strings.TrimSuffix(string(question.Name), "."))
		if name == host && asksFor(question, layers.DNSTypeA) {
			answer.records = append(answer.records, hostRecord)
		}
		if name == serviceEnumerationName && asksFor(question, layers.DNSTypePTR) {
			answer.shared = true
			answer.records = append(answer.records, mdnsServiceEnumeration(cfg)...)
		}
		for _, svc := range cfg.Services {
			answer.addService(cfg, svc, question, name, hostRecord)
		}
	}

	return answer
}

func asksFor(question layers.DNSQuestion, kind layers.DNSType) bool {
	return question.Type == kind || question.Type == dnsTypeAny
}

// addService adds what question, for name, asks about svc.
func (a *mdnsAnswer) addService(
	cfg *config.MDNSConfig, svc config.MDNSService,
	question layers.DNSQuestion, name string, host layers.DNSResourceRecord,
) {
	serviceType := mdnsServiceType(svc.Type)
	instance := mdnsInstanceName(cfg, serviceType)
	target, text := mdnsInstanceRecords(cfg, svc, instance, string(host.Name))
	if name == serviceType && asksFor(question, layers.DNSTypePTR) {
		a.shared = true
		a.records = append(a.records, mdnsPointer(serviceType, instance, cfg.TTL))
		a.additional = append(a.additional, target, text, host)
	}
	if name == instance && asksFor(question, layers.DNSTypeSRV) {
		a.records = append(a.records, target)
		a.additional = append(a.additional, host)
	}
	if name == instance && asksFor(question, layers.DNSTypeTXT) {
		a.records = append(a.records, text)
	}
}

// dropKnown leaves out the pointers the asking host already has for at least
// half their time (RFC 6762 section 7.1).
func (a *mdnsAnswer) dropKnown(known []layers.DNSResourceRecord) {
	a.records = slices.DeleteFunc(a.records, func(record layers.DNSResourceRecord) bool {
		return record.Type == layers.DNSTypePTR &&
			slices.ContainsFunc(known, func(candidate layers.DNSResourceRecord) bool {
				return candidate.Type == layers.DNSTypePTR && candidate.TTL >= record.TTL/2 &&
					bytes.EqualFold(candidate.Name, record.Name) &&
					bytes.EqualFold(candidate.PTR, record.PTR)
			})
	})
}

// mdnsServiceEnumeration lists the service types this device offers, the reply
// to the "what services exist here" question a browser asks first.
func mdnsServiceEnumeration(cfg *config.MDNSConfig) []layers.DNSResourceRecord {
	records := make([]layers.DNSResourceRecord, 0, len(cfg.Services))
	for _, svc := range cfg.Services {
		records = append(records, mdnsPointer(serviceEnumerationName, mdnsServiceType(svc.Type), cfg.TTL))
	}

	return records
}

// mdnsInstanceRecords say where this device's instance of svc is and what it
// offers.
func mdnsInstanceRecords(
	cfg *config.MDNSConfig, svc config.MDNSService, instance, host string,
) (layers.DNSResourceRecord, layers.DNSResourceRecord) {
	return mdnsRecord(instance, layers.DNSTypeSRV, cfg.TTL, func(r *layers.DNSResourceRecord) {
			r.SRV = layers.DNSSRV{Port: svc.Port, Name: []byte(host)}
		}), mdnsRecord(instance, layers.DNSTypeTXT, cfg.TTL, func(r *layers.DNSResourceRecord) {
			r.TXTs = mdnsTXT(svc.TXT)
		})
}

// mdnsPointer is a shared record: other devices have the same name, so it adds
// to what the asking host knows and never replaces it.
func mdnsPointer(name, target string, ttl uint32) layers.DNSResourceRecord {
	return layers.DNSResourceRecord{
		Name: []byte(name), Type: layers.DNSTypePTR, Class: layers.DNSClassIN, TTL: ttl, PTR: []byte(target),
	}
}

// mdnsRecord is a record only this device has.
func mdnsRecord(
	name string,
	recordType layers.DNSType,
	ttl uint32,
	fill func(*layers.DNSResourceRecord),
) layers.DNSResourceRecord {
	record := layers.DNSResourceRecord{
		Name:  []byte(name),
		Type:  recordType,
		Class: layers.DNSClass(mdnsTopBit | uint16(layers.DNSClassIN)),
		TTL:   ttl,
	}
	fill(&record)

	return record
}

func mdnsHostname(cfg *config.MDNSConfig) string {
	name := strings.ToLower(strings.TrimSpace(cfg.Hostname))
	if name == "" {
		return ""
	}
	if strings.HasSuffix(name, mdnsDomain) {
		return name
	}

	return name + mdnsDomain
}

// mdnsServiceType normalises "_ipp._tcp" into a fully qualified service name.
func mdnsServiceType(serviceType string) string {
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(serviceType), "."))
	if name == "" {
		return ""
	}
	if strings.HasSuffix(name, mdnsDomain) {
		return name
	}

	return name + mdnsDomain
}

// mdnsInstanceName labels this device's instance of a service, the
// "<instance>.<service>.local" form a browser displays.
func mdnsInstanceName(cfg *config.MDNSConfig, serviceType string) string {
	label := strings.TrimSuffix(strings.ToLower(cfg.Hostname), mdnsDomain)

	return label + "." + serviceType
}

func mdnsTXT(entries []string) [][]byte {
	if len(entries) == 0 {
		return [][]byte{[]byte("")}
	}
	txt := make([][]byte, 0, len(entries))
	for _, entry := range entries {
		txt = append(txt, []byte(entry))
	}

	return txt
}
