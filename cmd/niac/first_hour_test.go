package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

// TestStatusAfterAnErrorSaysOnlyTheError covers #3371: a daemon that refused
// the question was followed by "simulation is not running", which status could
// not know.
func TestStatusAfterAnErrorSaysOnlyTheError(t *testing.T) {
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer daemon.Close()

	err := runStatus(t.Context(), &statusOptions{api: daemon.URL})
	if exitCodeForError(err) != exitCodeError {
		t.Errorf("exit code = %d, want %d", exitCodeForError(err), exitCodeError)
	}
	if errors.Is(err, errReported) || strings.Contains(err.Error(), "not running") {
		t.Errorf("error = %q, want the daemon's refusal alone", err)
	}
}

func TestStatusWithoutADaemonIsReportedOnce(t *testing.T) {
	daemon := httptest.NewServer(http.NotFoundHandler())
	daemon.Close()

	err := runStatus(t.Context(), &statusOptions{api: daemon.URL})
	if exitCodeForError(err) != exitCodeNotRunning || !errors.Is(err, errReported) {
		t.Errorf("runStatus() = %v with exit code %d, want it already reported with %d",
			err, exitCodeForError(err), exitCodeNotRunning)
	}
}

func TestDefaultInterface(t *testing.T) {
	policy := func(iface string) cliclient.AttachmentPolicy {
		return cliclient.AttachmentPolicy{Interface: iface, Mode: "direct"}
	}
	tests := []struct {
		name, given string
		approved    []cliclient.AttachmentPolicy
		want, err   string
	}{
		{"given", "en3", []cliclient.AttachmentPolicy{policy("en10")}, "en3", ""},
		{"only one", "", []cliclient.AttachmentPolicy{policy("en10")}, "en10", ""},
		{"one with two bindings", "", []cliclient.AttachmentPolicy{policy("en10"), policy("en10")}, "en10", ""},
		{"none", "", nil, "", "approves no interface"},
		{"several", "", []cliclient.AttachmentPolicy{policy("en10"), policy("en11")}, "", "en10, en11"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := &simulationCLIOptions{iface: tt.given}
			err := defaultInterface(options, tt.approved)
			if options.iface != tt.want {
				t.Errorf("interface = %q, want %q", options.iface, tt.want)
			}
			if (err == nil) != (tt.err == "") || (err != nil && !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("error = %v, want %q", err, tt.err)
			}
		})
	}
}

func TestScenarioArgument(t *testing.T) {
	options := new(simulationCLIOptions)
	if err := nameScenario(options, []string{"hospital"}); err != nil || options.scenario != "hospital" {
		t.Errorf("scenario = %q, %v", options.scenario, err)
	}
	if err := nameScenario(options, []string{"clinic"}); exitCodeForError(err) != exitUsage {
		t.Errorf("naming the scenario twice = %v, want a usage error", err)
	}

	root := &cobra.Command{Use: "niac"}
	addSimulationCommand(root, new(serviceOptions))
	start := findSubcommand(findSubcommand(root, "simulation"), "start")
	if err := start.ValidateRequiredFlags(); err != nil {
		t.Errorf("start demands a flag it has a default for: %v", err)
	}
}
