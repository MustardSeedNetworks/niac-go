package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/niac-go/internal/api"
	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

func TestStatusSaysThatAnEarlierReleaseIsPutBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NIAC_LIBRARY_ROOT", filepath.Join(home, "library"))
	dataDir := adminDataDir()
	if !strings.HasPrefix(dataDir, home) {
		t.Skipf("the data directory is %s, not the test's", dataDir) // the Windows service has one
	}
	reason := errors.New("no NIAC daemon is answering")
	if got := orPuttingBack(reason); !errors.Is(got, reason) {
		t.Errorf("without an update: %v", got)
	}
	if err := update.SaveStatus(dataDir, update.Status{
		At: time.Now(), Outcome: update.OutcomeUnsettled, From: "0.164.0", To: "0.163.0",
	}); err != nil {
		t.Fatal(err)
	}
	if got := orPuttingBack(reason).Error(); !strings.HasPrefix(got, "NIAC 0.163.0 is being put back.") {
		t.Errorf("while 0.163.0 is put back: %s", got)
	}

	const waits = "The update was cut short. It goes on by itself within 5 minutes."
	if err := update.SaveStatus(dataDir, update.Status{
		At: time.Now(), Outcome: update.OutcomeUnsettled, From: "0.164.0", To: "0.163.0", Error: waits,
	}); err != nil {
		t.Fatal(err)
	}
	if got := orPuttingBack(reason).Error(); got != waits {
		t.Errorf("while the package manager is busy: %s", got)
	}
}

func TestOutputErrorNotRunning(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputError panicked: %v", r)
		}
	}()

	err := errors.New("socket not found: /tmp/niac.sock")
	outputError(err, exitCodeNotRunning, nil, false)
}

func TestOutputErrorNotRunningJSON(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputError panicked: %v", r)
		}
	}()

	err := errors.New("socket not found: /tmp/niac.sock")
	outputError(err, exitCodeNotRunning, nil, true)
}

func TestOutputErrorGeneric(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputError panicked: %v", r)
		}
	}()

	err := errors.New("unknown error")
	outputError(err, exitCodeError, nil, false)
}

func TestOutputErrorGenericJSON(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputError panicked: %v", r)
		}
	}()

	err := errors.New("unknown error")
	outputError(err, exitCodeError, nil, true)
}

func TestOutputSuccessText(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputSuccess panicked: %v", r)
		}
	}()

	status := &cliclient.Runtime{
		Running:     true,
		Interface:   "en0",
		ConfigName:  "/path/config.yaml",
		DeviceCount: 5,
		Uptime:      3661,
		PacketsRX:   10000,
		PacketsTX:   20000,
	}
	outputSuccess(statusResult{status: status}, false)
}

func TestOutputSuccessJSON(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputSuccess panicked: %v", r)
		}
	}()

	status := &cliclient.Runtime{
		Running:     true,
		Interface:   "en0",
		ConfigName:  "/path/config.yaml",
		DeviceCount: 5,
		Uptime:      3661,
		PacketsRX:   10000,
		PacketsTX:   20000,
	}
	outputSuccess(statusResult{status: status}, true)
}

func TestPrintHumanStatus(t *testing.T) {
	tests := []struct {
		name   string
		status *cliclient.Runtime
	}{
		{
			name: "running",
			status: &cliclient.Runtime{
				Running:     true,
				Interface:   "en0",
				ConfigName:  "config.yaml",
				DeviceCount: 3,
				Uptime:      100,
				PacketsRX:   5000,
				PacketsTX:   3000,
			},
		},
		{
			name: "stopped",
			status: &cliclient.Runtime{
				Running: false,
			},
		},
		{
			name: "with errors",
			status: &cliclient.Runtime{
				Running:     true,
				Interface:   "eth0",
				DeviceCount: 10,
				Uptime:      86400,
				PacketsRX:   1000000,
				PacketsTX:   500000,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("printHumanStatus panicked: %v", r)
				}
			}()
			printHumanStatus(tt.status)
		})
	}
}

func TestOutputStatusJSON(t *testing.T) {
	data := map[string]any{
		"running":   true,
		"interface": "en0",
		"devices":   5,
	}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputStatusJSON panicked: %v", r)
		}
	}()
	outputStatusJSON(data)
}

// A scenario that lost something still runs, so the status has to say it.
func TestStatusNamesADegradedScenario(t *testing.T) {
	result := statusResult{status: &cliclient.Runtime{Running: true}, sessions: []cliclient.Session{
		{SessionID: "ward", Running: true, DegradedReason: "ap-1 is off the air"}, {SessionID: "lab", Running: true},
	}}
	for _, jsonOutput := range []bool{false, true} {
		out := captureStdout(t, func() { outputResult(result, jsonOutput) })
		if !strings.Contains(out, "ap-1 is off the air") || !strings.Contains(out, "ward") ||
			strings.Contains(out, "lab") {
			t.Errorf("JSON %v:\n%s", jsonOutput, out)
		}
	}
	result.sessions = nil
	if out := captureStdout(t, func() { outputResult(result, true) }); strings.Contains(out, "degraded") {
		t.Errorf("a healthy scenario:\n%s", out)
	}
}

// A script that starts a simulation when none runs must not do so while the
// saved ones are still starting after a restart.
func TestStatusSaysThatSavedSimulationsAreStarting(t *testing.T) {
	const message = "2 saved simulations are starting again after a restart of NIAC."
	var running atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/runtime" {
			fmt.Fprintf(w, `{"running":%t}`, running.Load())
			return
		}
		fmt.Fprintf(w, `{"recovery":{"state":%q,"message":%q}}`, api.RecoveryStarting, message)
	}))
	defer server.Close()

	for _, up := range []bool{false, true} {
		running.Store(up)
		result := checkStatus(t.Context(), &statusOptions{api: server.URL})
		if result.exitCode != exitCodeSuccess {
			t.Fatalf("running %v: exit code %d, error %v", up, result.exitCode, result.err)
		}
		text := captureStdout(t, func() { outputResult(result, false) })
		if !strings.Contains(text, message) || strings.Contains(text, "STARTING") == up {
			t.Errorf("running %v:\n%s", up, text)
		}
		var fields map[string]any
		out := captureStdout(t, func() { outputResult(result, true) })
		if err := json.Unmarshal([]byte(out), &fields); err != nil {
			t.Fatal(err)
		}
		if fields["running"] != up || fields["starting"] != true {
			t.Errorf("JSON = %v, want running %v and starting", fields, up)
		}
	}
}
