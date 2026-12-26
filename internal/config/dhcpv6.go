package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

const (
	defaultDHCPv6PrefixBits = 64
	// maxDHCPv6Settings is the octets that are left for settings in the
	// longest answer that fits an Ethernet frame.
	maxDHCPv6Settings = 640
)

var (
	errDHCPv6PoolRange   = i18n.FoundDHCPv6PoolRange.Err(nil, nil)
	errDHCPv6PoolScope   = i18n.FoundDHCPv6PoolScope.Err(nil, nil)
	errDHCPv6PoolNetwork = i18n.FoundDHCPv6PoolNetwork.Err(nil, nil)
	errDHCPv6Address     = errors.New("every entry must be an IPv6 address")
	errDHCPv6Settings    = i18n.FoundDHCPv6Settings.Err(nil, nil)
	errDHCPv6Lifetimes   = i18n.FoundDHCPv6Lifetimes.Err(nil, nil)
)

// Range is the first and the last address the pool hands out.
func (p DHCPv6Pool) Range() (netip.Addr, netip.Addr, error) {
	first, firstErr := netip.ParseAddr(p.RangeStart)
	last, lastErr := netip.ParseAddr(p.RangeEnd)
	if firstErr != nil || lastErr != nil || !unzonedIPv6(first) || !unzonedIPv6(last) || last.Less(first) {
		return netip.Addr{}, netip.Addr{}, errDHCPv6PoolRange
	}
	for _, address := range []netip.Addr{first, last} {
		if address.IsMulticast() || address.IsLinkLocalUnicast() || address.IsUnspecified() {
			return netip.Addr{}, netip.Addr{}, errDHCPv6PoolScope
		}
	}
	if prefix := p.Prefix(); !prefix.Contains(first) || !prefix.Contains(last) {
		return netip.Addr{}, netip.Addr{}, errDHCPv6PoolNetwork
	}
	return first, last, nil
}

func unzonedIPv6(address netip.Addr) bool {
	return address.Is6() && !address.Is4In6() && address.Zone() == ""
}

// Prefix is the pool's network, and the /64 its range starts in when it names
// none.
func (p DHCPv6Pool) Prefix() netip.Prefix {
	if p.Network != "" {
		prefix, _ := netip.ParsePrefix(p.Network)
		return prefix
	}
	first, _ := netip.ParseAddr(p.RangeStart)
	return netip.PrefixFrom(first, defaultDHCPv6PrefixBits)
}

// FillLifetimes sets a lifetime that is left out to its default, or to the
// other one when the default does not fit it.
func (c *DHCPv6Config) FillLifetimes() {
	if c.ValidLifetime == 0 {
		c.ValidLifetime = max(DefaultDHCPv6ValidLifetime, c.PreferredLifetime)
	}
	if c.PreferredLifetime == 0 {
		c.PreferredLifetime = min(DefaultDHCPv6PreferredLifetime, c.ValidLifetime)
	}
}

// Validate refuses what a DHCPv6 server could not hand out.
func (c *DHCPv6Config) Validate() error {
	var problems []error
	c.eachProblem(func(field string, err error) {
		if field != "" {
			err = fmt.Errorf("%s: %w", field, err)
		}
		problems = append(problems, err)
	})
	return errors.Join(problems...)
}

// eachProblem reports what Validate refuses, with the setting at fault or, for all
// of them together, no name.
func (c *DHCPv6Config) eachProblem(report func(field string, err error)) {
	for index, pool := range c.Pools {
		if _, _, err := pool.Range(); err != nil {
			report(fmt.Sprintf("pools[%d]", index), err)
		}
	}
	if c.PreferredLifetime > c.ValidLifetime {
		report("", errDHCPv6Lifetimes)
	}
	for _, list := range []struct {
		field     string
		addresses []net.IP
	}{
		{"dns_servers", c.DNSServers},
		{"sntp_servers", c.SNTPServers},
		{"ntp_servers", c.NTPServers},
		{"sip_servers", c.SIPServers},
	} {
		for index, address := range list.addresses {
			if address.To4() != nil {
				report(fmt.Sprintf("%s[%d]", list.field, index),
					i18n.FoundNotIPv6.Err(nil, apierr.Values{"address": address.String()}))
			}
		}
	}
	for _, list := range []struct {
		field string
		names []string
	}{{"domain_list", c.DomainList}, {"sip_domains", c.SIPDomains}} {
		for index, name := range list.names {
			if !isValidDomainName(name) {
				report(fmt.Sprintf("%s[%d]", list.field, index),
					i18n.FoundNotDomainName.Err(nil, apierr.Values{"name": name}))
			}
		}
	}
	if c.settingsSize() > maxDHCPv6Settings {
		report("", errDHCPv6Settings)
	}
}

// settingsSize is about how many octets the servers and names take in an
// answer.
func (c *DHCPv6Config) settingsSize() int {
	const (
		option    = 4
		lists     = 5
		ntpServer = 2*option + net.IPv6len
	)
	size := lists*option + len(c.NTPServers)*ntpServer +
		(len(c.DNSServers)+len(c.SNTPServers)+len(c.SIPServers))*net.IPv6len
	for _, name := range slices.Concat(c.DomainList, c.SIPDomains) {
		size += len(name) + len("..")
	}
	return size
}

// SilentDHCPv6Servers names the devices whose DHCPv6 settings do nothing,
// because their server is off.
func SilentDHCPv6Servers(cfg *Config) []string {
	var names []string
	collect := func(devices []Device) {
		for _, device := range devices {
			if device.DHCPv6Config.Silent() {
				names = append(names, device.Name)
			}
		}
	}
	collect(cfg.Devices)
	for _, segment := range cfg.Segments {
		collect(segment.Devices)
	}
	return names
}

// Silent reports settings that do nothing because the server is off.
func (c *DHCPv6Config) Silent() bool {
	return c != nil && !c.Enabled && len(c.Pools)+len(c.DNSServers)+len(c.DomainList)+len(c.SNTPServers)+
		len(c.NTPServers)+len(c.SIPServers)+len(c.SIPDomains) > 0
}

func (v *Validator) validateDHCPv6(device *Device, prefix string) {
	if device.DHCPv6Config == nil {
		return
	}
	device.DHCPv6Config.eachProblem(func(field string, err error) {
		if field != "" {
			field = "." + field
		}
		v.addProblem(prefix+".dhcpv6"+field, err)
	})
	if device.DHCPv6Config.Silent() {
		v.addWarning(prefix+".dhcpv6.enabled", fmt.Sprintf(
			"%s has DHCPv6 settings, but its server is off and answers nobody; set enabled: true", device.Name))
	}
}
