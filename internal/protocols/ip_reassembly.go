package protocols

import (
	"net/netip"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func (h *IPHandler) reassembleIPv4(pkt *Packet, fragment *layers.IPv4, devices []*config.Device) (*layers.IPv4, bool) {
	if len(devices) != 1 {
		return fragment, false
	}
	source, _ := netip.AddrFromSlice(fragment.SrcIP.To4())
	target, _ := netip.AddrFromSlice(fragment.DstIP.To4())
	// A Wi-Fi client cannot add to what a wired one sends, or take its room.
	store, sender := h.wireFragments, fragmentSender{address: source}
	if pkt.onAir {
		store, sender = h.airFragments, fragmentSender{hardware: [SizeOfMac]byte(pkt.GetSourceMAC())}
	}
	key := fragmentKey{
		sender:   sender,
		vlan:     pkt.VLAN,
		device:   devices[0],
		source:   source,
		target:   target,
		id:       fragment.Id,
		protocol: fragment.Protocol,
	}
	h.defragMu.Lock()
	reassembled, givenUp, err := store.add(key, fragment, h.now())
	h.defragMu.Unlock()
	for _, device := range givenUp {
		if agents := h.stack.getSNMPAgents(device); agents != nil {
			agents.telemetry.RecordReassemblyFailures(1)
		}
	}
	group := h.stack.getSNMPAgents(devices[0])
	if err != nil {
		if group != nil {
			group.telemetry.RecordReassemblyFailures(1)
		}
		return fragment, false
	}
	if reassembled == nil {
		return fragment, false
	}
	packet := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.NoCopy)
	eth, ok := packet.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
	if !ok {
		return fragment, false
	}
	buffer := gopacket.NewSerializeBuffer()
	if serializeErr := gopacket.SerializeLayers(
		buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true},
		eth, reassembled, gopacket.Payload(reassembled.Payload),
	); serializeErr != nil {
		if group != nil {
			group.telemetry.RecordReassemblyFailures(1)
		}
		return fragment, false
	}
	pkt.Buffer, pkt.Length = buffer.Bytes(), len(buffer.Bytes())
	if group != nil {
		fullPacket := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.NoCopy)
		group.telemetry.RecordReassemblySuccess(ipv4ProtocolEvent(fullPacket, reassembled))
	}
	return reassembled, true
}
