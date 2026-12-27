package config

import (
	"fmt"
	"net"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

func (v *Validator) validateDHCPv4(cfg *DHCPConfig, prefix string) {
	if cfg == nil {
		return
	}
	if !converter.ValidDHCPv4Mask(cfg.SubnetMask) {
		v.addError(prefix+".subnet_mask", i18n.FoundSubnetMaskInvalid, nil)
	}
	if !converter.ValidDHCPv4Pool(cfg.PoolStart, cfg.PoolEnd) {
		v.addError(prefix+".pool_end", i18n.FoundDHCPPoolInvalid, apierr.Values{"limit": converter.MaxDHCPv4PoolSize})
	}
	for field, address := range map[string]net.IP{
		"router": cfg.Router, "server_identifier": cfg.ServerIdentifier, "next_server_ip": cfg.NextServerIP,
	} {
		if address != nil && address.To4() == nil {
			v.addError(prefix+"."+field, i18n.FoundNotIPv4, nil)
		}
	}
	v.validateDHCPv4Addresses(cfg, prefix)
}

func (v *Validator) validateDHCPv4Addresses(cfg *DHCPConfig, prefix string) {
	for field, addresses := range map[string][]net.IP{
		"domain_name_servers": cfg.DomainNameServers, "ntp_servers": cfg.NTPServers,
	} {
		for index, address := range addresses {
			if address.To4() == nil {
				v.addError(fmt.Sprintf("%s.%s[%d]", prefix, field, index), i18n.FoundNotIPv4, nil)
			}
		}
	}
	for index, lease := range cfg.ClientLeases {
		if lease.ClientIP.To4() == nil {
			v.addError(fmt.Sprintf("%s.client_leases[%d].client_ip", prefix, index), i18n.FoundNotIPv4, nil)
		}
	}
}

// validateDHCPRelayNeedsNetworks refuses relayed DHCP in a scenario with no
// routed networks: nothing there can carry a request to another network, so
// the scope or relay would load and never answer.
func (v *Validator) validateDHCPRelayNeedsNetworks(cfg *Config) {
	check := func(device *Device, prefix string) {
		if device.DHCPConfig != nil && len(device.DHCPConfig.Scopes) > 0 {
			v.addError(prefix+".dhcp.scopes", i18n.FoundDHCPScopesNeedNetworks, nil)
		}
		for i, iface := range device.Interfaces {
			if iface.DHCPRelay != "" {
				v.addError(fmt.Sprintf("%s.interfaces[%d].dhcp_relay", prefix, i), i18n.FoundDHCPRelayNeedsNetworks,
					nil)
			}
		}
	}
	for i := range cfg.Devices {
		check(&cfg.Devices[i], fmt.Sprintf("devices[%d]", i))
	}
	for i := range cfg.Segments {
		for j := range cfg.Segments[i].Devices {
			check(&cfg.Segments[i].Devices[j], fmt.Sprintf("segments[%d].devices[%d]", i, j))
		}
	}
}
