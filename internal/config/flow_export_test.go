package config

import (
	"net"
	"slices"
	"strings"
	"testing"
)

func TestFlowExportNeedsACollectorAndSNMP(t *testing.T) {
	collectors := []string{"192.0.2.50:2055"}
	tests := []struct {
		name   string
		export *FlowExportConfig
		noSNMP bool
		want   string
	}{
		{name: "not set"},
		{name: "off", export: &FlowExportConfig{}},
		{name: "on", export: &FlowExportConfig{Enabled: true, Collectors: collectors}},
		{name: "IPFIX", export: &FlowExportConfig{
			Enabled: true, Collectors: collectors, Format: FlowFormatIPFIX, FlowsPerSecond: MaxFlowsPerSecond,
		}},
		{name: "no collector", export: &FlowExportConfig{Enabled: true}, want: "flow_export.collectors"},
		{
			name: "no port", export: &FlowExportConfig{Enabled: true, Collectors: []string{"192.0.2.50"}},
			want: "flow_export.collectors[0]",
		},
		{
			name: "a name", export: &FlowExportConfig{Enabled: true, Collectors: []string{"collector:2055"}},
			want: "flow_export.collectors[0]",
		},
		{
			name: "format", export: &FlowExportConfig{Enabled: true, Collectors: collectors, Format: "netflow5"},
			want: "flow_export.format",
		},
		{
			name: "too many", export: &FlowExportConfig{Enabled: true, Collectors: collectors, FlowsPerSecond: 1001},
			want: "flow_export.flows_per_second",
		},
		{
			name: "no SNMP", export: &FlowExportConfig{Enabled: true, Collectors: collectors}, noSNMP: true,
			want: "flow_export",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			device := &Device{
				Name: "edge", IPAddresses: []net.IP{net.ParseIP("192.0.2.1")}, FlowExportConfig: test.export,
			}
			if !test.noSNMP {
				device.SNMPConfig.Community = "public"
			}
			validator := NewValidator("")
			validator.validateFlowExport(device, "device")
			var fields []string
			for _, problem := range validator.errors.Errors {
				fields = append(fields, strings.TrimPrefix(problem.Field, "device."))
			}
			var want []string
			if test.want != "" {
				want = []string{test.want}
			}
			if !slices.Equal(fields, want) {
				t.Errorf("problems with %v, want %v", fields, want)
			}
		})
	}
}
