package protocols

import (
	"maps"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/ip4defrag"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// maxAirFragments is how many fragments from Wi-Fi clients are taken before all
// their unfinished datagrams are dropped. The reassembly does not say how many
// it holds, so every one that came counts. This many hold some 10 MB at most,
// and are 90 datagrams of the largest size.
const maxAirFragments = 4096

type fragmentDomain struct {
	vlan   int
	device *config.Device
	// onAir keeps a Wi-Fi client from adding to what a wired one sends.
	onAir bool
}

func (h *IPHandler) reassembleIPv4(pkt *Packet, fragment *layers.IPv4, devices []*config.Device) (*layers.IPv4, bool) {
	if len(devices) != 1 {
		return fragment, false
	}
	domain := fragmentDomain{vlan: pkt.VLAN, device: devices[0], onAir: pkt.onAir}
	now := h.now()
	h.defragMu.Lock()
	if pkt.onAir {
		h.makeRoomForAir()
	}
	defragger := h.defraggers[domain]
	if defragger == nil {
		defragger = ip4defrag.NewIPv4Defragmenter()
		h.defraggers[domain] = defragger
	}
	expired := defragger.DiscardOlderThan(now.Add(-time.Minute))
	reassembled, err := defragger.DefragIPv4WithTimestamp(fragment, now)
	h.defragMu.Unlock()
	group := h.stack.getSNMPAgents(devices[0])
	if group != nil && expired > 0 {
		group.telemetry.RecordReassemblyFailures(safeconv.Uint32(expired))
	}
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

// makeRoomForAir keeps a flood of fragments from the air from filling the
// memory. It drops what Wi-Fi clients left unfinished on every device and
// nothing of the wired ones. Caller holds h.defragMu.
func (h *IPHandler) makeRoomForAir() {
	if h.airFragments == maxAirFragments {
		maps.DeleteFunc(h.defraggers, func(domain fragmentDomain, _ *ip4defrag.IPv4Defragmenter) bool {
			return domain.onAir
		})
		h.airFragments = 0
	}
	h.airFragments++
}
