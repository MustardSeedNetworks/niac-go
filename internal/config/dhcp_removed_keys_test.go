package config_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// The DHCPv6 settings that stood under dhcp and that nothing read are refused
// by name, so a scenario that has one does not go on without it unnoticed.
func TestDHCPv6SettingsUnderDHCPAreRefused(t *testing.T) {
	for _, key := range []string{"sntp_servers_v6", "ntp_servers_v6", "sip_servers_v6", "sip_domains_v6"} {
		_, err := config.LoadYAMLBytes([]byte(`devices:
  - name: router1
    type: router
    mac: 00:11:22:33:44:55
    ip: 192.0.2.1
    dhcp:
      ` + key + `: ["2001:db8::1"]
`))
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: error = %v, want one that names it", key, err)
		}
	}
}
