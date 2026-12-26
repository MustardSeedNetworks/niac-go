package protocols

import (
	"net"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

func listedPorts() map[string]layers.TCPPort {
	return map[string]layers.TCPPort{
		converter.ServiceHTTPS: 443, converter.ServiceIPP: 631, converter.ServiceLDAP: 389, converter.ServiceLDAPS: 636,
		converter.ServiceMSSQL: 1433, converter.ServiceMySQL: 3306, converter.ServiceOPCUA: 4840,
		converter.ServicePostgreSQL: 5432, converter.ServiceRTSP: 554, converter.ServiceSMB: 445,
	}
}

func portTestDevice(services ...string) *config.Device {
	return &config.Device{
		Name: "host", MACAddress: net.HardwareAddr{2, 0, 0, 0, 0, 1},
		IPAddresses: []net.IP{net.ParseIP("192.0.2.1")}, Services: services,
	}
}

func wantOpen(t *testing.T, device *config.Device, port layers.TCPPort, open bool) {
	t.Helper()
	reply := serviceReply(t, device, port, &layers.TCP{SYN: true, Seq: 7})
	if reply == nil || reply.SYN != open || reply.RST == open {
		t.Errorf("port %d open = %t, want %t: %+v", port, !open, open, reply)
	}
}

// A device without settings has no open TCP port at all.
func TestDeviceWithoutServicesOpensNoPort(t *testing.T) {
	device := portTestDevice()
	for port := layers.TCPPort(1); port < 10000; port++ {
		wantOpen(t, device, port, false)
	}
}

// A host refuses what belongs to no connection, whatever the segment is, and
// never answers a reset (RFC 9293 section 3.10.7.1).
func TestClosedPortRefusesEverySegmentButAReset(t *testing.T) {
	withPayload := &layers.TCP{ACK: true, Seq: 8, Ack: 1001}
	withPayload.Payload = []byte("GET / HTTP/1.1\r\n\r\n")
	for name, tt := range map[string]struct {
		segment *layers.TCP
		seq     uint32
		ack     uint32
	}{
		"SYN":     {&layers.TCP{SYN: true, Seq: 7}, 0, 8},
		"FIN":     {&layers.TCP{FIN: true, Seq: 7}, 0, 8},
		"no flag": {&layers.TCP{Seq: 7}, 0, 7},
		"ACK":     {&layers.TCP{ACK: true, Seq: 7, Ack: 50}, 50, 0},
		"SYN-ACK": {&layers.TCP{SYN: true, ACK: true, Seq: 7, Ack: 50}, 50, 0},
		"data":    {withPayload, 1001, 0},
	} {
		reply := serviceReply(t, portTestDevice(), TCPPortHTTP, tt.segment)
		if reply == nil || !reply.RST || reply.Seq != tt.seq || reply.Ack != tt.ack || reply.ACK != (tt.ack != 0) {
			t.Errorf("%s: %+v, want a reset with seq %d and ack %d", name, reply, tt.seq, tt.ack)
		}
	}
	for _, reset := range []*layers.TCP{{RST: true, Seq: 7}, {RST: true, ACK: true, Seq: 7, Ack: 9}} {
		if reply := serviceReply(t, portTestDevice(), TCPPortHTTP, reset); reply != nil {
			t.Errorf("a reset was answered: %+v", reply)
		}
	}
}

func TestDeviceOpensTheServicesItLists(t *testing.T) {
	ports := listedPorts()
	if len(ports) != len(converter.DeviceServices()) {
		t.Fatalf("this test knows %d services, NIAC %d", len(ports), len(converter.DeviceServices()))
	}
	for _, listed := range converter.DeviceServices() {
		device := portTestDevice(listed)
		wantOpen(t, device, TCPPortHTTP, false)
		for name, port := range ports {
			wantOpen(t, device, port, name == listed)
		}
	}
}

func TestPort80FollowsTheHTTPBlock(t *testing.T) {
	device := portTestDevice(converter.ServiceHTTPS)
	device.HTTPConfig = &config.HTTPConfig{ServerName: "nginx"}
	wantOpen(t, device, TCPPortHTTP, false)
	device.HTTPConfig.Enabled = true
	wantOpen(t, device, TCPPortHTTP, true)
}

// A captive portal has to answer on a device that serves no page of its own.
func TestCaptivePortalOpensPort80(t *testing.T) {
	device := portTestDevice()
	conversation := newServiceConversation(t, device, TCPPortHTTP)
	state := devicestate.NewStore(devicestate.Identity{Hostname: device.Name})
	conversation.stack.deviceStates = map[*config.Device]*devicestate.Store{device: state}
	for _, armed := range []int{0, 1, 0} {
		if err := state.SetDeviceFault("captive_portal", armed); err != nil {
			t.Fatal(err)
		}
		reply := conversation.reply(&layers.TCP{SYN: true, Seq: 7})
		if reply == nil || reply.SYN != (armed == 1) {
			t.Errorf("fault %d: %+v", armed, reply)
		}
	}
}

func TestPort80OverIPv6FollowsTheHTTPBlock(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		device := portTestDevice()
		device.IPAddresses = append(device.IPAddresses, net.ParseIP("2001:db8::1"))
		device.HTTPConfig = &config.HTTPConfig{Enabled: enabled}
		stack := newTestStackInternal(t)
		ethernet := &layers.Ethernet{
			SrcMAC: net.HardwareAddr{0xaa, 0, 0, 0, 0, 1}, DstMAC: device.MACAddress,
			EthernetType: layers.EthernetTypeIPv6,
		}
		ip := &layers.IPv6{
			Version: 6, HopLimit: 64, NextHeader: layers.IPProtocolTCP,
			SrcIP: net.ParseIP("2001:db8::9"), DstIP: net.ParseIP("2001:db8::1"),
		}
		tcp := &layers.TCP{SrcPort: 40000, DstPort: TCPPortHTTP, SYN: true, Seq: 7}
		if err := tcp.SetNetworkLayerForChecksum(ip); err != nil {
			t.Fatal(err)
		}
		buffer := gopacket.NewSerializeBuffer()
		options := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}
		if err := gopacket.SerializeLayers(buffer, options, ethernet, ip, tcp); err != nil {
			t.Fatal(err)
		}
		pkt := &Packet{Buffer: buffer.Bytes(), Length: len(buffer.Bytes()), SerialNumber: 1}
		decoded := gopacket.NewPacket(pkt.Buffer, layers.LayerTypeEthernet, gopacket.Default)
		NewTCPHandler(stack).HandlePacketV6(pkt, decoded, ip, []*config.Device{device})
		reply := gopacket.NewPacket((<-stack.sendQueue).Buffer, layers.LayerTypeEthernet, gopacket.Default)
		answer, _ := reply.Layer(layers.LayerTypeTCP).(*layers.TCP)
		if answer == nil || answer.SYN != enabled || answer.RST == enabled {
			t.Errorf("http enabled %t: %+v", enabled, answer)
		}
	}
}
