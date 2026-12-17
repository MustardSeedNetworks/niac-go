package daemon

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestHostInterfaceRefusalNamesTheAlternatives(t *testing.T) {
	err := hostInterfaceRefusal(hostInterfaceNames, "feth-missing-niac0", false, true)
	refusal, ok := apierr.As(err)
	if !ok {
		t.Fatalf("hostInterfaceRefusal() = %v, want an operator refusal", err)
	}
	if refusal.Code != apierr.InterfaceNotFound || refusal.Code.HTTPStatus() != http.StatusNotFound {
		t.Fatalf("refusal = %s, want 404 %s", refusal.Code, apierr.InterfaceNotFound)
	}
	if !strings.Contains(refusal.Message, "feth-missing-niac0 does not exist") {
		t.Errorf("message = %q, want it to name the interface", refusal.Message)
	}
	if name := availableInterface(t); !strings.Contains(refusal.Hint, name) {
		t.Errorf("hint = %q, want it to list %s", refusal.Hint, name)
	}
	if hostInterfaceRefusal(hostInterfaceNames, "feth-missing-niac0", true, true) != nil {
		t.Error("a dry run has no host interface to check")
	}
}

func TestCaptureOpenRefusal(t *testing.T) {
	tests := []struct {
		pcapErr  string
		wantCode apierr.Code
	}{
		{
			"en0: You don't have permission to capture on that device ((cannot open BPF device) /dev/bpf0: Permission denied)",
			apierr.PermissionDenied,
		},
		{"eth0: socket: Operation not permitted", apierr.PermissionDenied},
		{"feth0: No such device exists (BIOCSETIF failed: Device not configured)", apierr.InterfaceNotFound},
		{"eth1: SIOCGIFHWADDR: No such device", apierr.InterfaceNotFound},
		{"eth0: That device is not up / Network is down", apierr.InterfaceDown},
		{"pcap_activate: some failure the daemon cannot explain", ""},
	}
	for _, tt := range tests {
		t.Run(tt.pcapErr, func(t *testing.T) {
			err := captureOpenRefusal("eth0", errors.New(tt.pcapErr))
			refusal, isRefusal := apierr.As(err)
			if tt.wantCode == "" {
				if isRefusal {
					t.Fatalf("unclassified pcap error became refusal %s", refusal.Code)
				}
				return
			}
			if !isRefusal || refusal.Code != tt.wantCode || refusal.Hint == "" {
				t.Fatalf("captureOpenRefusal() = %v, want %s with a hint", err, tt.wantCode)
			}
			if refusal.Cause() == nil || refusal.Cause().Error() != tt.pcapErr {
				t.Errorf("the cause was dropped: %v", refusal)
			}
		})
	}
}

func TestSessionConflictNamesTheHolder(t *testing.T) {
	registry := newSessionRegistry()
	registry.add("clinic", &Simulation{Binding: fabric.Binding{Interface: "eth0", Mode: fabric.ModeDirect}})

	err := registry.validateBinding("hospital", fabric.Binding{Interface: "eth0", Mode: fabric.ModeDirect})
	refusal, ok := apierr.As(err)
	if !ok || !errors.Is(err, api.ErrSimulationSessionConflict) {
		t.Fatalf("validateBinding() = %v, want a session conflict refusal", err)
	}
	if !strings.Contains(refusal.Message, `"clinic"`) ||
		!strings.Contains(refusal.Hint, "niac simulation stop clinic") {
		t.Errorf("refusal = %q / %q, want it to name clinic and how to stop it", refusal.Message, refusal.Hint)
	}
}

func TestPreflightReportsTheHostInterfaceFix(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "")
	d := routedPolicyDaemon()
	req := routedRequest(2)
	req.Interface = "feth-missing-niac0"

	report, err := d.PreflightSimulation(req)
	if err != nil {
		t.Fatalf("PreflightSimulation() error = %v", err)
	}
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Hint == "" ||
		!strings.Contains(report.Diagnostics[0].Message, "feth-missing-niac0") {
		t.Fatalf("diagnostics = %#v, want one naming the interface with a hint", report.Diagnostics)
	}
}

// TestScrubConfigSecretsRemovesTheConfigsOwnValues: a community string the
// configuration defines never reaches the log, however the error quotes it.
func TestScrubConfigSecretsRemovesTheConfigsOwnValues(t *testing.T) {
	const community = "Plain-Word-Community"
	cfg := &config.Config{Devices: []config.Device{{SNMPConfig: config.SNMPConfig{Community: community}}}}
	cause := errors.New("device core: walk refused (" + community + ") and password hunter2")

	err := scrubConfigSecrets(apierr.Wrap(cause, apierr.ConfigInvalid, "The configuration is invalid.", "Fix it."), cfg)

	refusal, ok := apierr.As(err)
	if !ok || refusal.Code != apierr.ConfigInvalid || !errors.Is(err, cause) {
		t.Fatal("scrubbing must keep the refusal and the error chain intact")
	}
	// The API logs the refusal's cause, so that is what must be scrubbed.
	logged := refusal.Cause().Error()
	if strings.Contains(logged, community) || strings.Contains(logged, "hunter2") {
		t.Fatalf("scrubbed cause still quotes a secret: %q", logged)
	}
	if _, scrubbed := errors.AsType[*api.ScrubbedError](refusal.Cause()); !scrubbed {
		t.Fatalf("the cause is not marked scrubbed: %T", refusal.Cause())
	}
}

// TestScrubConfigSecretsWithoutAConfig: a failure from before any
// configuration was read (stop, forget, a start refused early) is still
// scrubbed of credential-shaped words, so the API logs its text rather than
// only its type; scrubbing twice keeps the first, config-aware result.
func TestScrubConfigSecretsWithoutAConfig(t *testing.T) {
	cause := errors.New("clear active simulation: write state: token=abc123 refused")

	err := scrubConfigSecrets(cause, nil)

	var scrubbed *api.ScrubbedError
	if !errors.As(err, &scrubbed) || strings.Contains(err.Error(), "abc123") {
		t.Fatalf("scrubConfigSecrets(nil cfg) = %q, want a scrubbed error without the token", err)
	}
	if !strings.Contains(err.Error(), "clear active simulation: write state") {
		t.Errorf("the cause's text was lost: %q", err)
	}
	again := scrubConfigSecrets(err, nil)
	if againScrubbed, ok := errors.AsType[*api.ScrubbedError](again); !ok || againScrubbed != scrubbed {
		t.Error("an already scrubbed error must be returned as it is")
	}
}

// TestNoLinkRefusesAStartButNotARecovery: an interface that is up with no
// link refuses an operator's start, but a saved session on it is still
// restored at daemon start, so it works once the cable is plugged in.
func TestNoLinkRefusesAStartButNotARecovery(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "")
	name := upInterfaceWithoutLink(t)

	if refusal, ok := apierr.As(hostInterfaceRefusal(hostInterfaceNames, name, false, true)); !ok ||
		refusal.Code != apierr.InterfaceDown {
		t.Fatalf("start on %s = %v, want interface_down", name, refusal)
	}
	if err := hostInterfaceRefusal(hostInterfaceNames, name, false, false); err != nil {
		t.Fatalf("recovery on %s = %v, want no refusal", name, err)
	}
}

func upInterfaceWithoutLink(t *testing.T) string {
	t.Helper()
	devices, err := capture.GetAllInterfaces()
	if err != nil {
		t.Skipf("pcap cannot list interfaces: %v", err)
	}
	for _, device := range devices {
		iface, lookupErr := net.InterfaceByName(device.Name)
		if lookupErr == nil && iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagRunning == 0 {
			return device.Name
		}
	}
	t.Skip("this host has no interface that is up without a link")
	return ""
}

// TestHostInterfaceRefusalNamesNpcap guards #3565: a Windows host without
// Npcap must be told to install it, on preflight, start and approval alike,
// not shown a config error or an internal fault.
func TestHostInterfaceRefusalNamesNpcap(t *testing.T) {
	t.Setenv(e2eDryRunEnv, "")
	missing := fmt.Errorf("error finding devices: %w",
		errors.Join(capture.ErrCaptureLibraryMissing, errors.New("couldn't load wpcap.dll")))
	failing := func() ([]string, error) { return nil, missing }
	d := &Daemon{listInterfaces: failing}

	assertNpcapRefusal := func(what string, err error) {
		t.Helper()
		if refusal, ok := apierr.As(err); !ok || refusal.Code != apierr.Precondition {
			t.Errorf("%s = %v, want a %s refusal", what, err, apierr.Precondition)
		}
	}
	refusalErr := hostInterfaceRefusal(failing, "en10", false, true)
	assertNpcapRefusal("hostInterfaceRefusal()", refusalErr)
	approval := api.AttachmentApproval{Interface: "en10", Mode: "direct"}
	_, approveErr := d.ApproveAttachment(approval)
	assertNpcapRefusal("ApproveAttachment()", approveErr)

	refusal, _ := apierr.As(refusalErr)
	if diagnostic := hostInterfaceDiagnostic(refusal); diagnostic.Field != "interface" ||
		!strings.Contains(diagnostic.Message, "Npcap") || !strings.Contains(diagnostic.Hint, "https://npcap.com/") {
		t.Errorf("preflight diagnostic = %+v, want it to name Npcap and where to get it", diagnostic)
	}

	other := func() ([]string, error) { return nil, errors.New("pcap_findalldevs: socket failed") }
	if _, classified := apierr.As(hostInterfaceRefusal(other, "en10", false, true)); classified {
		t.Error("an unclassified listing failure must stay a plain error")
	}
}
