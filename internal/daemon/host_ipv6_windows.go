package daemon

import (
	"context"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

// hostAcceptsRouterAdvertisements reads iface's Router Discovery setting. An
// interface with IPv6 unbound has no IPv6 entry, and netsh fails for it.
func hostAcceptsRouterAdvertisements(ctx context.Context, iface string) (bool, error) {
	out, err := exec.CommandContext(ctx, "netsh", "interface", "ipv6", "show", "interface", iface).Output()
	if err != nil {
		return false, err
	}
	return windowsAcceptsRouterAdvertisements(string(out)), nil
}

func windowsAcceptsRouterAdvertisements(netsh string) bool {
	for line := range strings.SplitSeq(netsh, "\n") {
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.TrimSpace(name) == "Router Discovery" {
			return strings.TrimSpace(value) != "disabled"
		}
	}
	return false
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
