package capture

import (
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/packetdecode"
)

func TestTreeMemoryAccounting(t *testing.T) {
	result := &AnalysisResult{Packets: []Packet{{}}}
	before := estimateResultSize(result)
	result.Packets[0].Tree = []packetdecode.Node{{
		Label: "User Datagram Protocol", Field: "udp",
		Children: []packetdecode.Node{{Label: "Source Port: 50000", Field: "udp.srcport", Value: "50000"}},
	}}
	after := estimateResultSize(result)
	if after <= before+2*nodeOverhead {
		t.Fatalf("tree storage not counted, children included: before=%d after=%d", before, after)
	}
}
