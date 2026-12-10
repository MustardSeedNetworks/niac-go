package daemon

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
)

const (
	// hostAddressRecheck spaces the reads of the bound NIC's addresses: the
	// status endpoint is polled every few seconds and reads them under d.mu.
	hostAddressRecheck = 5 * time.Second
	// hostProbeTimeout bounds the platform command that reads whether the
	// NIC accepts router advertisements.
	hostProbeTimeout = 2 * time.Second
)

// Pack routers advertise the attachment network's IPv6 prefix with the
// autonomous flag and a router lifetime, and a host NIC that accepts router
// advertisements configures an address in it and a default route through the
// simulated router. The kernel then answers for that address alongside the
// simulation, and the host's own IPv6 traffic can leave through it. A
// multicast advertisement cannot be withheld from one listener on the link, so
// NIAC warns before the start and again when the address appears (#3372).

// attachmentPrefixV6 is the IPv6 prefix the scenario's routers advertise to
// the host's link, when the frames on that link are untagged. A trunk binding
// tags them with the access VLAN, which the host's untagged stack ignores.
func attachmentPrefixV6(topology *fabric.Topology) (netip.Prefix, bool) {
	if topology == nil || topology.Binding.WireTagged {
		return netip.Prefix{}, false
	}
	for _, network := range topology.Networks {
		if network.Name == topology.Binding.Network && network.PrefixV6.IsValid() {
			return network.PrefixV6, true
		}
	}
	return netip.Prefix{}, false
}

// hostIPv6AutoconfRisk is the preflight warning for a binding whose host NIC
// will take an address from the scenario's advertisements. A NIC that cannot
// be read (an E2E dry run, a missing interface) warns of nothing: preflight
// reports a missing interface on its own.
func hostIPv6AutoconfRisk(topology *fabric.Topology) *fabric.Diagnostic {
	prefix, ok := attachmentPrefixV6(topology)
	if !ok {
		return nil
	}
	iface := topology.Binding.Interface
	ctx, cancel := context.WithTimeout(context.Background(), hostProbeTimeout)
	defer cancel()
	accepts, err := hostAcceptsRouterAdvertisements(ctx, iface)
	if err != nil || !accepts {
		return nil
	}
	return &fabric.Diagnostic{
		Code:  fabric.CodeHostIPv6Autoconf,
		Field: "interface",
		Message: fmt.Sprintf("%s accepts IPv6 router advertisements, and this scenario's routers advertise %s "+
			"on it. The host will give %s an address in %s and a default route through the simulation: "+
			"the host then answers for that address alongside the simulated devices.",
			iface, prefix, iface, prefix),
		Hint: ipv6AutoconfOffHint(iface),
	}
}

// simulatedHostAddresses is every address the NIC holds inside prefix.
func simulatedHostAddresses(addrs []net.Addr, prefix netip.Prefix) []netip.Addr {
	var taken []netip.Addr
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(ipNet.IP)
		if ok && prefix.Contains(ip.Unmap()) {
			taken = append(taken, ip.Unmap())
		}
	}
	return taken
}

// hostAddressWatch reports, for one running session, when the bound NIC holds
// an address in the attachment network's IPv6 prefix. It reads the NIC at
// most once per hostAddressRecheck and logs once when the address appears and
// once when it is gone.
type hostAddressWatch struct {
	mu        sync.Mutex
	checkedAt time.Time
	warning   *fabric.Diagnostic
}

func (w *hostAddressWatch) check(topology *fabric.Topology, now time.Time) *fabric.Diagnostic {
	prefix, ok := attachmentPrefixV6(topology)
	if !ok {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.checkedAt.IsZero() && now.Sub(w.checkedAt) < hostAddressRecheck {
		return w.warning
	}
	w.checkedAt = now
	iface := topology.Binding.Interface
	nic, err := net.InterfaceByName(iface)
	if err != nil {
		return w.warning
	}
	addrs, err := nic.Addrs()
	if err != nil {
		return w.warning
	}
	taken := simulatedHostAddresses(addrs, prefix)
	switch {
	case len(taken) > 0 && w.warning == nil:
		w.warning = hostAddressTakenDiagnostic(iface, prefix, taken)
		logging.Warningf("%s %s", w.warning.Message, w.warning.Hint)
	case len(taken) == 0 && w.warning != nil:
		w.warning = nil
		logging.Infof("%s no longer holds an address in the simulated prefix %s", iface, prefix)
	}
	return w.warning
}

func hostAddressTakenDiagnostic(iface string, prefix netip.Prefix, taken []netip.Addr) *fabric.Diagnostic {
	addresses := make([]string, len(taken))
	for index, addr := range taken {
		addresses[index] = addr.String()
	}
	return &fabric.Diagnostic{
		Code:  fabric.CodeHostIPv6Autoconf,
		Field: "interface",
		Message: fmt.Sprintf("The host's own interface %s took the simulated address %s from this scenario's "+
			"router advertisements (%s). The host answers for it alongside the simulated devices, and its own "+
			"IPv6 traffic can be routed into the simulation.",
			iface, strings.Join(addresses, ", "), prefix),
		Hint: ipv6AutoconfOffHint(iface) + " " + ipv6AddressRemoveHint(iface, taken),
	}
}
