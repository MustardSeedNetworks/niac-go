//go:build (linux || darwin) && integration

package wiretest_test

import (
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/scenario"
)

// A tester's DNS test lists the resolvers its lease named and fails over from
// the primary to the secondary. On a pack attachment the lease must name both,
// primary first, and each must answer the names a tester looks up identically,
// or the failover a technician is demonstrating shows two different networks.
func TestAttachmentLeaseNamesTwoResolversThatAgree(t *testing.T) {
	authored, attachment := startPack(t, "hospital")
	server := attachment.dhcpServer
	if server.DHCPConfig == nil {
		t.Fatalf("%s serves the %s scope but authors no DHCP server", server.Name, attachment.network)
	}

	offer := dhcpExchange(t, openClient(t), clientMAC(t), 0xd25d0002, layers.DHCPMsgTypeDiscover, nil)
	offered := dhcpOptionIPs(offer, layers.DHCPOptDNS)
	want := server.DHCPConfig.DomainNameServers
	if len(offered) != 2 || !slices.EqualFunc(offered, want, net.IP.Equal) {
		t.Fatalf("DHCPOFFER option 6 = %v, want the authored primary and secondary %v", offered, want)
	}

	resolvers := make([]*config.Device, len(offered))
	for index, address := range offered {
		resolvers[index] = deviceOwning(t, authored, address)
	}
	domain := packDomain(t, "hospital")
	names := []string{
		strings.ToLower(resolvers[0].Name) + "." + domain,
		strings.ToLower(resolvers[1].Name) + "." + domain,
		"www.google.com",
	}
	for index, name := range names {
		primary := resolveVia(t, offered[0], name, uint16(0xd200+index))
		secondary := resolveVia(t, offered[1], name, uint16(0xd210+index))
		if primary == "" || primary != secondary {
			t.Errorf("%s: primary %s answered %q, secondary %s answered %q",
				name, offered[0], primary, offered[1], secondary)
		}
	}
}

// dhcpOptionIPs is every IPv4 address an option carries, in order.
func dhcpOptionIPs(pkt *layers.DHCPv4, want layers.DHCPOpt) []net.IP {
	var addresses []net.IP
	for _, opt := range pkt.Options {
		if opt.Type != want {
			continue
		}
		for offset := 0; offset+net.IPv4len <= len(opt.Data); offset += net.IPv4len {
			addresses = append(addresses, net.IP(slices.Clone(opt.Data[offset:offset+net.IPv4len])))
		}
	}
	return addresses
}

func deviceOwning(t *testing.T, cfg *config.Config, address net.IP) *config.Device {
	t.Helper()
	for index := range cfg.Devices {
		if slices.ContainsFunc(cfg.Devices[index].IPAddresses, address.Equal) {
			return &cfg.Devices[index]
		}
	}
	t.Fatalf("no simulated device owns resolver %s", address)
	return nil
}

// resolveVia is the first A record resolver returns for name over the wire,
// or "" when it answers without one.
func resolveVia(t *testing.T, resolver net.IP, name string, id uint16) string {
	t.Helper()
	conn, err := net.DialTimeout("udp4", net.JoinHostPort(resolver.String(), "53"), 5*time.Second)
	if err != nil {
		t.Fatalf("dialing resolver %s: %v", resolver, err)
	}
	defer func() { _ = conn.Close() }()
	response, answered := tryResolveOverTheWire(t, conn, name, id, faultResolveWindow)
	if !answered {
		t.Fatalf("resolver %s did not answer %s within %s", resolver, name, faultResolveWindow)
	}
	if response.ResponseCode != layers.DNSResponseCodeNoErr || len(response.Answers) == 0 {
		return ""
	}
	return response.Answers[0].IP.String()
}

func packDomain(t *testing.T, id string) string {
	t.Helper()
	for _, pack := range scenario.Packs() {
		if pack.ID == id {
			return pack.Request.Domain
		}
	}
	t.Fatalf("no pack with id %q", id)
	return ""
}
