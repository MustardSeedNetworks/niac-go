package config

import (
	"net"
	"slices"
	"strings"
	"testing"
)

func TestACollectorIsOneOtherHost(t *testing.T) {
	device := &Device{
		Name: "edge", SNMPConfig: SNMPConfig{Community: "public"},
		Interfaces: []Interface{{Address: "192.0.2.1/24"}, {Address: "198.51.100.0/31"}},
	}
	for address, valid := range map[string]bool{
		"192.0.2.50": true, "198.51.100.1": true, "203.0.113.255": true,
		"0.0.0.0": false, "255.255.255.255": false, "192.0.2.255": false,
		"224.0.0.5": false, "239.1.1.1": false, "127.0.0.1": false, "127.8.8.8": false,
	} {
		device.FlowExportConfig = &FlowExportConfig{Enabled: true, Collectors: []string{address + ":2055"}}
		validator := NewValidator("")
		validator.validateFlowExport(device, "device")
		if got := !validator.errors.HasErrors(); got != valid {
			t.Errorf("%s accepted: %v, want %v", address, got, valid)
		}
	}
}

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
		{name: "sFlow", export: &FlowExportConfig{
			Enabled: true, Collectors: collectors, Format: FlowFormatSFlow5, Sampling: MaxSampling,
		}},
		{
			name: "sFlow with a number of flows",
			export: &FlowExportConfig{
				Enabled: true, Collectors: collectors, Format: FlowFormatSFlow5, FlowsPerSecond: 10,
			},
			want: "flow_export.flows_per_second",
		},
		{
			name:   "flows with a sampling rate",
			export: &FlowExportConfig{Enabled: true, Collectors: collectors, Sampling: 100},
			want:   "flow_export.sampling",
		},
		{
			name: "sampling too rarely",
			export: &FlowExportConfig{
				Enabled: true, Collectors: collectors, Format: FlowFormatSFlow5, Sampling: MaxSampling + 1,
			},
			want: "flow_export.sampling",
		},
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
			name:   "as many collectors as allowed",
			export: &FlowExportConfig{Enabled: true, Collectors: slices.Repeat(collectors, 4)},
		},
		{
			name:   "a collector too many",
			export: &FlowExportConfig{Enabled: true, Collectors: slices.Repeat(collectors, 5)},
			want:   "flow_export.collectors",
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
