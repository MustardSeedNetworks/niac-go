package fabric

import (
	"fmt"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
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
			c.add(CodeInvalidDHCPRange, dhcpv6PoolField(device, index), err.Error())
			continue
		}
		served := false
		for _, iface := range interfaces {
			prefix := c.networks[iface.Network].PrefixV6
			served = served || iface.AddressV6.IsValid() && prefix.Contains(first) && prefix.Contains(last)
		}
		if !served {
			c.add(CodeDHCPv6PoolOffLink, dhcpv6PoolField(device, index),
				"DHCPv6 pool must be inside the IPv6 prefix of a network this server has an address_v6 in")
		}
	}
}

func dhcpv6PoolField(device *config.Device, index int) string {
	return fmt.Sprintf("devices[%s].dhcpv6.pools[%d]", device.Name, index)
}
