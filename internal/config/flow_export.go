package config

import (
	"fmt"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// The formats a device can export its flows in.
const (
	FlowFormatNetFlow9 = "netflow9"
	FlowFormatIPFIX    = "ipfix"
	FlowFormatSFlow5   = "sflow5"

	// DefaultFlowsPerSecond is what a device exports without its own setting.
	DefaultFlowsPerSecond = 10
	// MaxFlowsPerSecond bounds one device, and all devices of a simulation
	// together.
	MaxFlowsPerSecond = 1000

	// DefaultSampling is one sample in how many packets sFlow takes without a
	// setting, and MaxSampling the most it can be set to.
	DefaultSampling = 1000
	MaxSampling     = 1_000_000

	maxFlowCollectors = converter.MaxFlowCollectors
	limitedBroadcast  = "255.255.255.255"
)

// FlowExportConfig sends a device's traffic as flows to collectors.
type FlowExportConfig struct {
	Enabled        bool
	Collectors     []string
	Format         string
	FlowsPerSecond int
	Sampling       uint32
}

func parseFlowExportConfig(source *converter.FlowExportConfig) *FlowExportConfig {
	if source == nil {
		return nil
	}
	return &FlowExportConfig{
		Enabled: source.Enabled, Collectors: slices.Clone(source.Collectors),
		Format: source.Format, FlowsPerSecond: source.FlowsPerSecond, Sampling: source.Sampling,
	}
}

func flowExportToYAML(cfg *FlowExportConfig) *converter.FlowExportConfig {
	if cfg == nil {
		return nil
	}
	return &converter.FlowExportConfig{
		Enabled: cfg.Enabled, Collectors: slices.Clone(cfg.Collectors),
		Format: cfg.Format, FlowsPerSecond: cfg.FlowsPerSecond, Sampling: cfg.Sampling,
	}
}

// oneHost reports whether address can be a single host on the network, and not
// a group, a broadcast or this machine.
func oneHost(device *Device, address netip.Addr) bool {
	if address.IsUnspecified() || address.IsMulticast() || address.IsLoopback() ||
		address == netip.MustParseAddr(limitedBroadcast) {
		return false
	}
	return !slices.ContainsFunc(device.Interfaces, func(iface Interface) bool {
		prefix, err := netip.ParsePrefix(iface.Address)
		return err == nil && prefix.Addr().Is4() && prefix.Bits() < prefix.Addr().BitLen()-1 &&
			prefix.Contains(address) && !prefix.Contains(address.Next())
	})
}

func (v *Validator) validateFlowExport(device *Device, prefix string) {
	export := device.FlowExportConfig
	if export == nil || !export.Enabled {
		return
	}
	prefix += ".flow_export"
	v.validateFlowCollectors(device, export.Collectors, prefix+".collectors")
	if !slices.Contains([]string{"", FlowFormatNetFlow9, FlowFormatIPFIX, FlowFormatSFlow5}, export.Format) {
		v.addError(prefix+".format", i18n.FoundFlowFormatUnknown, apierr.Values{"format": export.Format})
	}
	if export.FlowsPerSecond < 0 || export.FlowsPerSecond > MaxFlowsPerSecond {
		v.addError(prefix+".flows_per_second", i18n.FoundFlowRateOutOfRange,
			apierr.Values{"limit": MaxFlowsPerSecond})
	}
	if export.Sampling > MaxSampling {
		v.addError(prefix+".sampling", i18n.FoundFlowSamplingOutOfRange, apierr.Values{"limit": MaxSampling})
	}
	if sampled := export.Format == FlowFormatSFlow5; sampled && export.FlowsPerSecond != 0 {
		v.addError(prefix+".flows_per_second", i18n.FoundFlowRateWithSFlow, nil)
	} else if !sampled && export.Sampling != 0 {
		v.addError(prefix+".sampling", i18n.FoundFlowSamplingWithoutSFlow, nil)
	}
	if !SNMPv2Enabled(device.SNMPConfig) && !SNMPv3Enabled(device.SNMPv3Config) {
		v.addError(prefix, i18n.FoundFlowNeedsSNMP, nil)
	}
}

func (v *Validator) validateFlowCollectors(device *Device, collectors []string, prefix string) {
	if len(collectors) == 0 {
		v.addError(prefix, i18n.FoundFlowCollectorsMissing, nil)
	}
	if len(collectors) > maxFlowCollectors {
		v.addError(prefix, i18n.FoundFlowCollectorsTooMany, apierr.Values{"limit": maxFlowCollectors})
	}
	for index, collector := range collectors {
		path := fmt.Sprintf("%s[%d]", prefix, index)
		switch fault, port := checkUDPReceiver(collector); fault {
		case receiverUsable:
		case receiverEmpty:
			v.addError(path, i18n.FoundFlowCollectorEmpty, nil)
		case receiverNoAddress:
			v.addError(path, i18n.FoundFlowCollectorInvalid, apierr.Values{"collector": collector})
		case receiverBadPort:
			v.addError(path, i18n.FoundFlowCollectorPort, apierr.Values{"port": port})
		}
		if address, err := netip.ParseAddrPort(collector); err == nil && !oneHost(device, address.Addr()) {
			v.addError(path, i18n.FoundFlowCollectorAddress, apierr.Values{"address": collector})
		}
	}
}
