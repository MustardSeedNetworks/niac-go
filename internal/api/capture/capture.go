// Package capture holds the PCAP analysis engine extracted from the
// internal/api monolith (ADR-0006). It parses libpcap/pcapng byte buffers
// into structured packet summaries, converts RFC 1761 snoop captures, and
// caps an in-memory result cache — all with no dependency on the api
// transport layer, which composes it inward.
//
// The package is named capture (not pcap) to avoid colliding with
// github.com/gopacket/gopacket/pcap, mirroring the tlsutil-vs-crypto/tls
// precedent in the sibling repos.
package capture

import (
	"encoding/hex"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

// Packet represents a single packet from a PCAP file.
type Packet struct {
	ID         string `json:"id"`
	Number     int    `json:"number"`
	Timestamp  string `json:"timestamp"` // empty when the file has none
	SourceIP   string `json:"sourceIp"`
	DestIP     string `json:"destIp"`
	SourcePort *int   `json:"sourcePort,omitempty"`
	DestPort   *int   `json:"destPort,omitempty"`
	Protocol   string `json:"protocol"`
	Length     int    `json:"length"`
	Info       string `json:"info"`
	RawData    string `json:"rawData,omitempty"`
	// Tree is the packet-details dissection; see packetdecode.Node.
	Tree []packetdecode.Node `json:"tree,omitempty"`
}

// TimeRange represents the time span of a capture.
type TimeRange struct {
	Start      string `json:"start"`
	End        string `json:"end"`
	DurationMs int64  `json:"durationMs"`
}

// IPCount represents an IP address with its packet count.
type IPCount struct {
	IP    string `json:"ip"`
	Count int    `json:"count"`
}

// Stats provides statistics about the analyzed PCAP.
type Stats struct {
	TotalPackets    int            `json:"totalPackets"`
	TotalBytes      int64          `json:"totalBytes"`
	TimeRange       TimeRange      `json:"timeRange"`
	Protocols       map[string]int `json:"protocols"`
	TopSources      []IPCount      `json:"topSources"`
	TopDestinations []IPCount      `json:"topDestinations"`
}

// AnalysisResult is the complete analysis of a PCAP file.
type AnalysisResult struct {
	ID       string   `json:"id"`
	Filename string   `json:"filename"`
	FileSize int64    `json:"fileSize"`
	Packets  []Packet `json:"packets"`
	// Truncated reports that the file held more packets than the analyzer
	// retains rows for. Stats still describe the whole file; the packet list
	// does not. Surfacing it is the difference between a short list and a
	// silently wrong one.
	Truncated bool `json:"truncated"`
	// DamagedAfter is how many packets could be read of a damaged file. The
	// rest of it is missing here.
	DamagedAfter *int `json:"damagedAfter,omitempty"`
	// TreesTruncated reports that rows past a point carry no dissection tree
	// because the analysis hit its tree memory budget.
	TreesTruncated bool   `json:"treesTruncated,omitempty"`
	Stats          Stats  `json:"stats"`
	CreatedAt      string `json:"createdAt"`
}

// Masked returns the packet without the credentials it carries: its SNMP
// community and any of secrets. A packet analyzed without a tree loses its
// bytes too, since where its community sits is then unknown.
func (p Packet) Masked(secrets []string) Packet {
	raw, err := hex.DecodeString(p.RawData)
	if err != nil || p.Tree == nil {
		raw = nil
	}
	raw, p.Tree = packetdecode.MaskPreview(raw, p.Tree, secrets)
	p.RawData = hex.EncodeToString(raw)
	p.Info = packetdecode.MaskText(p.Info, secrets)

	return p
}
