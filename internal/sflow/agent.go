// Package sflow samples the packets a device's interfaces counted and writes
// the samples as sFlow version 5 datagrams, https://sflow.org/sflow_version_5.txt.
//
// sFlow is a registered trademark of InMon Corp.
package sflow

import (
	"hash/fnv"
	"math"
	"net/netip"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/flows"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

const (
	// MaxAge is how old a sample may be when Sample returns it. A sample has to
	// be on its way within a second, and what sends it needs the rest.
	MaxAge = 500 * time.Millisecond
	// CounterInterval is how often each port's counters are sent.
	CounterInterval = 20 * time.Second

	rateWindow = time.Second
	// compactIndexes are the interface numbers the compact encoding has room
	// for. A device with a higher one uses the expanded encoding for all.
	compactIndexes = 1 << 24
	highestRate    = 1 << 31
)

// Device is what samples. Its first address names it to the collector.
type Device struct {
	flows.Device

	// Sampling is one sample in how many packets, at first.
	Sampling uint32
	// MACs are the hardware addresses that are known.
	MACs map[netip.Addr][6]byte
	// Ports are the interfaces, in the order Sample gets what they counted.
	Ports []Port
}

// Port is what does not change about an interface. VLAN is zero where frames
// do not all belong to one.
type Port struct {
	Index uint32
	VLAN  uint16
}

// Counted is what a port counted since the last call of Sample.
type Counted struct {
	flows.Port

	InBroadcast uint64
}

// Agent is the sampling side of one device. A new one is what a collector sees
// as a device that has restarted.
type Agent struct {
	device   Device
	expanded bool
	random   random
	rate     uint32
	sources  []source
	sequence uint32
	// packets came in since the start of the window, which decides about the
	// sampling rate.
	packets uint64
	window  time.Duration
	pending [][]byte
}

// source is one interface in the numbering of its samples.
type source struct {
	// skip is how many packets pass before the next one is sampled.
	skip            uint64
	pool, drops     uint32
	flowSequence    uint32
	counterSequence uint32
	untilCounters   time.Duration
}

// NewAgent returns the agent of a device that starts now. The seed decides
// which packets it samples.
func NewAgent(device Device, seed string) *Agent {
	sum := fnv.New64a()
	_, _ = sum.Write([]byte(seed))
	agent := &Agent{
		device: device, random: random(sum.Sum64()), rate: max(device.Sampling, 1),
		sources:  make([]source, len(device.Ports)),
		expanded: slices.ContainsFunc(device.Ports, func(port Port) bool { return port.Index >= compactIndexes }),
	}
	for index := range agent.sources {
		agent.sources[index].skip = agent.nextSkip()
		// Ports start at different times, or all counters would go at once.
		agent.sources[index].untilCounters = agent.random.wait(CounterInterval)
	}
	return agent
}

// Rate is the sampling rate now.
func (a *Agent) Rate() uint32 { return a.rate }

// Drops is how many packets were picked too late to be reported.
func (a *Agent) Drops() uint32 {
	var total uint32
	for index := range a.sources {
		total += a.sources[index].drops
	}
	return total
}

// nextSkip draws from 1 to twice the rate less one, evenly, so the mean is the
// rate and every number in between is possible.
func (a *Agent) nextSkip() uint64 { return a.random.below(2*uint64(a.rate)-1) + 1 }

// Sample picks among the packets the ports counted in the time that just
// passed, and keeps the samples for Datagrams. If that would be more than limit
// a second, the sampling rate doubles until it fits, and it never comes down
// again.
//
// The packets are taken as spread evenly over the time. What is older than
// MaxAge is counted as dropped, not reported late.
func (a *Agent) Sample(counted []Counted, passed time.Duration, limit float64) {
	a.fitRate(counted, passed, limit)
	ports := make([]flows.Port, len(counted))
	for index := range counted {
		ports[index] = counted[index].Port
	}
	for index := range counted {
		from := &a.sources[index]
		packets := counted[index].InPackets
		tooOld := uint64(0)
		if passed > MaxAge {
			tooOld = uint64(float64(packets) * (1 - float64(MaxAge)/float64(passed)))
		}
		at := uint64(0)
		for from.skip <= packets-at {
			at += from.skip
			from.pool += low32(from.skip)
			from.skip = a.nextSkip()
			if at <= tooOld {
				from.drops++
				continue
			}
			from.flowSequence++
			a.add(a.flowSample(from, index, a.pick(ports, index, &counted[index])))
		}
		from.skip -= packets - at
		from.pool += low32(packets - at)
	}
}

func (a *Agent) fitRate(counted []Counted, passed time.Duration, limit float64) {
	for index := range counted {
		a.packets += counted[index].InPackets
	}
	a.window += passed
	allowed := limit * max(a.window, rateWindow).Seconds()
	fits := func() bool { return float64(a.packets)/float64(a.rate) <= allowed }
	if !fits() {
		for !fits() && a.rate < highestRate {
			a.rate *= 2
		}
		for index := range a.sources {
			a.sources[index].skip = a.nextSkip()
		}
	}
	if a.window >= rateWindow {
		a.packets, a.window = 0, 0
	}
}

// DueCounters are the ports whose counters are to be sent now.
func (a *Agent) DueCounters(passed time.Duration) []int {
	var due []int
	for index := range a.sources {
		from := &a.sources[index]
		from.untilCounters -= passed
		if from.untilCounters <= 0 {
			from.untilCounters = max(from.untilCounters+CounterInterval, 0)
			due = append(due, index)
		}
	}
	return due
}

// AddCounters keeps one port's counters for Datagrams.
func (a *Agent) AddCounters(index int, counters Counters) {
	a.sources[index].counterSequence++
	a.add(a.counterSample(&a.sources[index], index, counters))
}

func (a *Agent) add(sample []byte) { a.pending = append(a.pending, sample) }

// random is SplitMix64. Which packets are sampled is no secret, and a seed
// makes it repeatable.
type random uint64

func (r *random) next() uint64 {
	const step, first, second = 0x9e3779b97f4a7c15, 0xbf58476d1ce4e5b9, 0x94d049bb133111eb
	*r += step
	value := uint64(*r)
	value = (value ^ value>>30) * first
	value = (value ^ value>>27) * second
	return value ^ value>>31
}

// below returns a number under limit. The limits here are far below 2^64, so
// the remainder favors no number noticeably.
func (r *random) below(limit uint64) uint64 { return r.next() % limit }

// wait returns a time shorter than longest, in whole milliseconds.
func (r *random) wait(longest time.Duration) time.Duration {
	return time.Duration(low32(r.next())%safeconv.Uint32FromInt64(longest.Milliseconds())) * time.Millisecond
}

func (r *random) word16() uint16 { return uint16(r.next() & math.MaxUint16) }

func low32(value uint64) uint32 { return uint32(value & math.MaxUint32) }
