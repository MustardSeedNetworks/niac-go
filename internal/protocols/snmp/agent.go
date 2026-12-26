// Package snmp implements SNMP agent functionality including MIB management and trap sending.
package snmp

import (
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/deviceclass"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"

	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp/synth"
)

const (
	// unknownPlaceholder is used as a fallback value when actual data is unavailable.
	unknownPlaceholder = "Unknown"

	minimumDefaultUptime = 30 * 24 * time.Hour
	defaultUptimeSpread  = 330 * 24 * time.Hour
)

// Package-local aliases for exported constants.
const (
	debugLevelVerbose = DebugLevelVerbose
	debugLevelDebug   = DebugLevelDebug
	minRedactLen      = MinRedactLen
)

// Agent represents an SNMP agent instance for a device.
type Agent struct {
	device                  *config.Device
	mib                     *MIB
	community               string
	startTime               time.Time
	uptimeBase              time.Duration
	debugLevel              int
	logger                  *slog.Logger
	mu                      sync.RWMutex
	stats                   snmpStats
	protocolStats           *ProtocolTelemetry
	deviceState             *devicestate.Store
	stateMIBVersion         atomic.Uint64
	stateIPOIDs             map[string]struct{}
	walkFaultName           string
	walkFaultIndex          string
	resourceFaultBindings   map[string]resourceFaultBinding
	interfaceChangeBindings map[string]interfaceChangeBinding
	deviceActionBindings    map[string]deviceActionBinding
	// poe is the published per-port power picture. It is an atomic pointer
	// because the POWER-ETHERNET-MIB columns that read it are dynamic OIDs,
	// which the MIB calls while holding its own lock; a mutex here would order
	// the two locks against the way the rest of the agent takes them.
	poe atomic.Pointer[poePower]
	// poeSynthesized is set once NIAC registers the PSE table itself. A table
	// loaded from a capture leaves it false: its rows are the capture's, and
	// nothing a fault changes would show in them.
	poeSynthesized bool
	// servesDot11Clients is set once NIAC owns the association tables, so a
	// change in who is associated rebuilds them. A capture that carried its own
	// leaves it false.
	servesDot11Clients bool
	// joined are the APs that joined this device as their wireless
	// controller; empty on anything that is not one.
	joined []joinedAccessPoint
	links  linkState
	// leftOut is what the walks of this agent lost, for the operator to see.
	leftOut LeftOut
}

// NewAgent creates a new SNMP agent for a device using the device's community.
func NewAgent(device *config.Device, debugLevel int) *Agent {
	community := config.DefaultSNMPCommunity
	if device != nil && device.SNMPConfig.Community != "" {
		community = device.SNMPConfig.Community
	}

	return NewAgentWithCommunity(device, community, debugLevel)
}

// NewAgentWithCommunity creates a new SNMP agent for a device with a specific community.
func NewAgentWithCommunity(device *config.Device, community string, debugLevel int) *Agent {
	return NewAgentWithCommunityAndTelemetry(device, community, debugLevel, NewProtocolTelemetry())
}

// NewAgentWithCommunityAndTelemetry creates an agent backed by shared per-device telemetry.
func NewAgentWithCommunityAndTelemetry(
	device *config.Device,
	community string,
	debugLevel int,
	telemetry *ProtocolTelemetry,
) *Agent {
	agent := &Agent{
		device:        device,
		mib:           NewMIB(),
		community:     community,
		startTime:     telemetry.startedAt,
		uptimeBase:    simulatedUptimeBase(device),
		debugLevel:    debugLevel,
		logger:        slog.Default(),
		protocolStats: telemetry,
	}
	if agent.community == "" {
		agent.community = config.DefaultSNMPCommunity
	}

	// Initialize standard MIB-II system objects
	agent.initializeSystemMIB()
	agent.initializeSNMPMIB()
	agent.initializeNeighborMIBs()
	agent.refreshAuthoredInterfaceMIBs()
	agent.initializeMIBIIProtocolGroups()
	agent.initializePoEMIB()
	agent.initializeDot11MIB()
	agent.initializeDot11ClientMIB()
	agent.initializePrinterMIB()
	agent.initializeUPSMIB()
	agent.protocolStats.attachMIB(agent.mib)

	return agent
}

// initializeSystemMIB initializes standard MIB-II system group OIDs.
func (a *Agent) initializeSystemMIB() {
	profile := systemProfile(a.device)

	// sysDescr (1.3.6.1.2.1.1.1.0)
	sysDescr := a.device.SNMPConfig.SysDescr
	if sysDescr == "" {
		sysDescr = a.device.Properties["sysDescr"]
	}
	if sysDescr == "" {
		sysDescr = fmt.Sprintf("%s %s", a.device.Type, a.device.Name)
	}

	a.mib.Set("1.3.6.1.2.1.1.1.0", &OIDValue{
		Type:  gosnmp.OctetString,
		Value: sysDescr,
	})

	// sysObjectID (1.3.6.1.2.1.1.2.0)
	sysObjectID := a.device.Properties["sysObjectID"]
	if sysObjectID == "" {
		sysObjectID = profile.SysObjectID
	}

	a.mib.Set("1.3.6.1.2.1.1.2.0", &OIDValue{
		Type:  gosnmp.ObjectIdentifier,
		Value: sysObjectID,
	})

	// sysUpTime (1.3.6.1.2.1.1.3.0) - TimeTicks (hundredths of second)
	a.mib.SetDynamic("1.3.6.1.2.1.1.3.0", func() *OIDValue {
		return &OIDValue{
			Type:  gosnmp.TimeTicks,
			Value: a.sysUpTimeTicks(),
		}
	})

	// sysContact (1.3.6.1.2.1.1.4.0)
	sysContact := a.device.SNMPConfig.SysContact
	if sysContact == "" {
		sysContact = a.device.Properties["sysContact"]
	}
	if sysContact == "" {
		sysContact = "admin@example.com"
	}

	a.mib.Set("1.3.6.1.2.1.1.4.0", &OIDValue{
		Type:  gosnmp.OctetString,
		Value: sysContact,
	})

	// sysName (1.3.6.1.2.1.1.5.0)
	sysName := a.device.SNMPConfig.SysName
	if sysName == "" {
		sysName = a.device.Properties["sysName"]
	}
	if sysName == "" {
		sysName = a.device.Name
	}

	a.mib.Set("1.3.6.1.2.1.1.5.0", &OIDValue{
		Type:  gosnmp.OctetString,
		Value: sysName,
	})

	// sysLocation (1.3.6.1.2.1.1.6.0)
	sysLocation := a.device.SNMPConfig.SysLocation
	if sysLocation == "" {
		sysLocation = a.device.Properties["sysLocation"]
	}
	if sysLocation == "" {
		sysLocation = unknownPlaceholder
	}

	a.mib.Set("1.3.6.1.2.1.1.6.0", &OIDValue{
		Type:  gosnmp.OctetString,
		Value: sysLocation,
	})

	// sysServices (1.3.6.1.2.1.1.7.0)
	// Bit 0 (LSB): physical (e.g., repeaters)
	// Bit 2: internet (e.g., IP gateways)
	// Bit 3: end-to-end  (e.g., IP hosts)
	// Bit 6: application (e.g., mail relays)
	a.mib.Set("1.3.6.1.2.1.1.7.0", &OIDValue{
		Type:  gosnmp.Integer,
		Value: systemServices(a.device, profile),
	})

	if a.debugLevel >= debugLevelVerbose {
		a.logger.Debug("Initialized system MIB", "device", a.device.Name)
	}
}

func systemServices(device *config.Device, profile synth.Profile) int {
	if strings.EqualFold(device.Type, "layer3-switch") {
		return synth.SystemServices(synth.TypeRouter)
	}
	return synth.SystemServices(profile.Type)
}

func systemProfile(device *config.Device) synth.Profile {
	deviceType := synthDeviceType(device.Type)
	profile, err := synth.Pick(synthVendor(device.MACVendor), deviceType)
	if err == nil {
		return profile
	}

	profile, _ = synth.Pick(synth.VendorGeneric, deviceType)
	return profile
}

func synthVendor(vendor string) synth.Vendor {
	switch strings.ToLower(strings.TrimSpace(vendor)) {
	case "cisco", "cisco-ios":
		return synth.VendorCiscoIOS
	case "juniper", "junos":
		return synth.VendorJunos
	case "arista", "arista-eos":
		return synth.VendorAristaEOS
	case "aruba":
		return synth.VendorAruba
	case "extreme":
		return synth.VendorExtreme
	case "hp", "hpe":
		return synth.VendorHP
	case "palo alto", "palo-alto", "paloalto":
		return synth.VendorPaloAlto
	default:
		return synth.VendorGeneric
	}
}

func synthDeviceType(deviceType string) synth.DeviceType {
	switch deviceclass.Parse(deviceType) {
	case deviceclass.Switch, deviceclass.Layer3Switch:
		return synth.TypeSwitch
	case deviceclass.Router:
		return synth.TypeRouter
	case deviceclass.Firewall:
		return synth.TypeFirewall
	case deviceclass.AP, deviceclass.AccessPoint:
		return synth.TypeAccessPoint
	case deviceclass.Server:
		return synth.TypeServer
	case deviceclass.Printer:
		return synth.TypePrinter
	case deviceclass.VoipPhone:
		return synth.TypeVoIPPhone
	case deviceclass.Host, deviceclass.Workstation, deviceclass.IoT,
		deviceclass.Unknown:
		return synth.TypeHost
	default:
		return synth.TypeHost
	}
}

func simulatedUptimeBase(device *config.Device) time.Duration {
	if device == nil {
		return minimumDefaultUptime
	}
	if raw := strings.TrimSpace(device.Properties["uptimeSeconds"]); raw != "" {
		seconds, err := strconv.ParseUint(raw, 10, 32)
		if err == nil {
			return time.Duration(seconds) * time.Second
		}
	}

	spreadSeconds := uint32(defaultUptimeSpread / time.Second)
	offset := time.Duration(crc32.ChecksumIEEE([]byte(device.Name))%spreadSeconds) * time.Second
	return minimumDefaultUptime + offset
}

// Reindex eagerly builds the agent's sorted OID index. Call after all MIB
// content is loaded so the sort is paid at startup rather than lazily on the
// first GetNext (which runs on the stack's single decode goroutine). See
// MIB.Reindex.
func (a *Agent) Reindex() {
	a.registerResourceFaults()
	a.registerDeviceActions()
	a.mu.Lock()
	a.refreshDeviceStateInterfaceMIBs()
	a.registerUnmappedRebootTimestamps()
	a.mu.Unlock()
	a.mib.Reindex()
}

// LoadWalkFile loads SNMP walk file data into the MIB.
func (a *Agent) LoadWalkFile(filename string) error {
	if filename == "" {
		return ErrNoWalkFileSpecified
	}

	walk, err := readWalk(filename)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFailedToParseWalkFile, err)
	}
	entries := walk.entries
	a.mu.Lock()
	a.leftOut = a.leftOut.And(walk.leftOut)
	a.mu.Unlock()

	// Which of the signed substitutions apply to this device. The contract is
	// the single source of the prefix lists; the fidelity harness classifies
	// what reaches the wire with the same one, so the two cannot drift.
	contract := a.WalkContract()

	loaded, skipped := 0, 0
	for _, entry := range entries {
		if contract.DropsFromWalk(entry.OID) {
			skipped++

			continue
		}
		a.mib.Set(entry.OID, &OIDValue{
			Type:  entry.Type,
			Value: entry.Value,
		})
		loaded++
	}
	if a.walksLeaveInterfacesToScenario(filename, entries) {
		a.synthesizeIFMIB()
	}
	if a.supportsSynthesizedBridgeMIB() && a.mib.Get(dot1dBaseNumPorts) == nil {
		a.initializeBridgeMIB()
	}
	a.registerLiveMIBIIProtocolCounters()
	// Rebuilt now the walk's own IF-MIB and BRIDGE-MIB indexes are in place:
	// the contract built before the load could only see the synthesized
	// ifTable, and a walk renumbers it.
	loadedContract := a.WalkContract()
	a.refreshBridgePortCounters(loadedContract)
	a.refreshWalkedPoEMIB(walkOwnsPoE(entries))
	a.refreshAuthoredInterfaceMIBs()
	a.refreshWalkedDot11MIB(walkOwnsDot11(entries))
	a.refreshWalkedDot11ClientMIB(walkOwnsDot11Clients(entries))
	a.refreshWalkedPrinterMIB(walkOwnsPrinter(entries))
	a.refreshWalkedUPSMIB(walkOwnsUPS(entries))
	a.refreshAuthoredPhysicalIdentity()
	a.registerWalkStateFaultCounters()
	a.registerResourceFaults()
	a.registerDeviceActions()
	a.mu.Lock()
	a.refreshDeviceStateInterfaceMIBs()
	a.registerUnmappedRebootTimestamps()
	a.mu.Unlock()
	if contract.ownsTopology {
		a.refreshAuthoredDiscoveryMIBs()
	}
	// The walk owns the authoritative IF-MIB indexes. Rebuild the configured
	// route rows after loading it so ipRouteIfIndex references those indexes.
	a.registerConfiguredRoutes(a.device)

	if a.debugLevel >= 1 {
		a.logger.Debug(
			"Loaded OIDs from walk file",
			"count", loaded,
			"skipped_topology", skipped,
			"filename", filename,
			"device", a.device.Name,
		)
	}

	return nil
}

// LeftOut is the rows of the agent's walks that it can't answer with.
func (a *Agent) LeftOut() LeftOut {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.leftOut
}

// readWalk parses filename. A walk NIAC ships whose library copy is missing
// is served from the binary instead: the content library restores the file
// the next time it opens, and until then the device keeps its recording
// rather than losing everything the walk supplies.
func readWalk(filename string) (*parsedWalk, error) {
	walk, err := readWalkFile(filename)
	name := filepath.Base(filename)
	if !errors.Is(err, fs.ErrNotExist) || !packwalks.Has(name) {
		return walk, err
	}
	content, contentErr := packwalks.Content(name)
	if contentErr != nil {
		return nil, contentErr
	}
	return parseWalk(bytes.NewReader(content))
}

// HandleGet processes an SNMP GET request.
func (a *Agent) HandleGet(oid string) (*OIDValue, error) {
	a.syncDeviceStateMIBs()
	a.mu.RLock()
	defer a.mu.RUnlock()

	value := a.mib.Get(oid)
	if value == nil {
		return nil, fmt.Errorf("%w: %s", ErrNoSuchObject, oid)
	}

	if a.debugLevel >= debugLevelDebug {
		a.logger.Debug("SNMP GET", "oid", oid, "value", value.Value, "device", a.device.Name)
	}

	return value, nil
}

// HandleGetNext processes an SNMP GET-NEXT request.
func (a *Agent) HandleGetNext(oid string) (string, *OIDValue, error) {
	a.syncDeviceStateMIBs()
	a.mu.RLock()
	defer a.mu.RUnlock()

	nextOID, value := a.mib.GetNext(oid)
	if nextOID == "" || value == nil {
		return "", nil, ErrEndOfMIBView
	}

	if a.debugLevel >= debugLevelDebug {
		a.logger.Debug(
			"SNMP GET-NEXT",
			"oid",
			oid,
			"next_oid",
			nextOID,
			"value",
			value.Value,
			"device",
			a.device.Name,
		)
	}

	return nextOID, value, nil
}

// MaxBulkResponseBytes bounds the estimated size of a GET-BULK response's
// variable bindings so the marshaled datagram stays inside a single standard
// Ethernet frame (1500-byte MTU, less L2/L3/L4 and SNMP message headers). A
// conforming agent returns fewer than maxRepetitions bindings when the message
// would overflow and lets the manager continue the walk from the last OID.
// Without this cap, a run of large values (e.g. Cisco AGENT-CAPABILITIES
// description strings, ~250 bytes each) produces an oversized datagram that is
// silently dropped on the wire, stalling every bulk walk at that point.
const MaxBulkResponseBytes = 1400

// HandleGetBulk processes an SNMP GET-BULK request.
func (a *Agent) HandleGetBulk(oid string, maxRepetitions int) ([]OIDResult, error) {
	a.syncDeviceStateMIBs()
	a.mu.RLock()
	defer a.mu.RUnlock()

	results := make([]OIDResult, 0, maxRepetitions)
	currentOID := oid
	budget := MaxBulkResponseBytes

	for range maxRepetitions {
		nextOID, value := a.mib.GetNext(currentOID)
		if nextOID == "" || value == nil {
			break
		}

		// Always include at least one binding so the walk makes progress even
		// when a single value is larger than the whole budget; stop before
		// exceeding the frame budget thereafter.
		size := estimateVarbindSize(nextOID, value)
		if len(results) > 0 && size > budget {
			break
		}

		budget -= size

		results = append(results, OIDResult{
			OID:   nextOID,
			Value: value,
		})

		currentOID = nextOID
	}

	if a.debugLevel >= debugLevelDebug {
		a.logger.Debug(
			"SNMP GET-BULK",
			"oid",
			oid,
			"max_repetitions",
			maxRepetitions,
			"results",
			len(results),
			"device",
			a.device.Name,
		)
	}

	return results, nil
}

// estimateVarbindSize returns a deliberately conservative (over-)estimate of a
// variable binding's marshaled byte size: the OID string length is a safe proxy
// for its BER-encoded sub-identifiers, plus the value payload, plus TLV
// overhead. Over-estimating keeps GET-BULK datagrams comfortably under the MTU.
func estimateVarbindSize(oid string, value *OIDValue) int {
	const tlvOverhead = 8

	size := len(oid) + tlvOverhead

	switch v := value.Value.(type) {
	case string:
		size += len(v)
	case []byte:
		size += len(v)
	default:
		// Integers, counters, gauges, timeticks, IP addresses and OIDs all
		// encode to a small, bounded number of bytes.
		size += 16
	}

	return size
}

// SetOID publishes a value into this agent's MIB. It is the simulation's own
// authoring path and is deliberately unrestricted: NIAC decides what a device
// reports. A manager on the wire goes through writeOID instead.
func (a *Agent) SetOID(oid string, value *OIDValue) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	oid = strings.TrimPrefix(oid, ".")
	if oid == enableAuthenTrapsOID {
		return a.setEnableAuthenTraps(value)
	}
	a.mib.Set(oid, value)

	if a.debugLevel >= debugLevelVerbose {
		a.logger.Debug("SNMP SET", "oid", oid, "value", value.Value, "device", a.device.Name)
	}

	return nil
}

// writeOID applies a SET that arrived over the network. Everything this agent
// serves is read-only unless it implements the object as writable, which is
// what the device being imitated would answer: accepting every write tells a
// scanner asking "can I write to this device?" the wrong thing, and lets a
// stray SET put the simulation out of step with its authored truth.
func (a *Agent) writeOID(oid string, value *OIDValue) error {
	trimmed := strings.TrimPrefix(oid, ".")
	if trimmed != enableAuthenTrapsOID {
		if a.debugLevel >= debugLevelVerbose {
			a.logger.Debug("SNMP SET refused", "oid", trimmed, "device", a.device.Name)
		}

		return fmt.Errorf("%w: %s", ErrNotWritable, trimmed)
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.setEnableAuthenTraps(value)
}

// setEnableAuthenTraps applies the one object this agent implements as
// writable. The caller holds the lock.
func (a *Agent) setEnableAuthenTraps(value *OIDValue) error {
	enabled, ok := snmpInteger(value.Value)
	if !ok || (enabled != authenticationTrapsOn && enabled != authenticationTrapsOff) {
		return fmt.Errorf(
			"%w: snmpEnableAuthenTraps must be enabled(1) or disabled(2)",
			ErrInvalidValue,
		)
	}
	a.stats.enableAuthenTraps.Store(uint32(enabled))

	return nil
}

func snmpInteger(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	default:
		return 0, false
	}
}

// GetCommunity returns the agent's community string.
func (a *Agent) GetCommunity() string {
	return a.community
}

// RedactedCommunity returns a redacted version for safe logging
// SECURITY FIX MEDIUM-5: Prevent community string exposure in logs.
func (a *Agent) RedactedCommunity() string {
	if len(a.community) == 0 {
		return "[EMPTY]"
	}

	if len(a.community) <= minRedactLen {
		return "**"
	}
	// Show first and last character only
	return string(
		a.community[0],
	) + strings.Repeat(
		"*",
		len(a.community)-minRedactLen,
	) + string(
		a.community[len(a.community)-1],
	)
}

// RedactCommunityString redacts a community string for safe logging
// SECURITY FIX MEDIUM-5: Helper function to redact any community string.
func RedactCommunityString(community string) string {
	if len(community) == 0 {
		return "[EMPTY]"
	}

	if len(community) <= minRedactLen {
		return "**"
	}

	return string(
		community[0],
	) + strings.Repeat(
		"*",
		len(community)-minRedactLen,
	) + string(
		community[len(community)-1],
	)
}

// ProcessPDU processes SNMP PDU variables and returns response variables
// This is typically called by an SNMP server implementation.
func (a *Agent) ProcessPDU(
	pduType gosnmp.PDUType,
	vars []gosnmp.SnmpPDU,
	nonRepeaters int,
	maxRepetitions uint32,
) []gosnmp.SnmpPDU {
	a.recordInboundPDU(pduType, len(vars))

	switch pduType {
	case gosnmp.GetRequest:
		return a.processGetRequest(vars)
	case gosnmp.GetNextRequest:
		return a.processGetNextRequest(vars)
	case gosnmp.GetBulkRequest:
		reps := int(maxRepetitions)
		if reps <= 0 {
			reps = SNMPRetryCount
		}

		reps = min(reps, MaxOIDResultSize)

		return a.processGetBulk(vars, nonRepeaters, reps)
	case gosnmp.SetRequest:
		response, _, _ := a.processSetRequest(vars)

		return response
	case gosnmp.Sequence,
		gosnmp.GetResponse,
		gosnmp.Trap,
		gosnmp.InformRequest,
		gosnmp.SNMPv2Trap,
		gosnmp.Report:
		// Return error PDU for unsupported PDU types
		name := ""
		if len(vars) > 0 {
			name = vars[0].Name
		}

		return []gosnmp.SnmpPDU{{
			Name:  name,
			Type:  gosnmp.NoSuchObject,
			Value: nil,
		}}
	default:
		// Unknown PDU type - return error response
		name := ""
		if len(vars) > 0 {
			name = vars[0].Name
		}

		return []gosnmp.SnmpPDU{{
			Name:  name,
			Type:  gosnmp.NoSuchObject,
			Value: nil,
		}}
	}
}

// ProcessRequest processes a v1/v2c request and derives the response status
// required by the version's error model.
func (a *Agent) ProcessRequest(
	request *gosnmp.SnmpPacket,
) ([]gosnmp.SnmpPDU, gosnmp.SNMPError, uint8) {
	if request.PDUType == gosnmp.SetRequest {
		a.recordInboundPDU(request.PDUType, len(request.Variables))
		variables, status, index := a.processSetRequest(request.Variables)

		return variables, setErrorForVersion(status, request.Version), index
	}
	variables := a.ProcessPDU(
		request.PDUType, request.Variables, int(request.NonRepeaters), request.MaxRepetitions,
	)
	for i, variable := range variables {
		if request.Version == gosnmp.Version1 &&
			(variable.Type == gosnmp.NoSuchObject || variable.Type == gosnmp.EndOfMibView) {
			return request.Variables, gosnmp.NoSuchName, uint8(i + 1)
		}
	}
	return variables, gosnmp.NoError, 0
}

func (a *Agent) processSetRequest(
	vars []gosnmp.SnmpPDU,
) ([]gosnmp.SnmpPDU, gosnmp.SNMPError, uint8) {
	response := make([]gosnmp.SnmpPDU, len(vars))
	status, index := gosnmp.NoError, uint8(0)
	for i, variable := range vars {
		value := &OIDValue{Type: variable.Type, Value: variable.Value}
		err := a.writeOID(variable.Name, value)
		response[i] = variable
		if err == nil || status != gosnmp.NoError {
			continue
		}
		status, index = gosnmp.BadValue, uint8(i+1)
		if errors.Is(err, ErrNotWritable) {
			status = gosnmp.NotWritable
		}
	}

	return response, status, index
}

// processGetRequest processes GET request variables.
func (a *Agent) processGetRequest(vars []gosnmp.SnmpPDU) []gosnmp.SnmpPDU {
	response := make([]gosnmp.SnmpPDU, len(vars))

	for i, snmpVar := range vars {
		value, err := a.HandleGet(snmpVar.Name)
		if err != nil {
			response[i] = gosnmp.SnmpPDU{
				Name:  snmpVar.Name,
				Type:  gosnmp.NoSuchObject,
				Value: nil,
			}
		} else {
			response[i] = gosnmp.SnmpPDU{
				Name:  snmpVar.Name,
				Type:  value.Type,
				Value: value.Value,
			}
		}
	}

	return response
}

// processGetNextRequest processes GET-NEXT request variables.
func (a *Agent) processGetNextRequest(vars []gosnmp.SnmpPDU) []gosnmp.SnmpPDU {
	response := make([]gosnmp.SnmpPDU, len(vars))

	for i, snmpVar := range vars {
		nextOID, value, err := a.HandleGetNext(snmpVar.Name)
		if err != nil {
			response[i] = gosnmp.SnmpPDU{
				Name:  snmpVar.Name,
				Type:  gosnmp.EndOfMibView,
				Value: nil,
			}
		} else {
			response[i] = gosnmp.SnmpPDU{
				Name:  nextOID,
				Type:  value.Type,
				Value: value.Value,
			}
		}
	}

	return response
}

// processGetBulk implements SNMP GET-BULK per RFC 3416 §4.2.3.
//
// The first nonRepeaters varbinds are advanced once (like GET-NEXT); the rest
// are "repeaters" walked up to maxRepetitions times. Crucially, the repeated
// bindings are emitted row-major — for each repetition, the next binding of
// every repeater in request order — not column-major (each repeater walked to
// completion before the next). A manager reconstructs a conceptual table by
// position, so the earlier column-major layout made a multi-column ifTable walk
// (what a NetAlly CyberScope issues) unparseable: it reported a single interface
// even though the agent served the whole table. All bindings share one datagram
// byte budget so the response stays under the MTU.
func (a *Agent) processGetBulk(
	vars []gosnmp.SnmpPDU,
	nonRepeaters, maxRepetitions int,
) []gosnmp.SnmpPDU {
	a.syncDeviceStateMIBs()
	a.mu.RLock()
	defer a.mu.RUnlock()

	nonRepeaters = max(0, min(nonRepeaters, len(vars)))

	response := make([]gosnmp.SnmpPDU, 0, len(vars))
	budget := MaxBulkResponseBytes

	// Non-repeaters: advance each once, in order.
	for _, v := range vars[:nonRepeaters] {
		nextOID, value := a.mib.GetNext(v.Name)
		response = append(response, bulkBinding(v.Name, nextOID, value))

		if value != nil {
			budget -= estimateVarbindSize(nextOID, value)
		}
	}

	repeaters := vars[nonRepeaters:]
	cursors := make([]string, len(repeaters))
	exhausted := make([]bool, len(repeaters))

	for i, v := range repeaters {
		cursors[i] = v.Name
	}

	// Repeaters: interleave repetitions (row-major).
	for range maxRepetitions {
		progressed := false

		for i := range repeaters {
			if exhausted[i] {
				continue
			}

			nextOID, value := a.mib.GetNext(cursors[i])
			if nextOID == "" || value == nil {
				exhausted[i] = true

				response = append(response, gosnmp.SnmpPDU{
					Name:  cursors[i],
					Type:  gosnmp.EndOfMibView,
					Value: nil,
				})

				continue
			}

			// Keep the datagram under the MTU; the manager resumes the walk from
			// the last returned OIDs. Always allow the very first binding so a
			// single oversized value never deadlocks the walk.
			size := estimateVarbindSize(nextOID, value)
			if len(response) > 0 && size > budget {
				return response
			}

			budget -= size
			response = append(response, bulkBinding(cursors[i], nextOID, value))
			cursors[i] = nextOID
			progressed = true
		}

		if !progressed {
			break
		}
	}

	return response
}

// bulkBinding builds a response binding for a GET-BULK step, mapping an
// exhausted subtree (no next OID) to the endOfMibView exception.
func bulkBinding(requestedOID, nextOID string, value *OIDValue) gosnmp.SnmpPDU {
	if nextOID == "" || value == nil {
		return gosnmp.SnmpPDU{Name: requestedOID, Type: gosnmp.EndOfMibView, Value: nil}
	}

	return gosnmp.SnmpPDU{Name: nextOID, Type: value.Type, Value: value.Value}
}

// OIDResult represents an OID and its value.
type OIDResult struct {
	OID   string
	Value *OIDValue
}

// FormatIP formats an IP address for display.
func FormatIP(ip net.IP) string {
	return ip.String()
}

// ParseOID parses an OID string and validates it.
func ParseOID(oid string) ([]int, error) {
	if oid == "" {
		return nil, ErrEmptyOID
	}

	// Remove leading dot if present
	oid = strings.TrimPrefix(oid, ".")

	parts := strings.Split(oid, ".")
	result := make([]int, len(parts))

	for i, part := range parts {
		var num int

		_, err := fmt.Sscanf(part, "%d", &num)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalidOIDComponent, part)
		}

		result[i] = num
	}

	return result, nil
}

// setErrorForVersion answers the way the device being imitated would. notWritable
// is an SNMPv2c error status and has no SNMPv1 equivalent, so a version 1
// manager is told noSuchName - which is what a real agent returns when it will
// not write an object.
func setErrorForVersion(status gosnmp.SNMPError, version gosnmp.SnmpVersion) gosnmp.SNMPError {
	if status == gosnmp.NotWritable && version == gosnmp.Version1 {
		return gosnmp.NoSuchName
	}

	return status
}
