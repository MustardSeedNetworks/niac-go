package daemon

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// routerDiscoveryDisabled is RouterDiscoveryDisabled of NL_ROUTER_DISCOVERY_BEHAVIOR.
// The other settings are "enabled" and "controlled by DHCP".
const routerDiscoveryDisabled = 0

// hostAcceptsRouterAdvertisements reads iface's Router Discovery setting. An
// interface with IPv6 unbound has no IPv6 entry, and Windows answers with an error.
func hostAcceptsRouterAdvertisements(_ context.Context, iface string) (bool, error) {
	found, err := net.InterfaceByName(iface)
	if err != nil {
		return false, err
	}
	row := windows.MibIpInterfaceRow{Family: windows.AF_INET6, InterfaceIndex: safeconv.Uint32(found.Index)}
	if err = windows.GetIpInterfaceEntry(&row); err != nil {
		return false, err
	}
	return row.RouterDiscoveryBehavior != routerDiscoveryDisabled, nil
}

func ipv6AutoconfOffHint(iface string) string {
	return fmt.Sprintf("Stop %[1]s taking addresses from advertisements, from an administrator prompt: "+
		`netsh interface ipv6 set interface "%[1]s" routerdiscovery=disabled.`, iface)
}

func ipv6AddressRemoveHint(iface string, taken []netip.Addr) string {
	commands := make([]string, len(taken))
	for index, addr := range taken {
		commands[index] = fmt.Sprintf(`netsh interface ipv6 delete address "%s" %s`, iface, addr)
	}
	return "Then remove the address it already took: " + strings.Join(commands, "; ") + "."
}
