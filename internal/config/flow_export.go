package config

import (
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// The formats a device can export its flows in.
const (
	FlowFormatNetFlow9 = "netflow9"
	FlowFormatIPFIX    = "ipfix"

	// DefaultFlowsPerSecond is what a device exports without its own setting.
	DefaultFlowsPerSecond = 10
	// MaxFlowsPerSecond bounds one device, and all devices of a simulation
	// together.
	MaxFlowsPerSecond = 1000
)

// FlowExportConfig sends a device's traffic as flows to collectors.
type FlowExportConfig struct {
	Enabled        bool
	Collectors     []string
	Format         string
	FlowsPerSecond int
}

func parseFlowExportConfig(source *converter.FlowExportConfig) *FlowExportConfig {
	if source == nil {
		return nil
	}
	return &FlowExportConfig{
		Enabled: source.Enabled, Collectors: slices.Clone(source.Collectors),
		Format: source.Format, FlowsPerSecond: source.FlowsPerSecond,
	}
}

func flowExportToYAML(cfg *FlowExportConfig) *converter.FlowExportConfig {
	if cfg == nil {
		return nil
	}
	return &converter.FlowExportConfig{
		Enabled: cfg.Enabled, Collectors: slices.Clone(cfg.Collectors),
		Format: cfg.Format, FlowsPerSecond: cfg.FlowsPerSecond,
	}
}

func (v *Validator) validateFlowExport(device *Device, prefix string) {
	export := device.FlowExportConfig
	if export == nil || !export.Enabled {
		return
	}
	prefix += ".flow_export"
	if len(export.Collectors) == 0 {
		v.addError(prefix+".collectors", "flow export requires at least one collector")
	}
	for index, collector := range export.Collectors {
		v.validateUDPReceiver(collector, fmt.Sprintf("%s.collectors[%d]", prefix, index), "flow export")
	}
	if !slices.Contains([]string{"", FlowFormatNetFlow9, FlowFormatIPFIX}, export.Format) {
		v.addError(prefix+".format", "unknown flow export format: "+export.Format)
	}
	if export.FlowsPerSecond < 0 || export.FlowsPerSecond > MaxFlowsPerSecond {
		v.addError(prefix+".flows_per_second",
			fmt.Sprintf("flows per second must be between 1 and %d", MaxFlowsPerSecond))
	}
	if !SNMPv2Enabled(device.SNMPConfig) && !SNMPv3Enabled(device.SNMPv3Config) {
		v.addError(prefix, "flow export needs SNMP on the device, whose interface counters the flows come from")
	}
}
