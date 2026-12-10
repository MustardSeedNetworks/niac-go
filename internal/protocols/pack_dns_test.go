package protocols_test

import (
	"net"
	"strings"
	"testing"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// A tester plugged into any pack VLAN takes the resolver DHCP hands it and runs
// its default DNS test against an internet name. The site resolver holds only
// the site's own names, so it must forward the miss up the chain to the lab
// edge, which answers every simulated-internet name with the simulated internet
// (niac-go: CT304 CyberScope returned "name not found" for www.google.com on
// every pack VLAN).
func checkPackSiteResolversAnswerInternetNames(t *testing.T, shipped shippedPack) {
	t.Helper()
	resolvers := dhcpAdvertisedResolvers(shipped.cfg)
	if len(resolvers) == 0 {
		t.Fatal("no DHCP server advertises a resolver")
	}
	internet := net.ParseIP("8.8.8.8")
	names := []string{
		"www.google.com", "google.com", "cloudflare.com",
		"www.msftconnecttest.com", "connectivitycheck.gstatic.com",
	}
	for address, server := range resolvers {
		for _, name := range names {
			answer := queryPackResolver(t, shipped, server, address, name)
			if answer == nil {
				t.Errorf("%s (%s) did not answer %s", server.Name, address, name)
				continue
			}
			if answer.ResponseCode != layers.DNSResponseCodeNoErr || len(answer.Answers) == 0 ||
				!answer.Answers[0].IP.Equal(internet) {
				t.Errorf("%s (%s) %s = %v %v, want %s",
					server.Name, address, name, answer.ResponseCode, answer.Answers, internet)
			}
		}
	}
}

// testerLookupNameLimit is the longest name a NetAlly tester's DNS test takes
// in its Lookup Name field (CyberScope and EtherScope, lab alignment
// 2026-10-16).
const testerLookupNameLimit = 27

// A tester's DNS profile for a pack looks up the resolver DHCP handed it by
// that resolver's own name, so every advertised resolver's name must fit the
// tester's field and the resolver must answer it with its own address. Only
// those names are held to the limit: they are the ones a profile is built
// around (niac-go#3366).
func checkPackResolverNamesFitTheTester(t *testing.T, shipped shippedPack) {
	t.Helper()
	domain := shipped.manifest.Identity.Domain
	for address, server := range dhcpAdvertisedResolvers(shipped.cfg) {
		name := strings.ToLower(server.Name) + "." + domain
		if len(name) > testerLookupNameLimit {
			t.Errorf("%s is %d characters, a tester's lookup name takes at most %d",
				name, len(name), testerLookupNameLimit)
		}
		answer := queryPackResolver(t, shipped, server, address, name)
		if answer == nil || answer.ResponseCode != layers.DNSResponseCodeNoErr || len(answer.Answers) == 0 ||
			!answer.Answers[0].IP.Equal(net.ParseIP(address)) {
			t.Errorf("%s (%s) does not answer its own name %s", server.Name, address, name)
		}
	}
}

// A tester's DNS test lists both resolvers DHCP hands it and fails over from
// the primary to the secondary, so every pool must offer two distinct servers,
// and each must give the same answer for the names a tester looks up: both
// resolvers' own names and an internet name.
func checkPackDHCPOffersAgreeingResolverPair(t *testing.T, shipped shippedPack) {
	t.Helper()
	resolvers := dhcpAdvertisedResolvers(shipped.cfg)
	domain := shipped.manifest.Identity.Domain
	for i := range shipped.cfg.Devices {
		server := &shipped.cfg.Devices[i]
		if server.DHCPConfig == nil {
			continue
		}
		offered := server.DHCPConfig.DomainNameServers
		if len(offered) != 2 || offered[0].Equal(offered[1]) {
			t.Errorf("%s offers resolvers %v, want a primary and a distinct secondary", server.Name, offered)
			continue
		}
		primary, secondary := resolvers[offered[0].String()], resolvers[offered[1].String()]
		if primary == nil || secondary == nil {
			t.Errorf("%s offers %v, and not every address belongs to a device", server.Name, offered)
			continue
		}
		names := []string{
			strings.ToLower(primary.Name) + "." + domain,
			strings.ToLower(secondary.Name) + "." + domain,
			"www.google.com",
		}
		for _, name := range names {
			first := packResolverAnswer(t, shipped, primary, offered[0].String(), name)
			second := packResolverAnswer(t, shipped, secondary, offered[1].String(), name)
			if first == "" || first != second {
				t.Errorf("%s: %s via primary %s = %q, via secondary %s = %q",
					server.Name, name, primary.Name, first, secondary.Name, second)
			}
		}
	}
}

// packResolverAnswer is the first A record a resolver returns for name, or ""
// when it does not answer one.
func packResolverAnswer(t *testing.T, shipped shippedPack, server *config.Device, address, name string) string {
	t.Helper()
	answer := queryPackResolver(t, shipped, server, address, name)
	if answer == nil || answer.ResponseCode != layers.DNSResponseCodeNoErr || len(answer.Answers) == 0 {
		return ""
	}
	return answer.Answers[0].IP.String()
}

// dhcpAdvertisedResolvers maps each DHCP option 6 address to the device that
// owns it, which is the server a tester's lookups reach.
func dhcpAdvertisedResolvers(cfg *config.Config) map[string]*config.Device {
	resolvers := map[string]*config.Device{}
	for i := range cfg.Devices {
		dhcp := cfg.Devices[i].DHCPConfig
		if dhcp == nil {
			continue
		}
		for _, address := range dhcp.DomainNameServers {
			for j := range cfg.Devices {
				for _, owned := range cfg.Devices[j].IPAddresses {
					if owned.Equal(address) {
						resolvers[address.String()] = &cfg.Devices[j]
					}
				}
			}
		}
	}
	return resolvers
}

func queryPackResolver(
	t *testing.T, pack shippedPack, server *config.Device, address, name string,
) *layers.DNS {
	t.Helper()
	eth := &layers.Ethernet{
		SrcMAC: net.HardwareAddr{2, 0, 0, 0, 0, 0x99}, DstMAC: server.MACAddress,
		EthernetType: layers.EthernetTypeIPv4,
	}
	ip := &layers.IPv4{
		Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP,
		SrcIP: net.ParseIP("192.0.2.99"), DstIP: net.ParseIP(address),
	}
	udp := &layers.UDP{SrcPort: 45000, DstPort: 53}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		t.Fatal(err)
	}
	query := &layers.DNS{ID: 7, RD: true, Questions: []layers.DNSQuestion{
		{Name: []byte(name), Type: layers.DNSTypeA, Class: layers.DNSClassIN},
	}}
	buffer := gopacket.NewSerializeBuffer()
	options := gopacket.SerializeOptions{ComputeChecksums: true, FixLengths: true}
	if err := gopacket.SerializeLayers(buffer, options, eth, ip, udp, query); err != nil {
		t.Fatal(err)
	}
	packet := &protocols.Packet{Buffer: buffer.Bytes()}
	pack.stack.GetDNSHandler().HandleQuery(packet, ip, udp, []*config.Device{server})
	sent := pack.stack.SentPacketForTest()
	if sent == nil {
		return nil
	}
	decoded := gopacket.NewPacket(sent.Buffer, layers.LayerTypeEthernet, gopacket.Default)
	dns, _ := decoded.Layer(layers.LayerTypeDNS).(*layers.DNS)
	return dns
}
