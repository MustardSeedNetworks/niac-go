package sse

// SSE packet observer: bridges the protocol stack's PacketObserver
// hook into the SSE hub so /api/v1/stream/packets subscribers see live
// frames. Previously the hub had BroadcastPacket defined but it was
// never called, leaving Packet Capture perpetually empty even while a
// simulation was clearly handling traffic.

import (
	"encoding/hex"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// hubPacketObserver implements protocols.PacketObserver and forwards
// each packet event onto the SSE hub's packets stream.
//
// The hub's Broadcast is non-blocking (drops on full channel) so a slow
// SSE consumer can never back-pressure the protocol stack. Observers
// must be cheap; this one does a thin gopacket pass and a hex encode
// of the truncated raw bytes.
type hubPacketObserver struct {
	hub       *Hub
	sessionID string
}

// maxRawPacketBytes caps how many bytes of the raw frame we ship in
// each event. The UI hex-viewer can render the full Ethernet MTU but
// at high packet rates we'd flood the SSE buffer. 256 bytes covers
// most useful headers (Ethernet + IPv4 + TCP options + a small
// payload) and keeps each event well under the SSE per-message budget.
const maxRawPacketBytes = 256

// NewPacketObserver returns a protocols.PacketObserver that forwards each
// observed packet onto the hub's packets stream. Used to wire the SSE bridge
// into a protocol stack from the api layer without exposing hub internals.
func NewPacketObserver(hub *Hub, sessionID ...string) protocols.PacketObserver {
	scope := ""
	if len(sessionID) > 0 {
		scope = sessionID[0]
	}
	return &hubPacketObserver{hub: hub, sessionID: scope}
}

// OnPacket is called by the stack for every rx/tx packet.
func (o *hubPacketObserver) OnPacket(direction string, pkt *protocols.Packet) {
	if o == nil || o.hub == nil || pkt == nil {
		return
	}
	// Dissecting a frame into its tree is the costly part of the live view,
	// and it runs on the stack's send and receive paths. Nobody watching means
	// nothing to dissect for: the capture ring records the frame regardless.
	if o.hub.ClientCount(StreamPackets) == 0 {
		return
	}
	var masked map[string]any
	if mask := o.hub.readOnlyMask(StreamPackets); mask != nil {
		masked = packetToWire(direction, pkt, mask.Frame(pkt.Buffer, layers.LinkTypeEthernet))
	}
	o.hub.sendPacket(o.sessionID, packetToWire(direction, pkt, pkt.Buffer), masked)
}

// BroadcastCapture sends a frame sniffed by the standalone capture to the
// unscoped packet stream.
func (h *Hub) BroadcastCapture(pkt gopacket.Packet, link layers.LinkType) {
	var masked map[string]any
	if mask := h.readOnlyMask(StreamPackets); mask != nil {
		masked = gopacketToWire(pkt, link, mask.Frame(pkt.Data(), link))
	}
	h.sendPacket("", GopacketToWire(pkt, link), masked)
}

// GopacketToWire is the standalone-capture cousin of packetToWire. It
// takes a gopacket.Packet directly rather than the protocols.Packet
// wrapper, and the capture's link type, since a sniffed interface need not
// be Ethernet (macOS loopback, Linux "any"). Same JSON shape; the only loss is the serial / VLAN
// metadata that the protocols stack injects, which a sniff-only
// session doesn't have anyway.
func GopacketToWire(pkt gopacket.Packet, link layers.LinkType) map[string]any {
	return gopacketToWire(pkt, link, pkt.Data())
}

func gopacketToWire(pkt gopacket.Packet, link layers.LinkType, frame []byte) map[string]any {
	md := pkt.Metadata()
	raw := frame
	size := len(raw)
	truncated := false
	if size > maxRawPacketBytes {
		raw = raw[:maxRawPacketBytes]
		truncated = true
	}

	ts := md.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	out := map[string]any{
		"timestamp": ts.UTC().Format("2006-01-02T15:04:05.000Z"),
		"direction": "rx",
		"size":      size,
		"raw_data":  hex.EncodeToString(raw),
		"truncated": truncated,
		"protocol":  "Unknown",
		"summary":   "",
	}
	packetdecode.Enrich(out, frame, link)
	return out
}

// packetToWire flattens a Packet into a map suitable for SSE JSON.
// Fields use snake_case to match the UI's existing fallback path —
// SSE payloads don't go through the camelCase converter. frame is the packet's
// buffer, or the masked copy of it read-only clients get.
func packetToWire(direction string, pkt *protocols.Packet, frame []byte) map[string]any {
	raw := frame
	if pkt.Length > 0 && pkt.Length <= len(raw) {
		raw = raw[:pkt.Length]
	}
	truncated := false
	if len(raw) > maxRawPacketBytes {
		raw = raw[:maxRawPacketBytes]
		truncated = true
	}

	// Only NewPacket and ParsePacket stamp a Timestamp; the protocol emitters
	// build Packet literals directly and leave it zero. Stamp observation time
	// here, as GopacketToWire does, so the wire never carries the zero value.
	ts := pkt.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}

	out := map[string]any{
		"timestamp": ts.UTC().Format("2006-01-02T15:04:05.000Z"),
		"direction": direction,
		"size":      pkt.Length,
		"raw_data":  hex.EncodeToString(raw),
		"truncated": truncated,
		"serial":    pkt.SerialNumber,
		"protocol":  "Unknown",
		"summary":   "",
	}
	if pkt.VLAN >= 0 {
		out["vlan"] = pkt.VLAN
	}
	trace := pkt.FabricTrace()
	if trace.IngressNetwork != "" {
		out["ingress_network"] = trace.IngressNetwork
		if trace.PhysicalVLAN > 0 {
			out["physical_vlan"] = trace.PhysicalVLAN
		}
		out["route_decision"] = trace.RouteDecision
		out["hop"] = trace.Hop
		out["egress_network"] = trace.EgressNetwork
		out["egress_rejection_reason"] = trace.RejectionReason
	}
	// The simulation stack builds and receives Ethernet frames only.
	packetdecode.Enrich(out, frame, layers.LinkTypeEthernet)
	return out
}
