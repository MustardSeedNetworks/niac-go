package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

const (
	defaultDHCPv6PrefixBits = 64
	// maxDHCPv6Settings is the octets that are left for settings in the
	// longest answer that fits an Ethernet frame.
	maxDHCPv6Settings = 640
)

var (
	errDHCPv6PoolRange   = errors.New("range_start and range_end must be IPv6 addresses in ascending order")
	errDHCPv6PoolScope   = errors.New("a client cannot use a multicast or link-local address")
	errDHCPv6PoolNetwork = errors.New("the whole range must be inside network, or one /64 without it")
	errDHCPv6Address     = errors.New("every entry must be an IPv6 address")
	errDHCPv6Settings    = errors.New("too many servers and names to fit into one answer")
	errDHCPv6Lifetimes   = errors.New("preferred_lifetime must not be longer than valid_lifetime")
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
	for index, pool := range c.Pools {
		if _, _, err := pool.Range(); err != nil {
			problems = append(problems, fmt.Errorf("pools[%d]: %w", index, err))
		}
	}
	if c.PreferredLifetime > c.ValidLifetime {
		problems = append(problems, errDHCPv6Lifetimes)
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
				problems = append(problems, fmt.Errorf("%s[%d]: %s is not an IPv6 address", list.field, index, address))
			}
		}
	}
	for _, list := range []struct {
		field string
		names []string
	}{{"domain_list", c.DomainList}, {"sip_domains", c.SIPDomains}} {
		for index, name := range list.names {
			if !isValidDomainName(name) {
				problems = append(problems, fmt.Errorf("%s[%d]: %q is not a domain name", list.field, index, name))
			}
		}
	}
	if c.settingsSize() > maxDHCPv6Settings {
		problems = append(problems, errDHCPv6Settings)
	}
	return errors.Join(problems...)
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
	if err := device.DHCPv6Config.Validate(); err != nil {
		v.addError(prefix+".dhcpv6", err.Error())
	}
	if device.DHCPv6Config.Silent() {
		v.addWarning(prefix+".dhcpv6.enabled", fmt.Sprintf(
			"%s has DHCPv6 settings, but its server is off and answers nobody; set enabled: true", device.Name))
	}
}
