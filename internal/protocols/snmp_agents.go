package protocols

import (
	"net"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

type snmpAgentGroup struct {
	// agents is complete once the configuration is loaded. Requests read it
	// side by side while NIAC serves, so nothing may add to it then.
	agents    map[string]*snmp.Agent
	telemetry *snmp.ProtocolTelemetry
	state     *devicestate.Store
	baseAgent *snmp.Agent
	// v3 is the device's SNMPv3 authoritative engine (nil when v3 is disabled).
	v3 *snmp.V3Engine
	// v3Agent is the MIB-backing agent used to answer v3 scoped PDUs (the base
	// community agent); v3 has no community, so one agent serves all users.
	v3Agent *snmp.Agent
}

func newSnmpAgentGroup(state *devicestate.Store) *snmpAgentGroup {
	return &snmpAgentGroup{
		agents:    make(map[string]*snmp.Agent),
		telemetry: snmp.NewProtocolTelemetry(),
		state:     state,
	}
}

func (g *snmpAgentGroup) Get(community string) *snmp.Agent {
	if g == nil {
		return nil
	}

	return g.agents[community]
}

func (g *snmpAgentGroup) observer() *snmp.Agent {
	if g == nil {
		return nil
	}
	if g.v3Agent != nil {
		return g.v3Agent
	}
	for _, agent := range g.agents {
		return agent
	}
	return nil
}

func (g *snmpAgentGroup) interfaceIndex(name string) (int, bool) {
	if g == nil || g.baseAgent == nil {
		return 0, false
	}
	return g.baseAgent.InterfaceIndex(name)
}

func (g *snmpAgentGroup) interfaceFaultObservable(name string) bool {
	return g != nil && g.baseAgent != nil && g.baseAgent.InterfaceFaultObservable(name)
}

func (g *snmpAgentGroup) poeFaultObservable(name string) bool {
	return g != nil && g.baseAgent != nil && g.baseAgent.PoEFaultObservable(name)
}

func (g *snmpAgentGroup) resourceFaultObservable(fault devicestate.DeviceFaultType, v2Enabled bool) bool {
	if g == nil {
		return false
	}
	if g.v3Agent != nil && g.v3Agent.ResourceFaultObservable(fault) {
		return true
	}
	if v2Enabled {
		for _, agent := range g.agents {
			if agent.ResourceFaultObservable(fault) {
				return true
			}
		}
	}
	return false
}

// Ensure returns the agent of community and makes it if there is none. Only
// loading a configuration may call it; see agents.
func (g *snmpAgentGroup) Ensure(
	community string,
	device *config.Device,
	debugLevel int,
) *snmp.Agent {
	if g == nil {
		return nil
	}

	community = strings.TrimSpace(community)
	if community == "" {
		community = config.DefaultSNMPCommunity
	}

	if agent, ok := g.agents[community]; ok {
		return agent
	}

	agent := snmp.NewAgentWithState(device, g.state, snmp.AgentOptions{
		Community:  community,
		DebugLevel: debugLevel,
		Telemetry:  g.telemetry,
	})
	g.agents[community] = agent

	return agent
}

// ReindexAll eagerly builds every agent's sorted OID index. Called once after a
// device's MIBs are fully loaded (walk files, AddMib, topology) so the sort is
// paid at startup instead of lazily on the first GetNext — where it would run on
// the stack's single decode goroutine and stall a fresh multi-device discovery.
func (g *snmpAgentGroup) ReindexAll() {
	if g == nil {
		return
	}

	for _, agent := range g.agents {
		agent.Reindex()
	}
}

// placeLearnedClient learns mac on interfaceName in every agent of the device:
// the community agents share one bridge, and an SNMPv3-only device answers
// from its base agent alone. It reports whether any agent could place it.
func (g *snmpAgentGroup) placeLearnedClient(mac net.HardwareAddr, interfaceName string, vlan int) bool {
	if g == nil {
		return false
	}

	placed := false
	baseListed := false
	for _, agent := range g.agents {
		placed = agent.PlaceLearnedClient(mac, interfaceName, vlan) || placed
		baseListed = baseListed || agent == g.baseAgent
	}
	if !baseListed {
		placed = g.baseAgent.PlaceLearnedClient(mac, interfaceName, vlan) || placed
	}

	return placed
}

func (g *snmpAgentGroup) forgetLearnedClient(mac net.HardwareAddr, vlan int) {
	if g == nil {
		return
	}

	baseListed := false
	for _, agent := range g.agents {
		agent.ForgetLearnedClient(mac, vlan)
		baseListed = baseListed || agent == g.baseAgent
	}
	if !baseListed {
		g.baseAgent.ForgetLearnedClient(mac, vlan)
	}
}

// SynthesizePeerTopologyAll fills each agent's CDP peer addresses and downstream
// bridge FDB from the resolved fleet identities (see Agent.SynthesizePeerTopology).
// Every community agent shares the device's topology, so all get the entries.
func (g *snmpAgentGroup) SynthesizePeerTopologyAll(resolve snmp.PeerResolver) {
	if g == nil {
		return
	}

	for _, agent := range g.agents {
		agent.SynthesizePeerTopology(resolve)
		agent.SynthesizePoEPower(resolve)
	}
}

func (g *snmpAgentGroup) setDeadLinks(dead map[string]bool) {
	if g == nil {
		return
	}

	g.baseAgent.SetDeadLinks(dead)
	for _, agent := range g.agents {
		if agent != g.baseAgent {
			agent.SetDeadLinks(dead)
		}
	}
}

func (g *snmpAgentGroup) SynthesizeSpanningTreeAll(position snmp.SpanningTreePosition) {
	if g == nil {
		return
	}

	for _, agent := range g.agents {
		agent.SynthesizeSpanningTree(position)
	}
}

func (g *snmpAgentGroup) SynthesizeARPTableAll(bindings []snmp.ARPBinding) {
	if g == nil {
		return
	}

	for _, agent := range g.agents {
		agent.SynthesizeARPTable(bindings)
	}
}

func (g *snmpAgentGroup) SynthesizeWirelessControllerAll(accessPoints []*config.Device) {
	if g == nil {
		return
	}

	for _, agent := range g.agents {
		agent.SynthesizeWirelessController(accessPoints)
	}
}

// BindJoinedAccessPointStatesAll binds the joined APs' state on every agent
// of the group, the base agent included: a v3-only controller answers from it.
func (g *snmpAgentGroup) BindJoinedAccessPointStatesAll(state func(*config.Device) *devicestate.Store) {
	if g == nil {
		return
	}
	g.baseAgent.BindJoinedAccessPointStates(state)
	for _, agent := range g.agents {
		if agent != g.baseAgent {
			agent.BindJoinedAccessPointStates(state)
		}
	}
}

func (g *snmpAgentGroup) Communities() []string {
	if g == nil {
		return nil
	}

	result := make([]string, 0, len(g.agents))
	for comm := range g.agents {
		result = append(result, comm)
	}

	return result
}
