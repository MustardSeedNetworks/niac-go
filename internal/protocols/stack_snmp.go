package protocols

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

func (s *Stack) initSNMPAgent(device *config.Device) {
	v2Enabled := config.SNMPv2Enabled(device.SNMPConfig)
	v3Enabled := config.SNMPv3Enabled(device.SNMPv3Config)
	if !v2Enabled && !v3Enabled {
		return
	}

	debugLevel := s.debugConfig.GetProtocolLevel(logging.ProtocolSNMP)
	group := newSnmpAgentGroup(s.deviceStates[device])

	var baseAgent *snmp.Agent
	if v2Enabled {
		baseAgent = group.Ensure(device.SNMPConfig.Community, device, debugLevel)
	} else {
		baseAgent = snmp.NewAgentWithState(device, group.state, snmp.AgentOptions{
			DebugLevel: debugLevel,
			Telemetry:  group.telemetry,
		})
	}
	group.baseAgent = baseAgent

	s.initSNMPv3Engine(device, group, baseAgent, debugLevel)

	// Load each configured walk once into the base community agent. The YAML
	// adapter retains the singular path in WalkFile and WalkFiles, so iterating
	// both fields independently would replay the same capture twice.
	for _, walkFile := range configuredWalkFiles(device.SNMPConfig) {
		if err := baseAgent.LoadWalkFile(walkFile); err != nil {
			logging.Warningf(
				"SNMP: %s serves no data from walk %s: %v. Check the file exists and parses: niac analyze-walk %s",
				device.Name, walkFile, err, walkFile,
			)
		}
	}

	// Load community-specific walk files
	for _, include := range device.SNMPConfig.CommunityIncludes {
		agent := group.Ensure(include.Community, device, debugLevel)
		err := agent.LoadWalkFile(include.WalkFile)
		if err != nil && debugLevel >= 1 {
			logging.Debugf(
				"SNMP: %s serves no data from community walk %s: %v",
				device.Name,
				include.WalkFile,
				err,
			)
		}
	}

	// Apply authored MIB entries to the base agent used by the enabled SNMP
	// transport. An SNMPv3-only device must not gain a v2c community as a side
	// effect of loading these values.
	for _, mib := range device.SNMPConfig.AddMibs {
		err := baseAgent.AddMib(mib.OID, mib.Type, mib.Value)
		if err != nil && debugLevel >= DebugLevelInfo {
			logging.Debugf(
				"SNMP: AddMib failed for %s oid=%s err=%v",
				device.Name,
				mib.OID,
				err,
			)
		}
	}

	if v2Enabled {
		group.ensureLearnedClientAgents(device, debugLevel)
	}

	s.synthesizeFleetTopology(device, group, v2Enabled)
	s.snmpAgents[device] = group
}

// synthesizeFleetTopology fills what an agent cannot know from its own device
// once its MIB is loaded: downstream bridge FDB entries from the fleet roster
// (a host MAC on the access port it hangs off, so a scanner can answer "nearest
// switch/port"), the ARP table, and the device's place in the spanning tree.
// An SNMPv3-only device's base agent is outside the community group, so it is
// filled separately.
func (s *Stack) synthesizeFleetTopology(device *config.Device, group *snmpAgentGroup, v2Enabled bool) {
	arpBindings := s.arpBindings()
	position, elected := s.spanningTree[device]
	if !v2Enabled {
		group.baseAgent.SynthesizePeerTopology(s.peerResolver())
		group.baseAgent.SynthesizeARPTable(arpBindings)
		if elected {
			group.baseAgent.SynthesizeSpanningTree(position.snmp())
		}
		group.baseAgent.SynthesizeWirelessController(s.joinedAPs[device.Name])
	}
	group.SynthesizePeerTopologyAll(s.peerResolver())
	group.SynthesizeARPTableAll(arpBindings)
	if elected {
		group.SynthesizeSpanningTreeAll(position.snmp())
	}
	group.SynthesizeWirelessControllerAll(s.joinedAPs[device.Name])

	// Every MIB is now fully loaded (walk files, AddMib, topology, peer FDB).
	// Build the sorted OID indexes eagerly so the first GetNext of a discovery
	// does not trigger a large sort on the stack's single decode goroutine —
	// which would stall SNMP responses fleet-wide when a scanner walks every
	// device at once.
	if !v2Enabled {
		group.baseAgent.Reindex()
	}
	group.ReindexAll()
}

// joinedAccessPoints groups every AP that names a controller under that
// controller's name, across segments: a controller reaches its APs over the
// routed network, so a VLAN boundary does not separate them.
// bindWirelessControllers hands each controller the state of the APs that
// joined it. It runs once every device has state, because a controller can be
// registered before the APs that join it.
func (s *Stack) bindWirelessControllers() {
	state := func(device *config.Device) *devicestate.Store { return s.deviceStates[device] }
	for device, group := range s.snmpAgents {
		if len(s.joinedAPs[device.Name]) > 0 {
			group.BindJoinedAccessPointStatesAll(state)
		}
	}
}

func joinedAccessPoints(cfg *config.Config) map[string][]*config.Device {
	joined := make(map[string][]*config.Device)
	segments := cfg.NormalizedSegments()
	for segment := range segments {
		for index := range segments[segment].Devices {
			device := &segments[segment].Devices[index]
			if device.WiFiConfig != nil && device.WiFiConfig.Controller != "" {
				joined[device.WiFiConfig.Controller] = append(joined[device.WiFiConfig.Controller], device)
			}
		}
	}

	return joined
}

func configuredWalkFiles(cfg config.SNMPConfig) []string {
	files := make([]string, 0, len(cfg.WalkFiles)+1)
	seen := make(map[string]struct{}, len(cfg.WalkFiles)+1)
	candidates := append([]string(nil), cfg.WalkFiles...)
	candidates = append(candidates, cfg.WalkFile)
	for _, file := range candidates {
		if file == "" {
			continue
		}
		if _, exists := seen[file]; exists {
			continue
		}
		seen[file] = struct{}{}
		files = append(files, file)
	}
	return files
}

// peerResolver returns topology identity over the whole config roster. An SNMP
// agent knows only its own device, so cross-device resolution has to come from
// the stack.
func (s *Stack) peerResolver() snmp.PeerResolver {
	byName := make(map[string]*config.Device, len(s.config.Devices))

	for i := range s.config.Devices {
		dev := &s.config.Devices[i]
		byName[dev.Name] = dev
	}

	return func(name, interfaceName string) (snmp.PeerIdentity, bool) {
		device, ok := byName[name]
		if !ok {
			return snmp.PeerIdentity{}, false
		}

		peer := snmp.PeerIdentity{
			MAC:               device.MACAddress,
			Address:           peerInterfaceAddress(device, interfaceName),
			Type:              device.Type,
			SystemDescription: peerSystemDescription(device),
		}
		if draw := config.PoEDrawTenthWatts(device); draw > 0 {
			peer.PoEDrawTenthWatts = draw
			peer.PoEPriority = device.LLDPConfig.MED.Power.Priority
		}
		if channel, bundled := config.PortChannelFor(device, interfaceName); bundled {
			peer.BundleMembers = channel.Members
		}
		if device.CDPConfig != nil && device.CDPConfig.Enabled {
			peer.CDPEnabled = true
			peer.CDPPlatform = cdpPlatform(device)
			peer.CDPVersion = cdpSoftwareVersion(device)
		}
		return peer, true
	}
}

func peerSystemDescription(device *config.Device) string {
	if device.LLDPConfig != nil && device.LLDPConfig.SystemDescription != "" {
		return device.LLDPConfig.SystemDescription
	}
	if device.SNMPConfig.SysDescr != "" {
		return device.SNMPConfig.SysDescr
	}
	return device.Type + " " + device.Name
}

func peerInterfaceAddress(device *config.Device, interfaceName string) net.IP {
	for _, iface := range device.Interfaces {
		if iface.Name != interfaceName {
			continue
		}
		address, _, err := net.ParseCIDR(iface.Address)
		if err == nil {
			if ipv4 := address.To4(); ipv4 != nil {
				return ipv4
			}
		}
		break
	}

	return firstIPv4Address(device)
}

// initSNMPv3Engine builds and attaches the device's SNMPv3 authoritative
// engine to the agent group. The base community agent backs the MIB for all
// USM users (v3 has no community dimension).
func (s *Stack) initSNMPv3Engine(
	device *config.Device,
	group *snmpAgentGroup,
	baseAgent *snmp.Agent,
	debugLevel int,
) {
	if !config.SNMPv3Enabled(device.SNMPv3Config) {
		return
	}

	engine, err := snmp.NewV3Engine(device.SNMPv3Config, device.MACAddress)
	if err != nil {
		if debugLevel >= 1 {
			logging.Debugf(
				"SNMP: v3 engine init failed for %s: %v",
				device.Name,
				err,
			)
		}
		return
	}
	if engine == nil {
		return
	}

	group.v3 = engine
	group.v3Agent = baseAgent
}

func (s *Stack) getSNMPAgents(device *config.Device) *snmpAgentGroup {
	if s == nil {
		return nil
	}

	return s.snmpAgents[device]
}

// WalkRowsLeftOut names the devices that can't answer all their walks hold. A
// device that answers with another's agent counts too. The map is never changed.
func (s *Stack) WalkRowsLeftOut() map[string]snmp.LeftOut {
	if s == nil {
		return nil
	}
	if found := s.walkRowsLeftOut.Load(); found != nil {
		return *found
	}

	return nil
}

// noteWalkRowsLeftOut runs once the walks are loaded. The agents can't be asked
// later: a reload replaces them, and a learned client can add one at any moment.
func (s *Stack) noteWalkRowsLeftOut() {
	found := make(map[string]snmp.LeftOut)
	for device, group := range s.snmpAgents {
		if group.baseAgent == nil {
			continue
		}
		total := group.baseAgent.LeftOut()
		for _, community := range slices.Sorted(maps.Keys(group.agents)) {
			if agent := group.agents[community]; agent != group.baseAgent {
				total.Add(agent.LeftOut())
			}
		}
		if total.Rows > 0 {
			found[device.Name] = total
		}
	}
	s.walkRowsLeftOut.Store(&found)
}

func (s *Stack) interfaceIndexResolver(device *config.Device) func(string) (int, bool) {
	group := s.snmpAgents[device]
	if group == nil {
		return nil
	}
	return group.interfaceIndex
}

func (s *Stack) updateFDBTables(mac net.HardwareAddr, table *DeviceTable) {
	if s == nil || len(mac) == 0 || table == nil {
		return
	}
	// A pool-bound session has already placed this client on its own port
	// (placeObservedClient); the authored constant port would also put it on
	// every other forwarding device on the attachment network.
	if s.fabric != nil && s.fabric.placement != nil {
		return
	}

	decMac, hexMac := formatMACForFDB(mac)

	for _, device := range table.GetForwardingDevices() {
		if device == nil {
			continue
		}
		if s.fabric != nil && !s.fabric.deviceOnAttachment(device) {
			continue
		}

		s.updateDeviceFDBTables(device, decMac, hexMac)
	}
}

// formatMACForFDB formats a MAC address for FDB table entries.
func formatMACForFDB(mac net.HardwareAddr) (string, string) {
	var decMacBuilder, hexMacBuilder strings.Builder

	for _, b := range mac {
		decMacBuilder.WriteString(".")
		decMacBuilder.WriteString(strconv.Itoa(int(b)))
		_, _ = fmt.Fprintf(&hexMacBuilder, "%02X ", b)
	}

	return decMacBuilder.String(), hexMacBuilder.String()
}

// updateDeviceFDBTables updates FDB tables for a single device.
func (s *Stack) updateDeviceFDBTables(device *config.Device, decMac, hexMac string) {
	if !config.SNMPv2Enabled(device.SNMPConfig) {
		return
	}

	group := s.snmpAgents[device]
	updateDot1DFdbTable(device, group.Get(dot1DFdbCommunity(device)), decMac, hexMac)
	updateDot1QFdbTable(device, group.Get(baseCommunity(device)), decMac)
}

// baseCommunity is the community the device authors.
func baseCommunity(device *config.Device) string {
	return strings.TrimSpace(device.SNMPConfig.Community)
}

// dot1DFdbCommunity is the community that shows the device's dot1d FDB table: a
// table in a VLAN has one of its own, "community@vlan".
func dot1DFdbCommunity(device *config.Device) string {
	community := baseCommunity(device)
	if table := device.SNMPConfig.Dot1DFdbTable; table != nil && table.VLAN > 0 {
		return fmt.Sprintf("%s@%d", community, table.VLAN)
	}

	return community
}

// ensureLearnedClientAgents makes the agents that show the device's learned
// clients, so that learning one while NIAC serves finds its agent.
func (g *snmpAgentGroup) ensureLearnedClientAgents(device *config.Device, debugLevel int) {
	if device.SNMPConfig.Dot1DFdbTable != nil {
		g.Ensure(dot1DFdbCommunity(device), device, debugLevel)
	}
	if device.SNMPConfig.Dot1QFdbTable != nil {
		g.Ensure(baseCommunity(device), device, debugLevel)
	}
}

// updateDot1DFdbTable updates the dot1d FDB table for a device.
func updateDot1DFdbTable(device *config.Device, agent *snmp.Agent, decMac, hexMac string) {
	if device.SNMPConfig.Dot1DFdbTable == nil || agent == nil {
		return
	}

	port := device.SNMPConfig.Dot1DFdbTable.Port

	addressMib := ".1.3.6.1.2.1.17.4.3.1.1" + decMac
	portMib := ".1.3.6.1.2.1.17.4.3.1.2" + decMac
	statusMib := ".1.3.6.1.2.1.17.4.3.1.3" + decMac

	_ = agent.AddMib(addressMib, "STRING", "fixed("+hexMac+")")
	_ = agent.AddMib(portMib, "INTEGER", fmt.Sprintf("fixed(%d)", port))
	_ = agent.AddMib(statusMib, "INTEGER", "fixed(3)")
}

// updateDot1QFdbTable updates the dot1q FDB table for a device. The address is
// the row's index alone: unlike dot1dTpFdbAddress, dot1qTpFdbAddress is
// not-accessible.
func updateDot1QFdbTable(device *config.Device, agent *snmp.Agent, decMac string) {
	if device.SNMPConfig.Dot1QFdbTable == nil || agent == nil {
		return
	}

	port := device.SNMPConfig.Dot1QFdbTable.Port
	vlan := device.SNMPConfig.Dot1QFdbTable.VLAN

	if vlan <= 0 {
		return
	}

	portMib := fmt.Sprintf(".1.3.6.1.2.1.17.7.1.2.2.1.2.%d%s", vlan, decMac)
	statusMib := fmt.Sprintf(".1.3.6.1.2.1.17.7.1.2.2.1.3.%d%s", vlan, decMac)

	_ = agent.AddMib(portMib, "INTEGER", fmt.Sprintf("fixed(%d)", port))
	_ = agent.AddMib(statusMib, "INTEGER", "fixed(3)")
}

// IncrementStat increments a specific statistic.

// deviceV3Engine returns the device's SNMPv3 engine, or nil when v3 is off.
func (s *Stack) deviceV3Engine(device *config.Device) *snmp.V3Engine {
	if s == nil {
		return nil
	}
	group := s.snmpAgents[device]
	if group == nil {
		return nil
	}

	return group.v3
}

// acknowledgeInform clears the retry for an inform a receiver just answered.
func (s *Stack) acknowledgeInform(requestID uint32, receiver netip.AddrPort) bool {
	if s == nil || s.notifications == nil {
		return false
	}

	return s.notifications.AcknowledgeInform(requestID, receiver)
}
