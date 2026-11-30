package daemon

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

func TestHostInterfaceRefusalNamesTheAlternatives(t *testing.T) {
	err := hostInterfaceRefusal("feth-missing-niac0", false)
	var refusal *api.OperatorError
	if !errors.As(err, &refusal) {
		t.Fatalf("hostInterfaceRefusal() = %v, want an operator refusal", err)
	}
	if refusal.Code != api.CodeInterfaceNotFound || refusal.Status != http.StatusUnprocessableEntity {
		t.Fatalf("refusal = %d %s, want 422 %s", refusal.Status, refusal.Code, api.CodeInterfaceNotFound)
	}
	if !strings.Contains(refusal.Message, "feth-missing-niac0 does not exist") {
		t.Errorf("message = %q, want it to name the interface", refusal.Message)
	}
	if name := availableInterface(t); !strings.Contains(refusal.Hint, name) {
		t.Errorf("hint = %q, want it to list %s", refusal.Hint, name)
	}
	if hostInterfaceRefusal("feth-missing-niac0", true) != nil {
		t.Error("a dry run has no host interface to check")
	}
}

func TestCaptureOpenRefusal(t *testing.T) {
	tests := []struct {
		pcapErr  string
		wantCode string
	}{
		{
			"en0: You don't have permission to capture on that device ((cannot open BPF device) /dev/bpf0: Permission denied)",
			api.CodePermissionDenied,
		},
		{"eth0: socket: Operation not permitted", api.CodePermissionDenied},
		{"feth0: No such device exists (BIOCSETIF failed: Device not configured)", api.CodeInterfaceNotFound},
		{"eth1: SIOCGIFHWADDR: No such device", api.CodeInterfaceNotFound},
		{"eth0: That device is not up / Network is down", api.CodeInterfaceDown},
		{"pcap_activate: some failure the daemon cannot explain", ""},
	}
	for _, tt := range tests {
		t.Run(tt.pcapErr, func(t *testing.T) {
			err := captureOpenRefusal("eth0", errors.New(tt.pcapErr))
			var refusal *api.OperatorError
			isRefusal := errors.As(err, &refusal)
			if tt.wantCode == "" {
				if isRefusal {
					t.Fatalf("unclassified pcap error became refusal %s", refusal.Code)
				}
				return
			}
			if !isRefusal || refusal.Code != tt.wantCode || refusal.Hint == "" {
				t.Fatalf("captureOpenRefusal() = %v, want %s with a hint", err, tt.wantCode)
			}
			if !strings.Contains(refusal.Error(), tt.pcapErr) {
				t.Errorf("the cause was dropped: %v", refusal)
			}
		})
	}
}

func TestSessionConflictNamesTheHolder(t *testing.T) {
	registry := newSessionRegistry()
	registry.replace("clinic", &Simulation{Binding: fabric.Binding{Interface: "eth0", Mode: fabric.ModeDirect}})

	err := registry.validateReplacement("hospital", fabric.Binding{Interface: "eth0", Mode: fabric.ModeDirect})
	var refusal *api.OperatorError
	if !errors.As(err, &refusal) || !errors.Is(err, api.ErrSimulationSessionConflict) {
		t.Fatalf("validateReplacement() = %v, want a session conflict refusal", err)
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

	err := scrubConfigSecrets(&api.OperatorError{Code: api.CodeConfigInvalid, Cause: cause}, cfg)

	if strings.Contains(err.Error(), community) || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("scrubbed text still quotes a secret: %q", err.Error())
	}
	var refusal *api.OperatorError
	if !errors.As(err, &refusal) || !errors.Is(err, cause) {
		t.Fatal("scrubbing must keep the error chain intact")
	}
}
