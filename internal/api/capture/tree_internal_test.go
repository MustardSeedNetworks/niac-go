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

func TestChargeTreeDropsTreesPastTheBudget(t *testing.T) {
	tree := []packetdecode.Node{{Label: "Frame", Field: "frame"}}
	budget := int64(2*nodeOverhead + 100)
	var used int64

	kept := 0
	var dropped Packet
	for range 4 {
		pkt := Packet{Protocol: "UDP", Info: "kept row", Tree: tree}
		if chargeTree(&pkt, &used, budget) {
			kept++
		} else {
			dropped = pkt
		}
	}
	if kept != 2 {
		t.Errorf("kept %d trees, want 2 within the budget", kept)
	}
	if dropped.Tree != nil || dropped.Info != "kept row" || dropped.Protocol != "UDP" {
		t.Errorf("a dropped tree must leave the rest of the row intact: %+v", dropped)
	}
	if used > budget {
		t.Errorf("used %d exceeds budget %d", used, budget)
	}
	if !chargeTree(&Packet{}, &used, budget) {
		t.Error("a packet with no tree always fits")
	}
}
