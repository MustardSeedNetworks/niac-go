package sflow_test

import (
	"bytes"
	"encoding/binary"
	"math"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/sflow"
)

const (
	tick      = 250 * time.Millisecond
	noLimit   = 1e12
	pc        = "10.0.0.11"
	server    = "10.0.0.22"
	thisAgent = 0x3fffffff
)

func pcMAC() [6]byte { return [6]byte{2, 0, 0, 0, 0, 0x11} }

func switchWith(sampling uint32, indexes ...uint32) sflow.Device {
	device := sflow.Device{
		Name: "sw-1", Addresses: []netip.Addr{netip.MustParseAddr("10.0.0.1")},
		Sampling: sampling, MACs: map[netip.Addr][6]byte{netip.MustParseAddr(pc): pcMAC()},
	}
	for _, index := range indexes {
		device.Ports = append(device.Ports, sflow.Port{Index: index})
	}
	return device
}

// load is what two ports count in one tick; everything goes from the first to
// the second.
func load(first, second uint32, packets, unicast, broadcast, octets uint64) []sflow.Counted {
	return []sflow.Counted{{
		Index: first, InPackets: packets, InUnicast: unicast, InOctets: octets,
		Hosts:       []netip.Addr{netip.MustParseAddr(pc)},
		InBroadcast: broadcast,
	}, {
		Index: second, OutOctets: octets, Hosts: []netip.Addr{netip.MustParseAddr(server)},
	}}
}

// decode reads datagrams with gopacket, which shares no code with this package.
func decode(t *testing.T, datagrams [][]byte) []layers.SFlowDatagram {
	t.Helper()
	result := make([]layers.SFlowDatagram, 0, len(datagrams))
	for _, data := range datagrams {
		var datagram layers.SFlowDatagram
		if err := datagram.DecodeFromBytes(data, gopacket.NilDecodeFeedback); err != nil {
			t.Fatal(err)
		}
		if got := len(datagram.FlowSamples) + len(datagram.CounterSamples); got != int(datagram.SampleCount) {
			t.Fatalf("%d of %d samples read", got, datagram.SampleCount)
		}
		if len(data) > 1400 {
			t.Fatalf("a datagram of %d bytes", len(data))
		}
		result = append(result, datagram)
	}
	return result
}

func flowSamples(datagrams []layers.SFlowDatagram) []layers.SFlowFlowSample {
	var result []layers.SFlowFlowSample
	for _, datagram := range datagrams {
		result = append(result, datagram.FlowSamples...)
	}
	return result
}

func rawHeader(t *testing.T, sample layers.SFlowFlowSample) layers.SFlowRawPacketFlowRecord {
	t.Helper()
	header, ok := sample.Records[0].(layers.SFlowRawPacketFlowRecord)
	if !ok {
		t.Fatalf("the first record is %T, not the packet's header", sample.Records[0])
	}
	return header
}

// A skip is drawn evenly from 1 to 2N-1. Its mean is N and its variance
// (N^2-N)/3, so of P packets k = P/N are sampled with a variance of
// P(N^2-N)/3N^3, which is just under k/3. The estimate of the packets is off by
// at most four standard deviations of 1/sqrt(3k) of it in all but one of 16,000
// runs. The average of 100 runs has a tenth of that, which would show a bias.
func TestSamplesTimesRateEstimatesThePackets(t *testing.T) {
	const packets, octets, broadcast, ticks, runs = 100_003, 90_002_700, 1_000, 20, 100
	const unicast = packets - 5_000
	for _, rate := range []uint32{1000, 4096} {
		expected := float64(packets) * ticks / float64(rate)
		deviation := 1 / math.Sqrt(3*expected)
		var average, averageOctets float64
		for run := range runs {
			agent := sflow.NewAgent(switchWith(rate, 1, 2), strconv.Itoa(run))
			samples, sampledOctets := 0, 0
			for range ticks {
				agent.Sample(load(1, 2, packets, unicast, broadcast, octets), tick, noLimit)
				for _, sample := range flowSamples(decode(t, agent.Datagrams(0))) {
					samples++
					sampledOctets += int(rawHeader(t, sample).FrameLength)
				}
			}
			off := float64(samples)/expected - 1
			if math.Abs(off) > 4*deviation {
				t.Errorf("rate %d, run %d: %d samples, %.2f%% off, want within %.2f%%",
					rate, run, samples, off*100, 400*deviation)
			}
			average += off / runs
			averageOctets += (float64(sampledOctets)*float64(rate)/(octets*ticks) - 1) / runs
		}
		// Every frame has the average length to within an octet.
		allowed := 4 * deviation / math.Sqrt(runs)
		if math.Abs(average) > allowed || math.Abs(averageOctets) > allowed+0.0001 {
			t.Errorf("rate %d: on average %.4f%% of the packets and %.4f%% of the octets off, want within %.4f%%",
				rate, average*100, averageOctets*100, allowed*100)
		}
	}
}

func TestEveryPacketIsSampledAtRateOne(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1, 1, 2), "")
	agent.Sample(load(1, 2, 57, 57, 0, 5700), tick, noLimit)
	if got := len(flowSamples(decode(t, agent.Datagrams(0)))); got != 57 {
		t.Errorf("%d of 57 packets sampled", got)
	}
}

// The numbers a collector uses to notice what it missed.
func TestSequencesAndPoolCountOn(t *testing.T) {
	agent := sflow.NewAgent(switchWith(100, 1, 2), "")
	var datagrams []layers.SFlowDatagram
	for range 20 {
		agent.Sample(load(1, 2, 10_000, 10_000, 0, 9_000_000), tick, noLimit)
		datagrams = append(datagrams, decode(t, agent.Datagrams(1<<32+1234))...)
	}
	for index, datagram := range datagrams {
		if datagram.SequenceNumber != uint32(index+1) || datagram.AgentUptime != 1234 {
			t.Fatalf("datagram %d at %d ms, want %d at 1234", datagram.SequenceNumber, datagram.AgentUptime, index+1)
		}
		if !datagram.AgentAddress.Equal(net.IPv4(10, 0, 0, 1)) {
			t.Fatalf("agent %s", datagram.AgentAddress)
		}
	}
	var pool uint32
	samples := flowSamples(datagrams)
	for index, sample := range samples {
		skipped := sample.SamplePool - pool
		if sample.SequenceNumber != uint32(index+1) || skipped < 1 || skipped > 199 {
			t.Fatalf("sample %d after %d packets, want %d after 1 to 199", sample.SequenceNumber, skipped, index+1)
		}
		pool = sample.SamplePool
	}
	if pool > 200_000 || pool <= 200_000-199 {
		t.Errorf("the last pool is %d of 200000 packets", pool)
	}
}

func TestASampleShowsAPacketOfTheConversation(t *testing.T) {
	agent := sflow.NewAgent(switchWith(10, 3, 7), "")
	agent.Sample(load(3, 7, 5000, 5000, 0, 2_500_000), tick, noLimit)
	samples := flowSamples(decode(t, agent.Datagrams(0)))
	for _, sample := range samples {
		if sample.SourceIDIndex != 3 || sample.InputInterface != 3 || sample.OutputInterface != 7 ||
			sample.SamplingRate != 10 || sample.Dropped != 0 || sample.RecordCount != 1 {
			t.Fatalf("sample %+v", sample)
		}
		header := rawHeader(t, sample)
		if header.FrameLength != 500 || header.PayloadRemoved != 4 {
			t.Fatalf(
				"a frame of %d with %d removed, want 500 and the 4 of its check",
				header.FrameLength,
				header.PayloadRemoved,
			)
		}
		ethernet := header.Header.Layer(layers.LayerTypeEthernet).(*layers.Ethernet)
		ip := header.Header.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
		mac := pcMAC()
		if !bytes.Equal(ethernet.SrcMAC, mac[:]) || ip.SrcIP.String() != pc || ip.DstIP.String() != server {
			t.Fatalf("from %s %s to %s", ethernet.SrcMAC, ip.SrcIP, ip.DstIP)
		}
		if ip.Length != 500-18 || onesComplement(ip.Contents) != 0xffff {
			t.Fatalf("an IP packet of %d with checksum %#x", ip.Length, ip.Checksum)
		}
		if segment, ok := header.Header.Layer(layers.LayerTypeTCP).(*layers.TCP); ok &&
			(segment.SYN || segment.FIN || !segment.ACK) {
			t.Fatal("a packet from the middle of a connection opens or closes it")
		}
	}
	if len(samples) < 400 {
		t.Fatalf("only %d samples", len(samples))
	}
}

func onesComplement(data []byte) uint32 {
	var sum uint32
	for ; len(data) > 1; data = data[2:] {
		sum += uint32(binary.BigEndian.Uint16(data))
	}
	return sum&0xffff + sum>>16
}

func TestGroupPacketsHaveTheirShare(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1, 1, 2), "")
	agent.Sample(load(1, 2, 20_000, 17_000, 1_000, 18_000_000), tick, noLimit)
	counts := map[string]int{}
	for _, sample := range flowSamples(decode(t, agent.Datagrams(0))) {
		to := rawHeader(t, sample).Header.Layer(layers.LayerTypeEthernet).(*layers.Ethernet).DstMAC
		switch {
		case bytes.Equal(to, layers.EthernetBroadcast):
			counts["broadcast"]++
		case to[0]&1 == 1:
			counts["multicast"]++
		default:
			counts["unicast"]++
			continue
		}
		if sample.OutputInterface != 0 {
			t.Fatalf("a %s packet went out through %d, which NIAC cannot know", to, sample.OutputInterface)
		}
	}
	// Four standard deviations of a binomial share.
	for kind, share := range map[string]float64{"unicast": 0.85, "multicast": 0.10, "broadcast": 0.05} {
		if off := math.Abs(float64(counts[kind]) - 20_000*share); off > 4*math.Sqrt(20_000*share*(1-share)) {
			t.Errorf("%d %s packets of 20000, want about %.0f", counts[kind], kind, 20_000*share)
		}
	}
}

func TestTrafficForTheDeviceItselfSaysSo(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1, 1, 2), "")
	counted := load(1, 2, 10, 10, 0, 9000)
	counted[1].OutOctets = 0
	agent.Sample(counted, tick, noLimit)
	for _, sample := range flowSamples(decode(t, agent.Datagrams(0))) {
		if sample.OutputInterface != thisAgent {
			t.Fatalf("output %#x, want %#x", sample.OutputInterface, thisAgent)
		}
	}
}

func TestIPv6AndVLANs(t *testing.T) {
	device := switchWith(1, 1, 2)
	device.Ports[0].VLAN, device.Ports[1].VLAN = 20, 30
	agent := sflow.NewAgent(device, "")
	counted := load(1, 2, 10, 10, 0, 640)
	counted[0].Hosts = []netip.Addr{netip.MustParseAddr("2001:db8::11")}
	counted[1].Hosts = []netip.Addr{netip.MustParseAddr("2001:db8::22")}
	agent.Sample(counted, tick, noLimit)
	samples := flowSamples(decode(t, agent.Datagrams(0)))
	for _, sample := range samples {
		header := rawHeader(t, sample)
		if header.Header.Layer(layers.LayerTypeIPv6) == nil {
			t.Fatal("no IPv6 header")
		}
		if int(header.FrameLength) < int(header.HeaderLength)+4 {
			t.Fatalf("a frame of %d holds a header of %d", header.FrameLength, header.HeaderLength)
		}
		vlans := sample.Records[1].(layers.SFlowExtendedSwitchFlowRecord)
		if vlans.IncomingVLAN != 20 || vlans.OutgoingVLAN != 30 {
			t.Fatalf("VLANs %d and %d", vlans.IncomingVLAN, vlans.OutgoingVLAN)
		}
	}
	if len(samples) != 10 {
		t.Fatalf("%d samples", len(samples))
	}
}

// The specification allows one encoding for all of a device's interfaces.
func TestOneHighInterfaceNumberExpandsThemAll(t *testing.T) {
	for _, test := range []struct {
		second        uint32
		flow, counter uint32
	}{{1<<24 - 1, 1, 2}, {1 << 24, 3, 4}, {436_207_616, 3, 4}} {
		agent := sflow.NewAgent(switchWith(1, 5, test.second), "")
		agent.Sample(load(5, test.second, 10, 10, 0, 9000), tick, noLimit)
		agent.AddCounters(0, sflow.Counters{})
		agent.AddCounters(1, sflow.Counters{})
		var formats, sources []uint32
		for _, datagram := range decode(t, agent.Datagrams(0)) {
			for _, sample := range datagram.FlowSamples {
				formats = append(formats, uint32(sample.Format))
				if sample.SourceIDIndex != 5 || sample.InputInterface != 5 || sample.OutputInterface != test.second {
					t.Fatalf(
						"interfaces %d, %d, %d",
						sample.SourceIDIndex,
						sample.InputInterface,
						sample.OutputInterface,
					)
				}
			}
			for _, sample := range datagram.CounterSamples {
				formats = append(formats, uint32(sample.Format))
				sources = append(sources, uint32(sample.SourceIDIndex))
			}
		}
		if !slices.Equal(sources, []uint32{5, test.second}) {
			t.Errorf("counters of %v, want 5 and %d", sources, test.second)
		}
		want := append(slices.Repeat([]uint32{test.flow}, 10), test.counter, test.counter)
		if !slices.Equal(formats, want) {
			t.Errorf("with interface %d: formats %v, want %v", test.second, formats, want)
		}
	}
}

func TestCountersAreWrittenAsTheyAre(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1, 9), "")
	agent.AddCounters(0, sflow.Counters{
		Type: 6, Speed: 10_000_000_000, Direction: sflow.FullDuplex, AdminUp: true,
		InOctets: 1 << 40, InUnicast: 1<<32 + 2, InMulticast: 3, InBroadcast: 4, InDiscards: 5, InErrors: 6,
		InUnknownProtocols: sflow.Unknown, OutOctets: 1 << 41, OutUnicast: 8, OutMulticast: 9, OutBroadcast: 10,
		OutDiscards: 11, OutErrors: 12, Promiscuous: 2,
	})
	agent.AddCounters(0, sflow.Counters{InOctets: sflow.Unknown})
	samples := decode(t, agent.Datagrams(0))[0].CounterSamples
	first := samples[0].Records[0].(layers.SFlowGenericInterfaceCounters)
	want := layers.SFlowGenericInterfaceCounters{
		SFlowBaseCounterRecord: first.SFlowBaseCounterRecord,
		IfIndex:                9, IfType: 6, IfSpeed: 10_000_000_000, IfDirection: 1, IfStatus: 1,
		IfInOctets: 1 << 40, IfInUcastPkts: 2, IfInMulticastPkts: 3, IfInBroadcastPkts: 4, IfInDiscards: 5,
		IfInErrors: 6, IfInUnknownProtos: math.MaxUint32, IfOutOctets: 1 << 41, IfOutUcastPkts: 8,
		IfOutMulticastPkts: 9, IfOutBroadcastPkts: 10, IfOutDiscards: 11, IfOutErrors: 12, IfPromiscuousMode: 2,
	}
	if first != want {
		t.Errorf("counters\n%+v, want\n%+v", first, want)
	}
	if second := samples[1].Records[0].(layers.SFlowGenericInterfaceCounters); samples[0].SequenceNumber != 1 ||
		samples[1].SequenceNumber != 2 || second.IfInOctets != math.MaxUint64 {
		t.Errorf(
			"samples %d and %d, unknown octets %d",
			samples[0].SequenceNumber,
			samples[1].SequenceNumber,
			second.IfInOctets,
		)
	}
}

func TestEveryPortsCountersComeOnceAnIntervalAndNotTogether(t *testing.T) {
	indexes := make([]uint32, 200)
	for index := range indexes {
		indexes[index] = uint32(index + 1)
	}
	agent := sflow.NewAgent(switchWith(1000, indexes...), "")
	for round := range 3 {
		seen, most := map[int]int{}, 0
		for range int(sflow.CounterInterval / tick) {
			due := agent.DueCounters(tick)
			most = max(most, len(due))
			for _, port := range due {
				seen[port]++
			}
		}
		if len(seen) != len(indexes) || most > 12 {
			t.Errorf("round %d: %d ports, up to %d at once", round, len(seen), most)
		}
	}
}

// Too many samples double the rate. It stays there when the load is gone, and
// only a device that starts again goes back.
func TestTheRateDoublesAndStays(t *testing.T) {
	const limit = 100
	device := switchWith(1000, 1, 2)
	agent := sflow.NewAgent(device, "")
	agent.Sample(load(1, 2, 20_000, 20_000, 0, 18_000_000), tick, limit)
	if agent.Rate() != 1000 {
		t.Fatalf("rate %d within the limit", agent.Rate())
	}
	agent.Datagrams(0)
	samples := 0
	const seconds = 100
	for second := range seconds {
		for range 4 {
			agent.Sample(load(1, 2, 100_000, 100_000, 0, 90_000_000), tick, limit)
			for _, sample := range flowSamples(decode(t, agent.Datagrams(0))) {
				samples++
				if sample.SamplingRate != agent.Rate() {
					t.Fatalf("a sample says %d at a rate of %d", sample.SamplingRate, agent.Rate())
				}
			}
		}
		if second > 1 && agent.Rate() != 4000 {
			t.Fatalf("rate %d, want 4000: 400000 packets a second and a limit of %d", agent.Rate(), limit)
		}
	}
	if samples > seconds*limit*11/10 {
		t.Errorf("%d samples in %d seconds with a limit of %d", samples, seconds, limit)
	}
	for range 1000 {
		agent.Sample(load(1, 2, 1, 1, 0, 900), tick, limit)
	}
	if agent.Rate() != 4000 {
		t.Errorf("the rate went back to %d by itself", agent.Rate())
	}
	if again := sflow.NewAgent(device, "").Rate(); again != 1000 {
		t.Errorf("rate %d after a restart", again)
	}
}

// The share of many devices is less than one sample a second, and a load that
// arrives in lumps is not more than one that does not.
func TestLumpsDoNotRaiseTheRate(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1000, 1, 2), "")
	for turn := range 400 {
		packets := uint64(0)
		if turn%4 == 0 {
			packets = 450
		}
		agent.Sample(load(1, 2, packets, packets, 0, packets*900), tick, 0.5)
	}
	if agent.Rate() != 1000 {
		t.Errorf("rate %d for 450 packets a second and half a sample allowed", agent.Rate())
	}
}

// A computer that stalls must not send samples of what is long over. They count
// as dropped, so a collector knows, and the pool goes on.
func TestOldSamplesAreDroppedAndCounted(t *testing.T) {
	agent := sflow.NewAgent(switchWith(1, 1, 2), "")
	agent.Sample(load(1, 2, 1000, 1000, 0, 900_000), sflow.MaxAge, noLimit)
	if got := len(flowSamples(decode(t, agent.Datagrams(0)))); got != 1000 || agent.Drops() != 0 {
		t.Fatalf("%d samples, %d dropped without a stall", got, agent.Drops())
	}
	agent.Sample(load(1, 2, 1000, 1000, 0, 900_000), 5*sflow.MaxAge, noLimit)
	samples := flowSamples(decode(t, agent.Datagrams(0)))
	if len(samples) != 200 || agent.Drops() != 800 {
		t.Fatalf("%d samples and %d dropped, want the last fifth", len(samples), agent.Drops())
	}
	if first := samples[0]; first.Dropped != 800 || first.SamplePool != 1801 || first.SequenceNumber != 1001 {
		t.Errorf(
			"after the stall: %d dropped, pool %d, sequence %d",
			first.Dropped,
			first.SamplePool,
			first.SequenceNumber,
		)
	}
}
