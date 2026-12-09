package protocols

import (
	"net"
	"net/netip"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

// An access or direct attachment carries untagged frames, which decode as
// VLAN -1, while the devices behind it sit in the untagged segment. The
// conflict responder must answer there, as it does on a tagged segment
// (niac-go#3348).
func TestDuplicateIPAnswersUntaggedRequestOnAccessAttachment(t *testing.T) {
	for _, mode := range []fabric.AttachmentMode{fabric.ModeAccess, fabric.ModeDirect} {
		t.Run(string(mode), func(t *testing.T) {
			stack, owner, claimer := untaggedConflictStack(t, mode)
			address := netip.MustParseAddr("10.254.210.10")
			handler := NewARPHandler(stack)
			if got := handler.targetDevices(net.IP(address.AsSlice()), -1); len(got) != 1 {
				t.Fatalf("healthy baseline answered with %d identities, want the owner alone", len(got))
			}
			if err := stack.SetInterfaceAddressFault(claimer.Name, devicestate.InterfaceAddressFault{
				Interface: "Ethernet1", Type: devicestate.FaultDuplicateIP, Address: address,
			}); err != nil {
				t.Fatal(err)
			}
			seen := untaggedARPReplies(t, handler, address)
			if len(seen) != 2 || !seen[owner.MACAddress.String()] || !seen[claimer.MACAddress.String()] {
				t.Fatalf("untagged ARP replies came from %v, want the owner and the claimer", seen)
			}
			if got := handler.targetDevices(net.IP(address.AsSlice()), 200); len(got) != 1 {
				t.Fatalf("a tagged request for another VLAN reached the conflict responder: %d identities", len(got))
			}
		})
	}
}

// untaggedARPReplies sends an untagged ARP request for address and returns
// the hardware addresses that answered.
func untaggedARPReplies(t *testing.T, handler *ARPHandler, address netip.Addr) map[string]bool {
	t.Helper()
	handler.handleARPRequest(&Packet{VLAN: -1}, &layers.ARP{
		SourceHwAddress:   net.HardwareAddr{2, 0, 0, 0, 0, 0x99},
		SourceProtAddress: net.ParseIP("10.254.210.62").To4(),
		DstProtAddress:    address.AsSlice(),
	})
	seen := make(map[string]bool)
	for _, reply := range isolationReplies(handler.stack) {
		packet := gopacket.NewPacket(reply.Buffer, layers.LayerTypeEthernet, gopacket.Default)
		arp, ok := packet.Layer(layers.LayerTypeARP).(*layers.ARP)
		if !ok || arp.Operation != layers.ARPReply || reply.VLAN > 0 ||
			!net.IP(arp.SourceProtAddress).Equal(net.IP(address.AsSlice())) {
			t.Fatalf("unexpected reply on VLAN %d: %v", reply.VLAN, packet)
		}
		seen[net.HardwareAddr(arp.SourceHwAddress).String()] = true
	}
	return seen
}

func untaggedConflictStack(t *testing.T, mode fabric.AttachmentMode) (*Stack, config.Device, config.Device) {
	t.Helper()
	host := func(name, mac, address string) config.Device {
		hw, err := net.ParseMAC(mac)
		if err != nil {
			t.Fatal(err)
		}
		return config.Device{
			Name: name, Type: "server", MACAddress: hw,
			Interfaces: []config.Interface{{Name: "Ethernet1", Network: "lan", Address: address}},
		}
	}
	cfg := &config.Config{
		Networks:    []config.Network{{Name: "lan", Subnet: "10.254.210.0/26"}},
		Attachments: []config.LogicalAttachment{{Name: "tester", Network: "lan"}},
		Devices: []config.Device{
			host("owner", "02:00:00:00:c1:10", "10.254.210.10/26"),
			host("claimer", "02:00:00:00:c1:20", "10.254.210.20/26"),
		},
	}
	binding := fabric.Binding{Attachment: "tester", Interface: "eth0", Mode: mode, PolicyApproved: true}
	if mode == fabric.ModeAccess {
		binding.AccessVLAN = 200
	}
	report := fabric.Compile(cfg, binding)
	if !report.Safe {
		t.Fatalf("Compile() diagnostics = %#v", report.Diagnostics)
	}
	stack := NewStack(nil, cfg, logging.NewDebugConfig(0))
	stack.ConfigureFabric(&report.Topology)
	return stack, cfg.Devices[0], cfg.Devices[1]
}
