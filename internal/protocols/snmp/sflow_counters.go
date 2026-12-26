package snmp

import (
	"math"
	"strconv"

	"github.com/MustardSeedNetworks/niac-go/internal/sflow"
)

// SFlowCounters is what a poller reads now in an interface's rows of IF-MIB.
func (a *Agent) SFlowCounters(index int) sflow.Counters {
	a.syncDeviceStateMIBs()
	a.mu.RLock()
	defer a.mu.RUnlock()
	suffix := "." + strconv.Itoa(index)
	number := func(column string) uint64 { return oidCounterValue(a.mib.Get(column + suffix)) }
	// The first column that the device has. The others are narrower.
	counter := func(columns ...string) uint64 {
		for _, column := range columns {
			if value := a.mib.Get(column + suffix); value != nil {
				return oidCounterValue(value)
			}
		}
		return sflow.Unknown
	}
	speed := number(ifSpeed)
	if megabits := number(ifHighSpeed); megabits > 0 && (speed == 0 || speed == math.MaxUint32) {
		speed = megabits * MicrosPerSec
	}
	var direction sflow.Direction
	switch number(dot3StatsDuplexStatus) {
	case DuplexFull:
		direction = sflow.FullDuplex
	case duplexHalf:
		direction = sflow.HalfDuplex
	}
	return sflow.Counters{
		Type: number(ifType), Speed: speed, Direction: direction,
		AdminUp: number(ifAdminStatus) == 1, OperUp: number(ifOperStatus) == 1,
		InOctets: counter(ifHCInOctets, ifInOctets), InUnicast: counter(ifHCInUcastPkts, ifInUcastPkts),
		InMulticast: counter(ifHCInMulticastPkts, ifInMulticastPkts),
		InBroadcast: counter(ifHCInBroadcastPkts, ifInBroadcastPkts),
		InDiscards:  counter(ifInDiscards), InErrors: counter(ifInErrors),
		InUnknownProtocols: counter(ifInUnknownProtos),
		OutOctets:          counter(ifHCOutOctets, ifOutOctets), OutUnicast: counter(ifHCOutUcastPkts, ifOutUcastPkts),
		OutMulticast: counter(ifHCOutMulticastPkts, ifOutMulticastPkts),
		OutBroadcast: counter(ifHCOutBroadcastPkts, ifOutBroadcastPkts),
		OutDiscards:  counter(ifOutDiscards), OutErrors: counter(ifOutErrors),
		Promiscuous: number(ifPromiscuousMode),
	}
}
