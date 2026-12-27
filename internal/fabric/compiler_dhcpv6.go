package fabric

import (
	"fmt"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// checkDHCPv6 refuses a pool that no client could be given: a DHCPv6 server
// answers on the networks it has an IPv6 address in.
func (c *scenarioCompiler) checkDHCPv6(device *config.Device, interfaces map[string]Interface) {
	if device.DHCPv6Config == nil || !device.DHCPv6Config.Enabled {
		return
	}
	for index, pool := range device.DHCPv6Config.Pools {
		first, last, err := pool.Range()
		if err != nil {
			c.addProblem(CodeInvalidDHCPRange, dhcpv6PoolField(device, index), err)
			continue
		}
		served := false
		for _, iface := range interfaces {
			prefix := c.networks[iface.Network].PrefixV6
			served = served || iface.AddressV6.IsValid() && prefix.Contains(first) && prefix.Contains(last)
		}
		if !served {
			c.add(CodeDHCPv6PoolOffLink, dhcpv6PoolField(device, index),
				i18n.FoundDHCPv6PoolOffLink, nil)
		}
	}
}

func dhcpv6PoolField(device *config.Device, index int) string {
	return fmt.Sprintf("devices[%s].dhcpv6.pools[%d]", device.Name, index)
}
