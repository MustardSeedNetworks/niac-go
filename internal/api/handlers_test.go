package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// Helper to create test server.
func createTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg, err := config.LoadYAMLBytes([]byte(`
devices:
  - name: router1
    mac: "00:11:22:33:44:55"
    ips: ["10.0.0.1"]
    type: router
  - name: switch1
    mac: "00:11:22:33:44:66"
    ips: ["10.0.0.2"]
    type: switch
`))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	stack := protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	server := &Server{
		cfg: ServerConfig{
			Stack:      stack,
			Config:     cfg,
			ConfigPath: configPath,
			Interface:  "lo0",
			Version:    "test",
		},
		logger: slog.Default(),
	}

	return server, tmpDir
}

func TestHandleVersion(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	rec := httptest.NewRecorder()

	server.handleVersion(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if _, ok := resp["version"]; !ok {
		t.Error("response missing 'version' field")
	}
}

func TestHandleStats(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil)
	rec := httptest.NewRecorder()

	server.handleStats(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var response struct {
		Stack map[string]uint64 `json:"stack"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if _, ok := response.Stack["udpProxyOverloadDrops"]; !ok {
		t.Fatal("response missing udpProxyOverloadDrops")
	}
	if _, ok := response.Stack["udp_proxy_overload_drops"]; ok {
		t.Fatal("response retained legacy snake_case stats key")
	}
}

func TestHandleDevices(t *testing.T) {
	server, _ := createTestServer(t)

	t.Run("GET devices", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
		rec := httptest.NewRecorder()

		server.handleDevices(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		var devices []map[string]any
		if err := json.NewDecoder(rec.Body).Decode(&devices); err != nil {
			t.Fatalf("decode response: %v", err)
		}

		if len(devices) < 1 {
			t.Error("expected at least 1 device")
		}
	})
}

func TestHandleDevicesSaysWhichWalkRowsAreLeftOut(t *testing.T) {
	walk := filepath.Join(t.TempDir(), "named.walk")
	if err := os.WriteFile(
		walk,
		[]byte(".1.3.6.1.2.1.1.5.0 = STRING: sw\nFOO-MIB::a.1 = INTEGER: 1\n"),
		0o600,
	); err != nil {
		t.Fatalf("write walk: %v", err)
	}
	server, _ := createTestServer(t)
	device := &server.cfg.Config.Devices[0]
	device.SNMPConfig = config.SNMPConfig{Community: "public", WalkFile: walk}
	server.cfg.Stack = protocols.NewStack(nil, server.cfg.Config, logging.NewDebugConfig(0))

	rec := httptest.NewRecorder()
	server.handleDevices(rec, httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil))

	want := `"walkRowsLeftOut":{"rows":1,"line":2,"object":"FOO-MIB::a.1"}`
	if !strings.Contains(rec.Body.String(), want) {
		t.Errorf("devices = %s, want %s", rec.Body.String(), want)
	}
}

// A reload makes the agents anew while the page is read. Under -race this fails
// if the answer is taken from the agents themselves.
func TestHandleDevicesDuringReloads(t *testing.T) {
	server, _ := createTestServer(t)
	cfg := server.cfg.Config
	cfg.Devices[0].SNMPConfig = config.SNMPConfig{Community: "public"}

	done := make(chan struct{})
	var reading sync.WaitGroup
	reading.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				server.handleDevices(
					httptest.NewRecorder(),
					httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil),
				)
			}
		}
	})
	for range 50 {
		if err := server.currentStack().ReloadConfig(cfg); err != nil {
			t.Errorf("ReloadConfig() = %v", err)
		}
	}
	close(done)
	reading.Wait()
}

func TestHandleNeighbors(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/neighbors", nil)
	rec := httptest.NewRecorder()

	server.handleNeighbors(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleHistory(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/history", nil)
	rec := httptest.NewRecorder()

	server.handleHistory(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleInterfaces(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/interfaces", nil)
	rec := httptest.NewRecorder()

	server.handleInterfaces(rec, req)

	// May return OK or error depending on system interfaces
	if rec.Code != http.StatusOK && rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d or %d", rec.Code, http.StatusOK, http.StatusInternalServerError)
	}
}

// TestHandleInterfacesCarriesNoSessionState guards the fix for P1-8. The
// response used to carry current_interface, plus a per-NIC "current" flag,
// both derived from the process-wide selected session — so with two sessions
// running the answer depended on which one happened to be selected rather
// than on the caller. Which NIC a session runs on belongs to that session's
// summary in GET /api/v1/sessions.
func TestHandleInterfacesCarriesNoSessionState(t *testing.T) {
	server, _ := createTestServer(t)
	server.configMu.Lock()
	server.cfg.Interface = "eth0"
	server.configMu.Unlock()

	rec := httptest.NewRecorder()
	server.handleInterfaces(rec, httptest.NewRequest(http.MethodGet, "/api/v1/interfaces", nil))
	if rec.Code == http.StatusInternalServerError {
		t.Skip("pcap cannot list interfaces in this environment")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 {
		t.Errorf("response keys = %v, want only interfaces", slices.Sorted(maps.Keys(body)))
	}
	if _, found := body["current_interface"]; found {
		t.Error("response still reports current_interface, which names the selected session")
	}

	var ifaces []map[string]json.RawMessage
	if err := json.Unmarshal(body["interfaces"], &ifaces); err != nil {
		t.Fatal(err)
	}
	for index, iface := range ifaces {
		if _, found := iface["current"]; found {
			t.Errorf("interfaces[%d] still carries a current flag", index)
		}
	}
}

func TestHandleRuntime(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/runtime", nil)
	rec := httptest.NewRecorder()

	server.handleRuntime(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandleTopology(t *testing.T) {
	server, _ := createTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/topology", nil)
	rec := httptest.NewRecorder()

	server.handleTopology(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if _, ok := resp["nodes"]; !ok {
		t.Error("response missing 'nodes' field")
	}
	// Topology uses 'links' not 'edges'
	if _, ok := resp["links"]; !ok {
		t.Error("response missing 'links' field")
	}
}

func TestHandleConfig(t *testing.T) {
	server, tmpDir := createTestServer(t)
	configPath := filepath.Join(tmpDir, "config.yaml")
	err := os.WriteFile(configPath, []byte(`devices: []`), 0o600)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}
	server.cfg.ConfigPath = configPath

	t.Run("GET config", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
		rec := httptest.NewRecorder()

		server.handleConfig(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
		}
	})

	t.Run("invalid method", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/config", nil)
		rec := httptest.NewRecorder()

		server.handleConfig(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})
}

// With no scenario loaded, a config read or write is the same idle condition
// as every other runtime route, so it answers the same 503 — not a 400 that
// blames the request (#2192).
func TestHandleConfigIdleMatchesRuntimeRoutes(t *testing.T) {
	server, _ := createTestServer(t)
	server.cfg.ConfigPath = ""
	server.cfg.Stack = nil

	errorsRec := httptest.NewRecorder()
	server.handleErrors(errorsRec, httptest.NewRequest(http.MethodGet, "/api/v1/errors", nil))
	if errorsRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("idle /errors = %d, want %d", errorsRec.Code, http.StatusUnprocessableEntity)
	}

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			rec := httptest.NewRecorder()
			server.handleConfig(rec, httptest.NewRequest(method, "/api/v1/config",
				strings.NewReader(`{"content":"devices: []"}`)))
			if rec.Code != errorsRec.Code {
				t.Errorf("idle %s /config = %d, want %d: %s", method, rec.Code, errorsRec.Code, rec.Body.String())
			}
		})
	}
}

func TestHandleErrors(t *testing.T) {
	server, _ := createTestServer(t)

	t.Run("GET errors", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/errors", nil)
		rec := httptest.NewRecorder()

		server.handleErrors(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}
	})

	t.Run("DELETE all errors", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/api/v1/errors", nil)
		rec := httptest.NewRecorder()

		server.handleErrors(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
		}
	})
}

func TestHandleSimulation(t *testing.T) {
	server, _ := createTestServer(t)

	t.Run("GET simulation status without daemon", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/simulation", nil)
		rec := httptest.NewRecorder()

		admitted(server.handleSimulation)(rec, req)

		// No daemon behind the server: a precondition naming `niac daemon`.
		if body := decodeAPIError(t, rec); rec.Code != http.StatusUnprocessableEntity ||
			body.Code != apierr.Precondition || !strings.Contains(body.Hint, "niac daemon") {
			t.Errorf("got %d %+v, want 422 precondition naming niac daemon", rec.Code, body)
		}
	})
}

func TestCSRFProtection(t *testing.T) {
	server, _ := createTestServer(t)
	// #1257: per-session CSRF manager; mint the loopback-bypass
	// token so the "valid" subtest can present it.
	server.csrf = csrf.NewManager()
	t.Cleanup(server.csrf.Stop)
	validToken, err := server.csrf.Generate(csrf.SessionKey(""))
	if err != nil {
		t.Fatalf("mint CSRF: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	protected := csrf.Protect(server.csrf, errorFunc, handler)

	t.Run("GET request allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		rec := httptest.NewRecorder()

		protected(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("GET status = %d, want %d", rec.Code, http.StatusOK)
		}
	})

	t.Run("POST without CSRF token rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/test", nil)
		rec := httptest.NewRecorder()

		protected(rec, req)

		// Should be rejected due to missing CSRF token
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST without CSRF token status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})

	t.Run("POST with valid CSRF token allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Csrf-Token", validToken)
		rec := httptest.NewRecorder()

		protected(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("POST with valid CSRF token status = %d, want %d", rec.Code, http.StatusOK)
		}
	})

	t.Run("POST with invalid CSRF token rejected", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/test", bytes.NewReader([]byte(`{}`)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Csrf-Token", "wrong-token")
		rec := httptest.NewRecorder()

		protected(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("POST with invalid CSRF token status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})
}

// TestHostInterfacesPutsApprovedFirst: the picker leads with what the operator
// approved, keeps an approved interface whatever its name (feth0 is not an
// "en"/"eth" name), and still lists an approved interface the host lacks so
// the operator sees why it cannot be used.
func TestHostInterfacesPutsApprovedFirst(t *testing.T) {
	devices := []capture.PcapInterface{{Name: "en0"}, {Name: "feth0"}, {Name: "utun3"}, {Name: "lo0"}}
	policies := []AttachmentPolicy{
		{Interface: "feth0", Mode: "direct"},
		{Interface: "en16", Mode: "access", AccessVLAN: 200},
	}

	got := hostInterfaces(devices, policies, true)

	names := make([]string, 0, len(got))
	for _, entry := range got {
		names = append(names, entry.Name)
	}
	// Among the approved, one the host has comes before one it lacks.
	if want := []string{"feth0", "en16", "en0", "lo0"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	if got[1].Present || len(got[1].Approved) != 1 || got[1].Approved[0].AccessVLAN != 200 {
		t.Errorf("en16 = %+v, want approved access:200 and not present", got[1])
	}
	if !got[0].Present || len(got[0].Approved) != 1 || got[0].Approved[0].Mode != "direct" {
		t.Errorf("feth0 = %+v, want present and approved direct", got[0])
	}
	if got[2].Approved == nil || len(got[2].Approved) != 0 {
		t.Errorf("en0 approved = %#v, want an empty list", got[2].Approved)
	}
}

// A tester is cabled to a wired port, so wired interfaces lead, then Wi-Fi,
// then loopback, each by name; the kind comes from libpcap's flags.
func TestHostInterfacesPutsWiredBeforeWiFiBeforeLoopback(t *testing.T) {
	devices := []capture.PcapInterface{
		{Name: "lo0", Flags: 0x1},
		{Name: "en0", Flags: 0x8},
		{Name: "en7"},
		{Name: "en10"},
	}

	got := hostInterfaces(devices, nil, true)

	var order []string
	for _, entry := range got {
		order = append(order, entry.Name+":"+entry.Kind)
	}
	if want := []string{"en10:wired", "en7:wired", "en0:wireless", "lo0:loopback"}; !slices.Equal(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}
