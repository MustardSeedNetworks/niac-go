//go:build (linux || darwin) && integration

package wiretest_test

import (
	"math"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

const (
	sflowAddress = "10.254.200.3"
	// sflowTime is longer than the 20 seconds within which every port's
	// counters come.
	sflowTime = 30 * time.Second
)

// What a collector at the other end of the wire works out from the samples is
// the load that SNMP reports.
func TestSFlowReachesACollectorOnTheWire(t *testing.T) {
	requireWire(t)
	collector, err := net.ListenPacket("udp4", net.JoinHostPort(faultClientAddr, "6343"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = collector.Close() }()
	startFlowSimulation(t)

	before, started := unicastCounters(t, sflowAddress), time.Now()
	samples, packets, ports := collectSFlow(t, collector, started.Add(sflowTime))
	after, seconds := unicastCounters(t, sflowAddress), time.Since(started).Seconds()
	busy := 0
	for index, first := range before {
		rate := float64(after[index]-first) / seconds
		if rate < 1000 {
			continue // the management interface: this test's own requests
		}
		busy++
		estimate := packets[index] / sflowTime.Seconds()
		// internal/sflow derives a deviation of 1/sqrt(3k) for k samples. That a
		// packet is unicast is one more draw, with less. One percent is for the
		// time between the two readings.
		allowed := 4/math.Sqrt(3*samples[index]) + 0.01
		t.Logf("interface %d: %.0f samples, %.0f packets a second, SNMP %.0f, difference %+.2f%%, allowed %.2f%%",
			index, samples[index], estimate, rate, (estimate/rate-1)*100, allowed*100)
		if samples[index] < 100 || math.Abs(estimate/rate-1) > allowed {
			t.Errorf("interface %d: samples stand for %.0f packets a second, SNMP counts %.0f", index, estimate, rate)
		}
	}
	if busy != 2 || ports != len(before) {
		t.Errorf("%d busy interfaces, and counters of %d of %d", busy, ports, len(before))
	}
}

// collectSFlow adds up the unicast samples until a moment by input interface,
// and counts the interfaces whose counters came.
func collectSFlow(
	t *testing.T, collector net.PacketConn, until time.Time,
) (map[int]float64, map[int]float64, int) {
	t.Helper()
	samples, packets := map[int]float64{}, map[int]float64{}
	counters := map[layers.SFlowSourceValue]bool{}
	buffer := make([]byte, 2048)
	if err := collector.SetReadDeadline(until); err != nil {
		t.Fatal(err)
	}
	for {
		length, sender, err := collector.ReadFrom(buffer)
		if err != nil {
			return samples, packets, len(counters)
		}
		if address, _ := netip.ParseAddrPort(sender.String()); address.Addr().String() != sflowAddress {
			t.Fatalf("a datagram from %s", sender)
		}
		var datagram layers.SFlowDatagram
		if err = datagram.DecodeFromBytes(buffer[:length], gopacket.NilDecodeFeedback); err != nil {
			t.Fatal(err)
		}
		for _, sample := range datagram.CounterSamples {
			counters[sample.SourceIDIndex] = true
		}
		for _, sample := range datagram.FlowSamples {
			header, ok := sample.Records[0].(layers.SFlowRawPacketFlowRecord)
			if !ok {
				t.Fatalf("a sample with %T", sample.Records[0])
			}
			ethernet, ok := header.Header.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
			if ok && ethernet.DstMAC[0]&1 == 0 {
				samples[int(sample.InputInterface)]++
				packets[int(sample.InputInterface)] += float64(sample.SamplingRate)
			}
		}
	}
}
