package config

import "github.com/MustardSeedNetworks/niac-go/internal/converter"

const (
	// maxLLDPTTL is the largest value the 16-bit TTL TLV holds.
	maxLLDPTTL = 65535
	// holdIntervals is how many advertisement intervals an unauthored hold time
	// covers at least, which is the ratio of the CDP and FDP defaults.
	holdIntervals = 3
)

// ApplyDiscoveryDefaults gives every device without its own LLDP, CDP, EDP or
// FDP block the fleet's `discovery_protocols` default for it. An authored block
// wins whole, `enabled: false` included.
//
// It may run again after the defaults or the devices change: a block it gave
// earlier is replaced or taken back. Blocks are never edited in place, because
// a copied configuration shares them with the running one.
func (c *Config) ApplyDiscoveryDefaults() {
	defaults := c.DiscoveryProtocols
	if defaults == nil {
		defaults = &DiscoveryProtocols{}
	}
	for i := range c.Devices {
		c.Devices[i].inheritDiscovery(defaults)
	}
	for i := range c.Segments {
		for j := range c.Segments[i].Devices {
			c.Segments[i].Devices[j].inheritDiscovery(defaults)
		}
	}
}

func (d *Device) inheritDiscovery(defaults *DiscoveryProtocols) {
	if d.LLDPConfig == nil || d.LLDPConfig.Inherited {
		d.LLDPConfig = inheritedLLDP(defaults.LLDP)
	}
	if d.CDPConfig == nil || d.CDPConfig.Inherited {
		d.CDPConfig = inheritedCDP(defaults.CDP)
	}
	if d.EDPConfig == nil || d.EDPConfig.Inherited {
		d.EDPConfig = inheritedEDP(defaults.EDP)
	}
	if d.FDPConfig == nil || d.FDPConfig.Inherited {
		d.FDPConfig = inheritedFDP(defaults.FDP)
	}
}

func inheritedLLDP(protocol *ProtocolConfig) *LLDPConfig {
	if protocol == nil {
		return nil
	}
	block := parseLLDPConfig(&converter.LldpConfig{Enabled: protocol.Enabled, AdvertiseInterval: protocol.Interval})
	block.Inherited = true
	return block
}

func inheritedCDP(protocol *ProtocolConfig) *CDPConfig {
	if protocol == nil {
		return nil
	}
	block := parseCDPConfig(&converter.CdpConfig{Enabled: protocol.Enabled, AdvertiseInterval: protocol.Interval})
	block.Inherited = true
	return block
}

func inheritedEDP(protocol *ProtocolConfig) *EDPConfig {
	if protocol == nil {
		return nil
	}
	block := parseEDPConfig(&converter.EdpConfig{Enabled: protocol.Enabled, AdvertiseInterval: protocol.Interval})
	block.Inherited = true
	return block
}

func inheritedFDP(protocol *ProtocolConfig) *FDPConfig {
	if protocol == nil {
		return nil
	}
	block := parseFDPConfig(&converter.FdpConfig{Enabled: protocol.Enabled, AdvertiseInterval: protocol.Interval})
	block.Inherited = true
	return block
}

// holdFor is the hold time of a device that authors an interval and no hold
// time: the protocol's default, or longer where that would expire the device
// between two of its own advertisements.
func holdFor(interval, standard, longest int) int {
	return min(max(standard, holdIntervals*interval), longest)
}
