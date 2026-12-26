package api

import (
	"encoding/json"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// A device with a running DHCPv6 server lists it, with its settings.
func TestDeviceAnswerNamesItsDHCPv6Server(t *testing.T) {
	cfg, err := config.LoadYAMLBytes([]byte(`
devices:
  - name: srv
    mac: "02:00:00:00:00:01"
    ips: ["fd00::1"]
    dhcpv6:
      enabled: true
      pools: [{network: "fd00::/64", range_start: "fd00::10", range_end: "fd00::20"}]
      preferred_lifetime: 60
      valid_lifetime: 120
      dns_servers: ["fd00::53"]
      ntp_servers: ["fd00::2"]
`))
	if err != nil {
		t.Fatal(err)
	}
	answer := deviceToResponse(&cfg.Devices[0], true, false)
	got, err := json.Marshal(map[string]any{"protocols": answer.Protocols, "dhcpv6": answer.DHCPv6})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"dhcpv6":{"enabled":true,` +
		`"pools":[{"network":"fd00::/64","rangeStart":"fd00::10","rangeEnd":"fd00::20"}],` +
		`"preferredLifetime":60,"validLifetime":120,"dnsServers":["fd00::53"],"ntpServers":["fd00::2"]},` +
		`"protocols":["DHCPv6"]}`
	if string(got) != want {
		t.Errorf("answered\n%s\nwant\n%s", got, want)
	}
}
