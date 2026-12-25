package snmp

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/flows"
)

// A collector adds the flows up and a poller subtracts two readings of IF-MIB.
// Both have to see the same packets, whatever happens to the port meanwhile.
func TestFlowsMatchTheChangeInIFMIB(t *testing.T) {
	f := newLoadFixture(t)
	agent := NewAgentWithState(f.device, f.state, AgentOptions{Telemetry: f.telemetry})
	index, ok := agent.InterfaceIndex(loadPort)
	if !ok {
		t.Fatal("the port has no index")
	}
	served := func(column string) uint64 {
		value := agent.mib.Get(column + "." + "1")
		if index != 1 || value == nil {
			t.Fatalf("port %d serves no %s", index, column)
		}
		count, _ := value.Value.(uint64)
		return count
	}
	steps := []struct {
		name string
		do   func()
	}{
		{"baseline", func() {}},
		{"a busy phase", func() { f.saturate(90) }},
		{"the phase is over", func() { f.saturate(0) }},
		{"a real frame", func() { f.telemetry.RecordInterfaceInbound(loadPort, 1514, false, false) }},
		{"the link is cut", func() {
			f.fault(devicestate.FaultLinkDown, 1)
			f.readAt(time.Now())
		}},
	}
	for _, step := range steps {
		step.do()
		before, packets := f.telemetry.InterfaceTraffic(loadPort), served(ifHCInUcastPkts)
		octets := served(ifHCInOctets)
		f.run(time.Minute)
		after := f.telemetry.InterfaceTraffic(loadPort)
		packets, octets = served(ifHCInUcastPkts)-packets, served(ifHCInOctets)-octets

		var flowPackets, flowOctets uint64
		for _, flow := range flows.Split(flows.Device{Name: f.device.Name}, []flows.Port{{
			Index: 1, InOctets: after.InOctets - before.InOctets,
			InPackets: after.InPackets - before.InPackets, InUnicast: after.InUnicast - before.InUnicast,
		}}, 100) {
			flowPackets += flow.Packets
			flowOctets += flow.Octets
		}
		if flowPackets != packets {
			t.Errorf("%s: flows carry %d packets, IF-MIB counted %d", step.name, flowPackets, packets)
		}
		if flowOctets > octets || (packets > 0) != (flowOctets > 0) {
			t.Errorf("%s: flows carry %d octets, IF-MIB counted %d", step.name, flowOctets, octets)
		}
	}
}
