package fabric_test

import (
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestCompileChecksDHCPv6Pools(t *testing.T) {
	for name, test := range map[string]struct {
		network, first, last string
		off                  bool
		code                 fabric.DiagnosticCode
	}{
		"on the server's network": {first: "fd00:10:200::10", last: "fd00:10:200::20"},
		"on another network":      {first: "fd00:99::10", last: "fd00:99::20", code: fabric.CodeDHCPv6PoolOffLink},
		"past the network's end":  {first: "fd00:10:200::10", last: "fd00:10:201::1", code: fabric.CodeInvalidDHCPRange},
		"wider than the network": {
			network: "fd00:10:200::/48", first: "fd00:10:200::10", last: "fd00:10:200:1::1",
			code: fabric.CodeDHCPv6PoolOffLink,
		},
		"no range":             {code: fabric.CodeInvalidDHCPRange},
		"a server that is off": {first: "fd00:99::10", last: "fd00:99::20", off: true},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := referenceConfig()
			cfg.Networks[0].SubnetV6 = "fd00:10:200::/64"
			for index := range cfg.Devices[0].Interfaces {
				if iface := &cfg.Devices[0].Interfaces[index]; iface.Network == cfg.Networks[0].Name {
					iface.AddressV6 = "fd00:10:200::1/64"
				}
			}
			cfg.Devices[0].DHCPv6Config = &config.DHCPv6Config{
				Enabled: !test.off, Pools: []config.DHCPv6Pool{
					{Network: test.network, RangeStart: test.first, RangeEnd: test.last},
				},
			}
			report := fabric.Compile(cfg, accessBinding())
			if test.code != "" {
				assertDiagnostic(t, report, test.code)
			} else if !report.Safe {
				t.Errorf("refused: %+v", report.Diagnostics)
			}
		})
	}
}
