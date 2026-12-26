package protocols

import (
	"fmt"
	"net"
	"sync"
	"testing"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// learningConfig is a DHCP server and switches that each show a learned client
// in the community of its VLAN.
func learningConfig(switches int) *config.Config {
	cfg := &config.Config{Devices: []config.Device{
		isolationDHCPServer("server", "10.0.0.2", "10.0.0.100", "10.0.0.109", 2),
	}}
	for index := range switches {
		cfg.Devices = append(cfg.Devices, config.Device{
			Name:        fmt.Sprintf("switch-%d", index),
			MACAddress:  net.HardwareAddr{2, 0, 0, 1, 0, byte(index)},
			IPAddresses: []net.IP{net.IPv4(10, 0, 1, byte(index+1))},
			SNMPConfig: config.SNMPConfig{
				Community:     "test",
				Dot1DFdbTable: &config.FdbTableConfig{Port: 7, VLAN: 10},
			},
		})
	}

	return cfg
}

// learnClient sends the request a DHCP client ends with, the way a frame from
// the wire arrives.
func learnClient(t *testing.T, stack *Stack, mac net.HardwareAddr) {
	t.Helper()
	request := dhcpRequest(mac, net.ParseIP("10.0.0.100"), 0)
	selectIsolationServer(request, "10.0.0.2")
	request.dhcp.HardwareType, request.dhcp.HardwareLen = layers.LinkTypeEthernet, 6
	ip := &layers.IPv4{
		Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.IPv4zero, DstIP: net.IPv4bcast,
	}
	udp := &layers.UDP{SrcPort: 68, DstPort: 67}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	eth := &layers.Ethernet{
		SrcMAC: mac, DstMAC: layers.EthernetBroadcast, EthernetType: layers.EthernetTypeIPv4,
	}
	data := serializeTestLayers(t, eth, ip, udp, request.dhcp)
	stack.decodePacket(&Packet{Buffer: data, Length: len(data)})
	if got := dhcpMsgType(dhcpOf(t, drainDHCP(t, stack))); got != DHCPAck {
		t.Fatalf("message = %d, want an ACK", got)
	}
}

func learnedClientMAC() net.HardwareAddr { return net.HardwareAddr{2, 0, 0, 0, 1, 1} }

// A client is learned while an operator lists and sets faults. Each load learns
// its first client once, so every round loads anew.
func TestLearningAClientWhileFaultsAreSet(t *testing.T) {
	for range 20 {
		cfg := learningConfig(20)
		stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
		learned := make(chan struct{})
		var operator sync.WaitGroup
		operator.Go(func() {
			for {
				stack.DeviceFaultTargets()
				stack.DeviceActionTargets()
				_ = stack.SetDeviceFault("switch-0", devicestate.FaultCPUPercent, 90)
				select {
				case <-learned:
					return
				default:
				}
			}
		})
		learnClient(t, stack, learnedClientMAC())
		close(learned)
		operator.Wait()
	}
}

// Learning finds the agents that loading made. One added while serving would
// change a map that other requests read.
func TestLearningAClientAddsNoAgent(t *testing.T) {
	cfg := learningConfig(3)
	cfg.Devices[2].SNMPConfig.Community = "other"
	cfg.Devices[2].SNMPConfig.SnmpAddr = cfg.Devices[1].IPAddresses[0]
	cfg.Devices[3].SNMPConfig.Community = " switch "
	cfg.Devices[3].SNMPConfig.Dot1DFdbTable.VLAN = 0
	cfg.Devices[3].SNMPConfig.Dot1QFdbTable = &config.FdbTableConfig{Port: 8, VLAN: 20}
	stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
	before := make(map[*config.Device]int)
	for device, group := range stack.snmpAgents {
		before[device] = len(group.agents)
	}

	learnClient(t, stack, learnedClientMAC())

	if len(stack.snmpAgents) != len(before) {
		t.Errorf("devices with agents: %d, want the %d from loading", len(stack.snmpAgents), len(before))
	}
	macOID, _ := formatMACForFDB(learnedClientMAC())
	for index, community := range map[int]string{1: "test@10", 2: "other@10", 3: "switch"} {
		device := &cfg.Devices[index]
		group := stack.snmpAgents[device]
		if len(group.agents) != before[device] {
			t.Errorf("%s has %d agents, want the %d from loading", device.Name, len(group.agents), before[device])
		}
		agent := group.Get(community)
		if agent == nil {
			t.Errorf("%s doesn't answer community %q", device.Name, community)
			continue
		}
		if port, err := agent.HandleGet(".1.3.6.1.2.1.17.4.3.1.2" + macOID); err != nil || port == nil {
			t.Errorf("%s doesn't show the learned client in %q: %v", device.Name, community, err)
		}
	}
}
