package daemon

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

const (
	// ipv6ConfDir holds the per-interface IPv6 sysctls.
	ipv6ConfDir = "/proc/sys/net/ipv6/conf"
	// The accept_ra values that take advertisements: 1 unless the interface
	// forwards, 2 always.
	acceptRAUnlessForwarding = 1
	acceptRAAlways           = 2
)

// hostAcceptsRouterAdvertisements reads the kernel's IPv6 settings for iface:
// it configures an address from an advertisement when IPv6 is on, autoconf is
// on, and accept_ra is 2, or 1 with forwarding off.
func hostAcceptsRouterAdvertisements(_ context.Context, iface string) (bool, error) {
	root, err := os.OpenRoot(ipv6ConfDir)
	if err != nil {
		return false, err
	}
	defer root.Close()
	read := func(name string) (int, error) {
		data, readErr := root.ReadFile(iface + "/" + name)
		if readErr != nil {
			return 0, readErr
		}
		return strconv.Atoi(strings.TrimSpace(string(data)))
	}
	values := map[string]int{}
	for _, name := range []string{"disable_ipv6", "autoconf", "accept_ra", "forwarding"} {
		value, readErr := read(name)
		if readErr != nil {
			return false, readErr
		}
		values[name] = value
	}
	return linuxAcceptsRouterAdvertisements(values), nil
}

func linuxAcceptsRouterAdvertisements(values map[string]int) bool {
	if values["disable_ipv6"] != 0 || values["autoconf"] == 0 {
		return false
	}
	switch values["accept_ra"] {
	case acceptRAAlways:
		return true
	case acceptRAUnlessForwarding:
		return values["forwarding"] == 0
	default:
		return false
	}
}

func ipv6AutoconfOffHint(iface string) string {
	return fmt.Sprintf("Stop %[1]s taking addresses from advertisements: "+
		"sudo sysctl -w net.ipv6.conf.%[1]s.accept_ra=0 "+
		"(add net.ipv6.conf.%[1]s.accept_ra = 0 to a file in /etc/sysctl.d to keep it after a reboot).", iface)
}

func ipv6AddressRemoveHint(iface string, taken []netip.Addr) string {
	commands := make([]string, len(taken))
	for index, addr := range taken {
		commands[index] = fmt.Sprintf("sudo ip -6 addr del %s dev %s", addr, iface)
	}
	return "Then remove the address it already took: " + strings.Join(commands, "; ") + "."
}
