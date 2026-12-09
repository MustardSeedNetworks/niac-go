//go:build (linux || darwin) && integration

package wiretest_test

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcap"
	"github.com/gosnmp/gosnmp"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// transcriptDirEnv names a directory each pack's wire transcript is written
// to. CI runs this test on Linux and on macOS and diffs the two directories,
// which is the cross-platform comparison: the same pack must put the same
// frames on the wire whichever kernel the daemon runs on.
const transcriptDirEnv = "NIAC_WIRETEST_TRANSCRIPTS"

// parityWindow covers one full CDP interval (60 s) after the tester's capture
// opens: the session's first advertisement goes out at start, before the
// tester is listening, so the next is the first it can hear.
const parityWindow = 75 * time.Second

// The system-group objects a discovery tool reads first. sysUpTime is left
// out: it differs on every poll, on every platform.
const (
	oidSysDescr    = ".1.3.6.1.2.1.1.1.0"
	oidSysObjectID = ".1.3.6.1.2.1.1.2.0"
	oidSysContact  = ".1.3.6.1.2.1.1.4.0"
	oidSysLocation = ".1.3.6.1.2.1.1.6.0"
	oidSysServices = ".1.3.6.1.2.1.1.7.0"
)

func parityObjects() []string {
	return []string{oidSysDescr, oidSysObjectID, oidSysContact, oidSysName, oidSysLocation, oidSysServices}
}

// Every shipped pack, served on the platform this test runs on, answers a
// tester on its attachment port the way CT304 does: the gateway resolves to
// its authored MAC, the access switch announces itself in LLDP and CDP, and
// SNMP answers both on the attachment network and across the routed sites.
// What arrived is written down as a transcript so that two platforms' runs can
// be compared field for field.
func TestEveryShippedPackOnTheWire(t *testing.T) {
	for _, pack := range scenario.Packs() {
		t.Run(pack.ID, func(t *testing.T) {
			// Listening before the pack starts catches the access switch's
			// first LLDP and CDP, which go out at start; the next CDP is a
			// full minute later.
			handle := openClient(t)
			authored, attachment := startPack(t, pack.ID)
			lines := probePack(t, handle, authored, attachment)
			writeTranscript(t, pack.ID, lines)
		})
	}
}

// probePack drives the tester's side of the exchange and returns the
// transcript, one sorted line per observed fact.
func probePack(t *testing.T, handle *pcap.Handle, authored *config.Config, attachment packAttachment) []string {
	t.Helper()
	src := clientMAC(t)
	client := attachment.client.Addr()
	port := attachment.ports[0]
	accessSwitch := deviceNamed(t, authored, port.Device)
	remote := routedAgent(t, authored, attachment)

	probe := &parityProbe{
		t: t, handle: handle, src: src, client: client, gateway: attachment.gateway,
		answers: map[string]string{},
	}
	targets := []*config.Device{attachment.gatewayDevice, remote}
	lines := probe.collect(targets, advertisedName(accessSwitch))
	if got := probe.gatewayMAC.String(); got != attachment.gatewayDevice.MACAddress.String() {
		t.Errorf("gateway %s answered ARP from %s, want the authored %s MAC %s",
			attachment.gateway, got, attachment.gatewayDevice.Name, attachment.gatewayDevice.MACAddress)
	}

	for _, device := range targets {
		key := device.IPAddresses[0].String() + " " + oidSysName
		if got, want := probe.answers[key], device.SNMPConfig.SysName; !strings.Contains(got, want) {
			t.Errorf("%s sysName over the wire = %q, want %q", device.Name, got, want)
		}
	}
	if !slices.ContainsFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "lldp ") && strings.Contains(line, port.Interface)
	}) {
		t.Errorf("no LLDP from %s naming the tester's port %s", accessSwitch.Name, port.Interface)
	}
	slices.Sort(lines)
	return lines
}

// routedAgent is the first SNMP agent in the pack that the tester reaches only
// through its gateway, so the probe covers the routed path, not just the
// attachment segment.
func routedAgent(t *testing.T, authored *config.Config, attachment packAttachment) *config.Device {
	t.Helper()
	routed := siteRoutes(attachment.topology, attachment.network)
	for index := range authored.Devices {
		device := &authored.Devices[index]
		if device.SNMPConfig.Community == "" || len(device.IPAddresses) == 0 {
			continue
		}
		address, ok := netip.AddrFromSlice(device.IPAddresses[0].To4())
		if !ok {
			continue
		}
		if slices.ContainsFunc(routed, func(site netip.Prefix) bool { return site.Contains(address) }) {
			return device
		}
	}
	t.Fatal("the pack has no SNMP agent behind its attachment gateway")
	return nil
}

func arpRequest(t *testing.T, src net.HardwareAddr, client, target netip.Addr) []byte {
	t.Helper()
	return serialize(t,
		&layers.Ethernet{
			SrcMAC: src, DstMAC: net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
			EthernetType: layers.EthernetTypeARP,
		},
		&layers.ARP{
			AddrType: layers.LinkTypeEthernet, Protocol: layers.EthernetTypeIPv4,
			HwAddressSize: 6, ProtAddressSize: 4, Operation: layers.ARPRequest,
			SourceHwAddress: src, SourceProtAddress: client.AsSlice(),
			DstHwAddress: net.HardwareAddr{0, 0, 0, 0, 0, 0}, DstProtAddress: target.AsSlice(),
		})
}

// parityProbe resolves the gateway and sends SNMP from raw frames rather than
// a kernel socket, so the exchange is identical on every platform and the
// reply's IP TTL -- which shows the routed hops -- is part of what is
// compared. Everything is read from one packet source: a second source on the
// same handle would take frames the first one is waiting for.
type parityProbe struct {
	t          *testing.T
	handle     *pcap.Handle
	src        net.HardwareAddr
	client     netip.Addr
	gateway    netip.Addr
	gatewayMAC net.HardwareAddr
	requestID  uint32
	answers    map[string]string // "<agent> <oid>" -> value and TTL
}

// collect polls every target until each object has answered and the access
// switch has been heard in LLDP and CDP, and returns what it saw.
func (p *parityProbe) collect(targets []*config.Device, switchName string) []string {
	p.t.Helper()
	packets := gopacket.NewPacketSource(p.handle, p.handle.LinkType()).Packets()
	lldp, cdp := "", ""
	want := len(targets) * len(parityObjects())
	deadline := time.After(parityWindow)
	retry := time.NewTicker(500 * time.Millisecond)
	defer retry.Stop()
	arp := arpRequest(p.t, p.src, p.client, p.gateway)
	p.write(arp)
	for p.gatewayMAC == nil || len(p.answers) < want || lldp == "" || cdp == "" {
		select {
		case packet := <-packets:
			if line := lldpLine(packet, switchName); line != "" && lldp == "" {
				lldp = line
			}
			if line := cdpLine(packet, switchName); line != "" && cdp == "" {
				cdp = line
			}
			p.recordARP(packet)
			p.record(packet)
		case <-retry.C:
			if p.gatewayMAC == nil {
				p.write(arp)
				continue
			}
			p.poll(targets)
		case <-deadline:
			p.t.Fatalf("after %s: gateway MAC %v, %d of %d SNMP answers, LLDP %q, CDP %q",
				parityWindow, p.gatewayMAC, len(p.answers), want, lldp, cdp)
		}
	}
	lines := []string{fmt.Sprintf("arp %s is-at %s", p.gateway, p.gatewayMAC), lldp, cdp}
	for key, value := range p.answers {
		lines = append(lines, "snmp "+key+" = "+value)
	}
	return lines
}

func (p *parityProbe) poll(targets []*config.Device) {
	p.t.Helper()
	for _, device := range targets {
		agent := device.IPAddresses[0].String()
		for _, oid := range parityObjects() {
			if _, done := p.answers[agent+" "+oid]; done {
				continue
			}
			p.requestID++
			request := &gosnmp.SnmpPacket{
				Version: gosnmp.Version2c, Community: device.SNMPConfig.Community,
				PDUType: gosnmp.GetRequest, RequestID: p.requestID,
				Variables: []gosnmp.SnmpPDU{{Name: oid, Type: gosnmp.Null}},
			}
			payload, err := request.MarshalMsg()
			if err != nil {
				p.t.Fatalf("encoding the SNMP request: %v", err)
			}
			ip := &layers.IPv4{
				Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP,
				SrcIP: p.client.AsSlice(), DstIP: device.IPAddresses[0].To4(),
			}
			udp := &layers.UDP{SrcPort: 40161, DstPort: 161}
			if err = udp.SetNetworkLayerForChecksum(ip); err != nil {
				p.t.Fatalf("checksumming the SNMP request: %v", err)
			}
			frame := serialize(p.t,
				&layers.Ethernet{SrcMAC: p.src, DstMAC: p.gatewayMAC, EthernetType: layers.EthernetTypeIPv4},
				ip, udp, gopacket.Payload(payload))
			p.write(frame)
		}
	}
}

func (p *parityProbe) write(frame []byte) {
	p.t.Helper()
	if err := p.handle.WritePacketData(frame); err != nil {
		p.t.Fatalf("writing to %s: %v", testIface, err)
	}
}

func (p *parityProbe) recordARP(packet gopacket.Packet) {
	reply, ok := packet.Layer(layers.LayerTypeARP).(*layers.ARP)
	if !ok || reply.Operation != layers.ARPReply || p.gatewayMAC != nil {
		return
	}
	if sender, valid := netip.AddrFromSlice(reply.SourceProtAddress); valid && sender == p.gateway {
		p.gatewayMAC = net.HardwareAddr(reply.SourceHwAddress)
	}
}

func (p *parityProbe) record(packet gopacket.Packet) {
	udp, ok := packet.Layer(layers.LayerTypeUDP).(*layers.UDP)
	if !ok || udp.SrcPort != 161 || udp.DstPort != 40161 {
		return
	}
	ip, ok := packet.Layer(layers.LayerTypeIPv4).(*layers.IPv4)
	if !ok {
		return
	}
	response, err := (&gosnmp.GoSNMP{}).SnmpDecodePacket(udp.Payload)
	if err != nil || len(response.Variables) != 1 {
		return
	}
	variable := response.Variables[0]
	value := variable.Value
	if raw, isBytes := value.([]byte); isBytes {
		value = string(raw)
	}
	p.answers[ip.SrcIP.String()+" "+variable.Name] = fmt.Sprintf("%v %v ttl=%d", variable.Type, value, ip.TTL)
}

func lldpLine(packet gopacket.Packet, switchName string) string {
	info, ok := packet.Layer(layers.LayerTypeLinkLayerDiscoveryInfo).(*layers.LinkLayerDiscoveryInfo)
	if !ok || info.SysName != switchName {
		return ""
	}
	discovery, ok := packet.Layer(layers.LayerTypeLinkLayerDiscovery).(*layers.LinkLayerDiscovery)
	if !ok {
		return ""
	}
	return fmt.Sprintf("lldp chassis=%x port=%s ttl=%d sysName=%s sysDesc=%q caps=%v/%v mgmt=%x",
		discovery.ChassisID.ID, discovery.PortID.ID, discovery.TTL, info.SysName, info.SysDescription,
		info.SysCapabilities.SystemCap, info.SysCapabilities.EnabledCap, info.MgmtAddress.Address)
}

func cdpLine(packet gopacket.Packet, switchName string) string {
	info, ok := packet.Layer(layers.LayerTypeCiscoDiscoveryInfo).(*layers.CiscoDiscoveryInfo)
	if !ok || info.DeviceID != switchName {
		return ""
	}
	return fmt.Sprintf("cdp id=%s port=%s platform=%q version=%q native-vlan=%d addresses=%v",
		info.DeviceID, info.PortID, info.Platform, info.Version, info.NativeVLAN, info.Addresses)
}

// writeTranscript logs the transcript's digest and, when the transcript
// directory is set, writes it there for the cross-platform diff.
func writeTranscript(t *testing.T, pack string, lines []string) {
	t.Helper()
	body := strings.Join(lines, "\n") + "\n"
	t.Logf("%s wire transcript: %d lines, sha256 %x", pack, len(lines), sha256.Sum256([]byte(body)))
	dir := os.Getenv(transcriptDirEnv)
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("creating %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, pack+".txt"), []byte(body), 0o644); err != nil {
		t.Fatalf("writing the %s transcript: %v", pack, err)
	}
}
