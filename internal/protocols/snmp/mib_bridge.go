package snmp

import (
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

func (a *Agent) initializeBridgeMIB() {
	logger := slog.Default()
	device := a.device
	if device == nil {
		return
	}

	// A capture walk carries the real BRIDGE-MIB (dot1dBaseNumPorts, the
	// dot1dBasePort→ifIndex map, STP). Synthesizing a sequential one from
	// trunk_ports on top would give ports a bogus offset-0 ifIndex mapping and
	// mislead the downstream FDB port derivation. The walk owns BRIDGE-MIB;
	// trunk_ports only drive neighbour/forwarding topology (see #862).
	if a.hasWalkContent() && a.mib.Get(dot1dBaseNumPorts) != nil {
		return
	}

	numPorts := len(device.TrunkPorts)
	if numPorts == 0 {
		numPorts = 1
	}

	macBytes := parseMACBytes(device.MACAddress.String())

	// Register dot1dBase group
	a.registerDot1dBaseGroup(numPorts, macBytes)

	// Register dot1dStp group if STP is enabled
	if device.STPConfig != nil && device.STPConfig.Enabled {
		a.registerDot1dStpGroup(device.STPConfig, numPorts, macBytes)
	}

	// Register dot1dTp group (transparent bridging)
	a.registerDot1dTpGroup(device, numPorts, macBytes)

	if a.debugLevel >= DebugLevelMinimum {
		logger.Info("Initialized BRIDGE-MIB", "device", device.Name, "ports", numPorts)
	}
}

// refreshBridgePortCounters gives each bridge port the walk maps to an ifIndex
// its dot1dTpPortTable row. The contract decides whether that row may overwrite
// one the capture already carried: only a port an authored interface sits
// behind, or any port once trunk_ports hands the agent the forwarding topology
// (signed substitution 5's scope, narrowed here by the owner on 2026-09-08).
// A port outside both keeps whatever the walk said, and gains only the columns
// the walk left bare.
func (a *Agent) refreshBridgePortCounters(contract WalkContract) {
	entry := a.mib.Get(dot1dBaseNumPorts)
	if entry == nil {
		return
	}
	numPorts, err := strconv.Atoi(oidValueString(entry))
	if err != nil || numPorts < 1 {
		return
	}
	for port := 1; port <= numPorts; port++ {
		portStr := strconv.Itoa(port)
		if a.mib.Get(dot1dBasePortIfIndex+"."+portStr) != nil {
			a.registerDot1dTpPortEntry(port, contract.substitutesBridgePort(portStr))
		}
	}
}

// registerDot1dBaseGroup registers dot1dBase OIDs.
func (a *Agent) registerDot1dBaseGroup(numPorts int, macBytes []byte) {
	a.mib.Set(dot1dBaseBridgeAddress, &OIDValue{Type: gosnmp.OctetString, Value: macBytes})
	a.mib.Set(dot1dBaseNumPorts, &OIDValue{Type: gosnmp.Integer, Value: numPorts})
	a.mib.Set(dot1dBaseType, &OIDValue{Type: gosnmp.Integer, Value: BridgeTypeTransparent})

	for portIdx := 1; portIdx <= numPorts; portIdx++ {
		a.registerDot1dBasePortEntry(portIdx)
	}
}

// registerDot1dBasePortEntry registers a single dot1dBasePortTable entry.
func (a *Agent) registerDot1dBasePortEntry(portIdx int) {
	portStr := strconv.Itoa(portIdx)
	a.mib.Set(dot1dBasePort+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: portIdx})
	a.mib.Set(dot1dBasePortIfIndex+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: portIdx})
	a.mib.Set(
		dot1dBasePortCircuit+"."+portStr,
		&OIDValue{Type: gosnmp.ObjectIdentifier, Value: "0.0"},
	)
	a.mib.Set(
		dot1dBasePortDelayExceededDiscards+"."+portStr,
		&OIDValue{Type: gosnmp.Counter32, Value: uint32(0)},
	)
	a.mib.Set(
		dot1dBasePortMtuExceededDiscards+"."+portStr,
		&OIDValue{Type: gosnmp.Counter32, Value: uint32(0)},
	)
}

// registerDot1dStpGroup registers dot1dStp OIDs when STP is enabled.
func (a *Agent) registerDot1dStpGroup(stp *config.STPConfig, numPorts int, macBytes []byte) {
	priority := int(stp.Priority())

	bridgeID := a.buildBridgeID(priority, macBytes)

	// Register STP scalars
	a.registerDot1dStpScalars(stp, priority, bridgeID)

	// Register STP port table
	for portIdx := 1; portIdx <= numPorts; portIdx++ {
		a.registerDot1dStpPortEntry(portIdx, bridgeID)
	}
}

// buildBridgeID constructs an 8-byte bridge ID from priority and MAC.
func (a *Agent) buildBridgeID(priority int, macBytes []byte) []byte {
	bridgeID := make([]byte, BridgeIDLength)
	prio := safeconv.Uint32(priority)
	bridgeID[0] = safeconv.ByteFromUint32(prio >> BitShiftByte)
	bridgeID[1] = safeconv.ByteFromUint32(prio)
	copy(bridgeID[2:], macBytes)
	return bridgeID
}

// registerDot1dStpScalars registers dot1dStp scalar OIDs.
func (a *Agent) registerDot1dStpScalars(stp *config.STPConfig, priority int, bridgeID []byte) {
	a.mib.Set(dot1dStpProtocolSpecification, &OIDValue{Type: gosnmp.Integer, Value: STPProtocolIEEE})
	a.mib.Set(dot1dStpPriority, &OIDValue{Type: gosnmp.Integer, Value: priority})
	a.mib.SetDynamic(dot1dStpTimeSinceTopologyChange, func() *OIDValue {
		return &OIDValue{Type: gosnmp.TimeTicks, Value: uptimeTicks(time.Since(a.startTime))}
	})
	a.mib.Set(dot1dStpTopChanges, &OIDValue{Type: gosnmp.Counter32, Value: uint32(0)})
	a.mib.Set(dot1dStpDesignatedRoot, &OIDValue{Type: gosnmp.OctetString, Value: bridgeID})
	a.mib.Set(dot1dStpRootCost, &OIDValue{Type: gosnmp.Integer, Value: 0})
	a.mib.Set(dot1dStpRootPort, &OIDValue{Type: gosnmp.Integer, Value: 0})

	version := 0 // stpCompatible
	if stp.Version == config.STPVersionRapid || stp.Version == config.STPVersionMultiple {
		// RSTP-MIB knows no value for MSTP, and an MST bridge speaks to a
		// rapid one as a rapid one.
		version = 2
	}
	a.mib.Set(dot1dStpVersion, &OIDValue{Type: gosnmp.Integer, Value: version})

	// STP timers (in hundredths of seconds)
	maxAge, helloTime, forwardDelay := a.getStpTimers(stp)
	a.setStpTimersInUse(maxAge, helloTime, forwardDelay)
	a.mib.Set(dot1dStpHoldTime, &OIDValue{Type: gosnmp.Integer, Value: 1})
	a.mib.Set(dot1dStpBridgeMaxAge, &OIDValue{Type: gosnmp.Integer, Value: maxAge * HundredthsPerSecond})
	a.mib.Set(dot1dStpBridgeHelloTime, &OIDValue{Type: gosnmp.Integer, Value: helloTime * HundredthsPerSecond})
	a.mib.Set(
		dot1dStpBridgeForwardDelay,
		&OIDValue{Type: gosnmp.Integer, Value: forwardDelay * HundredthsPerSecond},
	)
}

// setStpTimersInUse sets the times that apply, given in seconds. They are the
// root's; dot1dStpBridge… holds what this bridge would use as the root.
func (a *Agent) setStpTimersInUse(maxAge, helloTime, forwardDelay int) {
	a.mib.Set(dot1dStpMaxAge, &OIDValue{Type: gosnmp.Integer, Value: maxAge * HundredthsPerSecond})
	a.mib.Set(dot1dStpHelloTime, &OIDValue{Type: gosnmp.Integer, Value: helloTime * HundredthsPerSecond})
	a.mib.Set(dot1dStpForwardDelay, &OIDValue{Type: gosnmp.Integer, Value: forwardDelay * HundredthsPerSecond})
}

// getStpTimers returns STP timer values with defaults.
func (a *Agent) getStpTimers(stp *config.STPConfig) (int, int, int) {
	maxAge := int(stp.MaxAge)
	if maxAge == 0 {
		maxAge = 20
	}
	helloTime := int(stp.HelloTime)
	if helloTime == 0 {
		helloTime = 2
	}
	forwardDelay := int(stp.ForwardDelay)
	if forwardDelay == 0 {
		forwardDelay = 15
	}
	return maxAge, helloTime, forwardDelay
}

// registerDot1dStpPortEntry registers a single dot1dStpPortTable entry.
func (a *Agent) registerDot1dStpPortEntry(portIdx int, bridgeID []byte) {
	portStr := strconv.Itoa(portIdx)
	a.mib.Set(dot1dStpPort+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: portIdx})
	a.mib.Set(dot1dStpPortPriority+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: STPPortPriorityDefault})
	a.mib.Set(dot1dStpPortState+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: STPPortStateForwarding})
	a.mib.Set(dot1dStpPortEnable+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: 1})
	a.mib.Set(dot1dStpPortPathCost+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: STPPortPathCostDefault})
	a.mib.Set(
		dot1dStpPortDesignatedRoot+"."+portStr,
		&OIDValue{Type: gosnmp.OctetString, Value: bridgeID},
	)
	a.mib.Set(dot1dStpPortDesignatedCost+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: 0})
	a.mib.Set(
		dot1dStpPortDesignatedBridge+"."+portStr,
		&OIDValue{Type: gosnmp.OctetString, Value: bridgeID},
	)
	a.mib.Set(
		dot1dStpPortDesignatedPort+"."+portStr,
		&OIDValue{Type: gosnmp.OctetString, Value: []byte{0x80, safeconv.Byte(portIdx)}},
	)
	a.mib.Set(
		dot1dStpPortForwardTransitions+"."+portStr,
		&OIDValue{Type: gosnmp.Counter32, Value: uint32(1)},
	)
}

// registerDot1dTpGroup registers dot1dTp (transparent bridging) OIDs.
func (a *Agent) registerDot1dTpGroup(device *config.Device, numPorts int, macBytes []byte) {
	a.mib.Set(dot1dTpLearnedEntryDiscards, &OIDValue{Type: gosnmp.Counter32, Value: uint32(0)})
	a.mib.Set(dot1dTpAgingTime, &OIDValue{Type: gosnmp.Integer, Value: FDBAgingTimeDefault})

	// Register FDB self entry
	macIndex := macToOIDIndex(device.MACAddress.String())
	a.mib.Set(dot1dTpFdbAddress+"."+macIndex, &OIDValue{Type: gosnmp.OctetString, Value: macBytes})
	a.mib.Set(dot1dTpFdbPort+"."+macIndex, &OIDValue{Type: gosnmp.Integer, Value: 0})
	a.mib.Set(dot1dTpFdbStatus+"."+macIndex, &OIDValue{Type: gosnmp.Integer, Value: FDBStatusSelf})

	// Register port table entries
	for portIdx := 1; portIdx <= numPorts; portIdx++ {
		a.registerDot1dTpPortEntry(portIdx, true)
	}
}

// registerDot1dTpPortEntry registers a single dot1dTpPortTable entry. With
// overwrite false it only fills columns the MIB does not already hold, so a
// capture's own row survives.
func (a *Agent) registerDot1dTpPortEntry(portIdx int, overwrite bool) {
	portStr := strconv.Itoa(portIdx)
	set := func(oid string, value *OIDValue) {
		if overwrite || a.mib.Get(oid) == nil {
			a.mib.Set(oid, value)
		}
	}
	setDynamic := func(oid string, value func() *OIDValue) {
		if overwrite || a.mib.Get(oid) == nil {
			a.mib.SetDynamic(oid, value)
		}
	}

	set(dot1dTpPort+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: portIdx})
	set(dot1dTpPortMaxInfo+"."+portStr, &OIDValue{Type: gosnmp.Integer, Value: DefaultMTU})
	setDynamic(dot1dTpPortInFrames+"."+portStr, func() *OIDValue {
		stats := a.interfaceSnapshot(a.interfaceNameForBridgePort(portStr))
		return &OIDValue{Type: gosnmp.Counter32, Value: safeUint32FromUint64(stats.inUcast + stats.inNUcast)}
	})
	setDynamic(dot1dTpPortOutFrames+"."+portStr, func() *OIDValue {
		stats := a.interfaceSnapshot(a.interfaceNameForBridgePort(portStr))
		return &OIDValue{Type: gosnmp.Counter32, Value: safeUint32FromUint64(stats.outUcast + stats.outNUcast)}
	})
	set(
		dot1dTpPortInDiscards+"."+portStr,
		&OIDValue{Type: gosnmp.Counter32, Value: uint32(0)},
	)
}

func (a *Agent) interfaceNameForBridgePort(port string) string {
	entry := a.mib.Get(dot1dBasePortIfIndex + "." + port)
	if entry == nil {
		return ""
	}
	index := oidValueString(entry)
	if name := a.mib.Get(ifName + "." + index); name != nil {
		return oidValueString(name)
	}
	if name := a.mib.Get(ifDescr + "." + index); name != nil {
		return oidValueString(name)
	}
	return ""
}

// macToOIDIndex converts a MAC address to OID index format (decimal octets separated by dots).
func macToOIDIndex(mac string) string {
	macBytes := parseMACBytes(mac)

	parts := make([]string, MACAddressOctets)

	for i, b := range macBytes {
		parts[i] = strconv.FormatUint(uint64(b), 10)
	}

	return strings.Join(parts, ".")
}
