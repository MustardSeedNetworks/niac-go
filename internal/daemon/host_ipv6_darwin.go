package daemon

import (
	"context"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

// hostAcceptsRouterAdvertisements reads iface's extended flags: macOS sets
// ACCEPT_RTADV on an interface whose network service configures IPv6
// automatically, and clears it for Link-local only and Off.
func hostAcceptsRouterAdvertisements(ctx context.Context, iface string) (bool, error) {
	out, err := exec.CommandContext(ctx, "/sbin/ifconfig", "-v", iface).Output()
	if err != nil {
		return false, err
	}
	return darwinAcceptsRouterAdvertisements(string(out)), nil
}

func darwinAcceptsRouterAdvertisements(ifconfig string) bool {
	for line := range strings.SplitSeq(ifconfig, "\n") {
		if flags, ok := strings.CutPrefix(strings.TrimSpace(line), "eflags="); ok {
			return strings.Contains(flags, "ACCEPT_RTADV")
		}
	}
	return false
}

func ipv6AutoconfOffHint(iface string) string {
	return fmt.Sprintf("In System Settings > Network, open the service that uses %s, choose Details > TCP/IP, "+
		"and set Configure IPv6 to Link-local only.", iface)
}

func ipv6AddressRemoveHint(iface string, taken []netip.Addr) string {
	commands := make([]string, len(taken))
	for index, addr := range taken {
		commands[index] = fmt.Sprintf("sudo ifconfig %s inet6 %s delete", iface, addr)
	}
	return "That drops the address it took; if it stays, run: " + strings.Join(commands, "; ") + "."
}
