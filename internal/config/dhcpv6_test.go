package config

import (
	"strings"
	"testing"
)

func loadDHCPv6(t *testing.T, block string) (*Config, error) {
	t.Helper()
	return LoadYAMLBytes([]byte(`
devices:
  - name: srv
    type: server
    mac: "02:00:00:00:09:02"
    ips: ["fd00:51:d2::2"]
    dhcpv6:
` + block))
}

func TestDHCPv6BlockIsChecked(t *testing.T) {
	const pool = "      enabled: true\n      pools:\n        - "
	for block, want := range map[string]string{
		pool + `{network: "fd00:51:d2::/64", range_start: "fd00:51:d2::1", range_end: "fd00:51:d2::ff"}`: "",
		pool + `{range_start: "fd00:51:d2::1", range_end: "fd00:51:d2::ff"}`:                             "",
		pool + `{network: "fd00:51:d2::/64"}`:                                                            "range_start",
		pool + `{range_start: "fd00:51:d2::9", range_end: "fd00:51:d2::1"}`:                              "ascending",
		pool + `{range_start: "10.0.0.1", range_end: "10.0.0.9"}`:                                        "IPv6",
		pool + `{range_start: "fe80::1", range_end: "fe80::9"}`:                                          "link-local",
		pool + `{network: "fd00:51::/64", range_start: "fd00:51:d2::1", range_end: "fd00:51:d2::ff"}`:    "whole range",
		pool + `{range_start: "fd00:51:d2::1", range_end: "fd00:51:d3::1"}`:                              "whole range",
		"      preferred_lifetime: 20\n      valid_lifetime: 10":                                         "preferred_lifetime",
		`      dns_servers: ["10.0.0.53"]`:                                                               "dns_servers[0]",
		"      dns_servers: [" + strings.Repeat(`"fd00::53", `, 40) + "]":                                "one answer",
		`      sip_domains: ["sip..example"]`:                                                            "sip_domains[0]",
	} {
		cfg, err := loadDHCPv6(t, block)
		if err != nil {
			t.Fatalf("%s: %v", block, err)
		}
		result := NewValidator("").Validate(cfg)
		var lines []string
		for _, problem := range result.Errors {
			lines = append(lines, problem.Field+": "+problem.Message)
		}
		text := strings.Join(lines, "\n")
		if (want == "") != (text == "") || !strings.Contains(text, want) {
			t.Errorf("%s\ngives %q, want %q", block, text, want)
		}
	}
}

func TestDHCPv6MissingLifetimeFitsTheOther(t *testing.T) {
	for block, want := range map[string][2]uint32{
		"      enabled: true":               {604800, 2592000},
		"      valid_lifetime: 3600":        {3600, 3600},
		"      valid_lifetime: 5000000":     {604800, 5000000},
		"      preferred_lifetime: 60":      {60, 2592000},
		"      preferred_lifetime: 5000000": {5000000, 5000000},
	} {
		cfg, err := loadDHCPv6(t, block)
		if err != nil {
			t.Fatal(err)
		}
		got := cfg.Devices[0].DHCPv6Config
		if got.PreferredLifetime != want[0] || got.ValidLifetime != want[1] {
			t.Errorf("%s gives %d and %d, want %v", block, got.PreferredLifetime, got.ValidLifetime, want)
		}
	}
}

// A typing mistake must not leave clients without a server the file names.
func TestDHCPv6ServerThatIsNoAddressIsRefused(t *testing.T) {
	_, err := loadDHCPv6(t, `      ntp_servers: ["fd00::1", "fd00::g"]`)
	if err == nil || !strings.Contains(err.Error(), "device srv: dhcpv6.ntp_servers") {
		t.Errorf("error %v", err)
	}
}

func TestDHCPv6ServerThatIsOffIsNamed(t *testing.T) {
	const dns = `dns_servers: ["fd00::53"]`
	for block, silent := range map[string]bool{
		"      " + dns: true, "      enabled: true\n      " + dns: false, "      enabled: false": false,
	} {
		cfg, err := loadDHCPv6(t, block)
		if err != nil {
			t.Fatal(err)
		}
		warned := false
		for _, warning := range NewValidator("").Validate(cfg).Warnings {
			warned = warned || strings.Contains(warning.Message, "srv has DHCPv6 settings")
		}
		if warned != silent || (len(SilentDHCPv6Servers(cfg)) == 1) != silent {
			t.Errorf("%q: warned %t, named %v, want %t", block, warned, SilentDHCPv6Servers(cfg), silent)
		}
	}
}
