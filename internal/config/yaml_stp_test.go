package config

import (
	"strings"
	"testing"
)

func TestSTPSettings(t *testing.T) {
	tests := []struct {
		settings string
		priority uint16
		refused  string
	}{
		{settings: "enabled: true", priority: 32768},
		{settings: "enabled: true, bridge_priority: 0", priority: 0},
		{settings: "enabled: true, bridge_priority: 61440, version: mstp", priority: 61440},
		{settings: "enabled: true, bridge_priority: 5000", refused: "stp.bridge_priority: 5000 is not one of [0 4096 "},
		{settings: "enabled: true, hello_time: 1, max_age: 6, forward_delay: 4", priority: 32768},
		{settings: "enabled: true, hello_time: 10, max_age: 40, forward_delay: 30", priority: 32768},
		{settings: "enabled: true, hello_time: 11", refused: "stp.hello_time: 11 is above the maximum of 10"},
		{settings: "enabled: true, max_age: 5", refused: "stp.max_age: 5 is below the minimum of 6"},
		{settings: "enabled: true, max_age: 300", refused: "stp.max_age: 300 is above the maximum of 40"},
		{settings: "enabled: true, forward_delay: 3", refused: "stp.forward_delay: 3 is below the minimum of 4"},
		{settings: "enabled: true, version: pvst", refused: `stp.version: "pvst" is not one of [stp rstp mstp]`},
	}
	for _, test := range tests {
		t.Run(test.settings, func(t *testing.T) {
			document := "devices:\n  - name: sw\n    type: switch\n    mac: \"02:00:00:00:00:01\"\n    stp: {" +
				test.settings + "}\n"
			cfg, err := LoadYAMLBytes([]byte(document))
			if test.refused != "" {
				if err == nil || !strings.Contains(err.Error(), test.refused) {
					t.Fatalf("error %v, want %q", err, test.refused)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := cfg.Devices[0].STPConfig.Priority(); got != test.priority {
				t.Errorf("priority %d, want %d", got, test.priority)
			}
		})
	}
}
