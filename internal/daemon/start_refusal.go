package daemon

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strings"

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
// still comes back.
func hostInterfaceRefusal(name string, dryRun, requireLink bool) error {
	if dryRun {
		return nil
	}
	devices, err := capture.GetAllInterfaces()
	if err != nil {
		return fmt.Errorf("list host interfaces: %w", err)
	}
	names := make([]string, 0, len(devices))
	for _, device := range devices {
		names = append(names, device.Name)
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

func interfaceNotFound(name string, available []string, cause error) *api.OperatorError {
	slices.Sort(available)
	hint := "This host has no network interfaces NIAC can capture on."
	if len(available) > 0 {
		hint = "Pick one of this host's interfaces: " + strings.Join(available, ", ") +
			". If " + name + " is a virtual interface, create it first, then start again."
	}
	return &api.OperatorError{
		Status:  http.StatusUnprocessableEntity,
		Code:    api.CodeInterfaceNotFound,
		Message: fmt.Sprintf("Interface %s does not exist on this host.", name),
		Hint:    hint,
		Details: []api.ErrorDetail{{Field: "interface", Issue: "does not exist", Value: name}},
		Cause:   cause,
	}
}

func interfaceDown(name, state string, cause error) *api.OperatorError {
	return &api.OperatorError{
		Status:  http.StatusConflict,
		Code:    api.CodeInterfaceDown,
		Message: fmt.Sprintf("Interface %s %s, so nothing could reach the simulated devices.", name, state),
		Hint:    "Bring the interface up and connect it, then start again: " + linkUpCommand(name) + ".",
		Details: []api.ErrorDetail{{Field: "interface", Issue: state, Value: name}},
		Cause:   cause,
	}
}

func linkUpCommand(name string) string {
	switch runtime.GOOS {
	case "darwin":
		return "sudo ifconfig " + name + " up"
	case "windows":
		return "enable the adapter in Network Connections"
	default:
		return "sudo ip link set " + name + " up"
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
		return &api.OperatorError{
			Status: http.StatusConflict,
			Code:   api.CodePermissionDenied,
			Message: fmt.Sprintf("The daemon is not allowed to capture on %s "+
				"(the operating system refused packet capture access).", iface),
			Hint:    captureAccessHint(),
			Details: []api.ErrorDetail{{Field: "interface", Issue: "capture access denied", Value: iface}},
			Cause:   err,
		}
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
			"rights: sudo setcap cap_net_raw,cap_net_admin=eip $(command -v niac)."
	}
}

// sessionConflict names the running scenario that holds what this one asked for.
func sessionConflict(holder string, what string) *api.OperatorError {
	return &api.OperatorError{
		Status:  http.StatusConflict,
		Code:    api.CodeSessionConflict,
		Message: fmt.Sprintf("%s is already used by running scenario %q.", what, holder),
		Hint:    stopSessionHint(holder) + ", or pick another interface or VLAN.",
		Cause:   api.ErrSimulationSessionConflict,
	}
}

// sessionAlreadyRunning refuses a start under the ID of a running scenario.
// Replacing it in place would tear down a session the operator may not have
// meant to touch.
func sessionAlreadyRunning(id string) *api.OperatorError {
	return &api.OperatorError{
		Status:  http.StatusConflict,
		Code:    api.CodeSessionConflict,
		Message: fmt.Sprintf("Scenario %q is already running.", id),
		Hint:    stopSessionHint(id) + ", or start this one under another scenario ID.",
		Details: []api.ErrorDetail{{Field: "sessionId", Issue: "already running", Value: id}},
		Cause:   api.ErrSimulationSessionConflict,
	}
}

func stopSessionHint(holder string) string {
	return fmt.Sprintf("Stop %q first (Stop on the Simulation page, or niac simulation stop %s)", holder, holder)
}

// hostInterfaceDiagnostic is the preflight form of a host-interface refusal,
// so preflight and start report the same reason and next step.
func hostInterfaceDiagnostic(refusal *api.OperatorError) fabric.Diagnostic {
	return fabric.Diagnostic{
		Code:    fabric.CodeHostInterfaceUnavailable,
		Field:   "interface",
		Message: refusal.Message,
		Hint:    refusal.Hint,
	}
}

// spokenCredential catches a credential named in prose ("password hunter2"),
// which support.ScrubText's key=value form does not. It backs up the
// value-based scrub, which removes the configuration's actual secrets.
var spokenCredential = regexp.MustCompile(
	`(?i)\b(token|community|password|passphrase|secret|api[_-]?key)(\s+)[^\s,;:]+`)

// scrubConfigSecrets wraps err so its text carries none of cfg's credentials
// and the API may log it. With no configuration only the credential patterns
// apply, which is enough for a failure that never read one. An error already
// scrubbed (against its configuration) is returned as it is.
func scrubConfigSecrets(err error, cfg *config.Config) error {
	if err == nil {
		return nil
	}
	if _, scrubbed := errors.AsType[*api.ScrubbedError](err); scrubbed {
		return err
	}
	text := support.ScrubText(err.Error(), support.Secrets(cfg))
	return api.NewScrubbedError(err, spokenCredential.ReplaceAllString(text, "$1$2"+support.Placeholder))
}
