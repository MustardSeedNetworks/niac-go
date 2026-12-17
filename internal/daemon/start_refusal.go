package daemon

import (
	"errors"
	"fmt"
	"net"
	"runtime"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/redact"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
	"github.com/MustardSeedNetworks/niac-go/internal/support"
)

// The daemon is the only place that knows why a start failed in the
// operator's terms: which interface is missing and which ones exist, which
// scenario holds a binding. These build the refusals the API answers with.

// hostInterfaceRefusal reports why name cannot carry a simulation on this
// host, or nil when it can. A dry run has no host interface to check.
// requireLink also refuses an interface that is up with no link; recovery at
// daemon start passes false, so a session whose cable is plugged in later
// still comes back. listInterfaces is hostInterfaceNames outside tests.
func hostInterfaceRefusal(listInterfaces func() ([]string, error), name string, dryRun, requireLink bool) error {
	if dryRun {
		return nil
	}
	names, err := listInterfaces()
	if err != nil {
		return hostInterfaceListRefusal(err)
	}
	if !slices.Contains(names, name) {
		return interfaceNotFound(name, names, nil)
	}
	// Windows capture names (\Device\NPF_{GUID}) are not the names net
	// knows, so an interface net cannot find there has no state to judge.
	if iface, lookupErr := net.InterfaceByName(name); lookupErr == nil {
		switch {
		case iface.Flags&net.FlagUp == 0:
			return interfaceDown(name, "is down", nil)
		case requireLink && iface.Flags&net.FlagRunning == 0:
			return interfaceDown(name, "has no link (no cable, or no peer at the other end)", nil)
		}
	}
	return nil
}

// hostInterfaceListRefusal is why the host's capture interfaces could not be
// listed: a refusal naming Npcap when it is missing, which preflight shows as
// a diagnostic, and the plain error otherwise.
func hostInterfaceListRefusal(err error) error {
	if errors.Is(err, capture.ErrCaptureLibraryMissing) {
		return api.HostInterfaceListFailure(err).WithField("interface")
	}
	return fmt.Errorf("list host interfaces: %w", err)
}

func interfaceNotFound(name string, available []string, cause error) *apierr.Error {
	slices.Sort(available)
	hint := "This host has no network interfaces NIAC can capture on."
	if len(available) > 0 {
		hint = "Pick one of this host's interfaces: " + strings.Join(available, ", ") +
			". If " + name + " is a virtual interface, create it first, then start again."
	}
	return apierr.Wrap(cause, apierr.InterfaceNotFound,
		fmt.Sprintf("Interface %s does not exist on this host.", name), hint).WithField("interface")
}

func interfaceDown(name, state string, cause error) *apierr.Error {
	return apierr.Wrap(cause, apierr.InterfaceDown,
		fmt.Sprintf("Interface %s %s, so nothing could reach the simulated devices.", name, state),
		"Bring the interface up and connect it, then start again: "+linkUpCommand(name)+".").WithField("interface")
}

func linkUpCommand(name string) string {
	switch runtime.GOOS {
	case "darwin":
		return "`sudo ifconfig " + name + " up`"
	case "windows":
		return "enable the adapter in Network Connections"
	default:
		return "`sudo ip link set " + name + " up`"
	}
}

// captureOpenRefusal classifies a failure to open capture on iface. libpcap
// reports these only as text, so the text is what is matched; anything else
// stays the daemon's own fault.
func captureOpenRefusal(iface string, err error) error {
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "permission denied"),
		strings.Contains(text, "operation not permitted"),
		strings.Contains(text, "don't have permission"):
		return apierr.Wrap(err, apierr.PermissionDenied,
			fmt.Sprintf("The daemon is not allowed to capture on %s "+
				"(the operating system refused packet capture access).", iface),
			captureAccessHint()).WithField("interface")
	case strings.Contains(text, "no such device"),
		strings.Contains(text, "doesn't exist"),
		strings.Contains(text, "no such device exists"):
		return interfaceNotFound(iface, nil, err)
	case strings.Contains(text, "network is down"):
		return interfaceDown(iface, "is down", err)
	}
	return fmt.Errorf("create capture engine: %w", err)
}

func captureAccessHint() string {
	switch runtime.GOOS {
	case "darwin":
		return "Run the daemon as root (the installed launchd service does), or give its account " +
			"read/write access to /dev/bpf*."
	case "windows":
		return "Install Npcap and run the daemon as the NiACSimulator service (LocalSystem)."
	default:
		return "Run the daemon as root (the installed systemd service does), or grant the binary capture " +
			"rights: `sudo setcap cap_net_raw,cap_net_admin=eip $(command -v niac)`."
	}
}

// sessionConflict names the running scenario that holds what this one asked for.
func sessionConflict(holder string, what string) *apierr.Error {
	return apierr.Wrap(api.ErrSimulationSessionConflict, apierr.SessionConflict,
		fmt.Sprintf("%s is already used by running scenario %q.", what, holder),
		stopSessionHint(holder)+", or pick another interface or VLAN.")
}

// sessionAlreadyRunning refuses a start under the ID of a running scenario.
// Replacing it in place would tear down a session the operator may not have
// meant to touch.
func sessionAlreadyRunning(id string) *apierr.Error {
	return apierr.Wrap(api.ErrSimulationSessionConflict, apierr.SessionConflict,
		fmt.Sprintf("Scenario %q is already running.", id),
		stopSessionHint(id)+", or start this one under another scenario ID.").WithField("sessionId")
}

func stopSessionHint(holder string) string {
	return fmt.Sprintf("Stop %q first (Stop on the Simulation page, or `niac simulation stop %s`)", holder, holder)
}

// hostInterfaceDiagnostic is the preflight form of a host-interface refusal,
// so preflight and start report the same reason and next step.
func hostInterfaceDiagnostic(refusal *apierr.Error) fabric.Diagnostic {
	return fabric.Diagnostic{
		Code:    fabric.CodeHostInterfaceUnavailable,
		Field:   "interface",
		Message: refusal.Message,
		Hint:    refusal.Hint,
	}
}

// scrubConfigSecrets makes err safe for the API to log: its text carries none
// of cfg's credentials. With no configuration only the credential patterns
// apply, which is enough for a failure that never read one. A classified
// refusal keeps its code, message and hint and has its cause scrubbed, since
// the API logs the cause and not the refusal's own text. An error already
// scrubbed (against its configuration) is returned as it is.
func scrubConfigSecrets(err error, cfg *config.Config) error {
	if err == nil {
		return nil
	}
	if _, scrubbed := errors.AsType[*api.ScrubbedError](err); scrubbed {
		return err
	}
	if refusal, ok := apierr.As(err); ok {
		return refusal.WithCause(scrubConfigSecrets(refusal.Cause(), cfg))
	}
	return api.NewScrubbedError(err, redact.Cause(redact.Values(err.Error(), support.Secrets(cfg))))
}
