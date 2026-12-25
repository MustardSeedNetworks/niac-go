package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/logging"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

const baseConfigYAML = `
devices:
  - name: core1
    mac: "00:11:22:33:44:55"
    ips: ["10.0.0.1"]
`

const updatedConfigYAML = `
devices:
  - name: core2
    mac: "00:11:22:33:44:55"
    ips: ["10.0.0.2"]
`

func mustLoadConfig(t *testing.T, data string) *config.Config {
	t.Helper()

	cfg, err := config.LoadYAMLBytes([]byte(data))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	return cfg
}

func newTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg := mustLoadConfig(t, baseConfigYAML)
	stack := protocols.NewStack(nil, cfg, logging.NewDebugConfig(0))
	tmpDir := t.TempDir()

	configPath := filepath.Join(tmpDir, "config.yaml")
	err := os.WriteFile(configPath, []byte(baseConfigYAML), 0o600)
	if err != nil {
		t.Fatalf("write config: %v", err)
	}

	server := &Server{
		cfg: ServerConfig{
			Stack:      stack,
			Config:     cfg,
			ConfigPath: configPath,
			Interface:  "lo0",
			Version:    "test",
			DataDir:    tmpDir,
		},
		logger:    slog.Default(),
		pcapCache: capture.NewCache(),
	}

	return server, configPath
}

func TestServerHandleConfigUpdateReloadsStack(t *testing.T) {
	server, configPath := newTestServer(t)

	var (
		applied    bool
		appliedCfg *config.Config
	)

	server.cfg.ApplyConfig = func(cfg *config.Config) error {
		applied = true
		appliedCfg = cfg

		return nil
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(
		http.MethodPut,
		"/api/v1/config",
		strings.NewReader(`{"content":`+strconvJSON(updatedConfigYAML)+`}`),
	)
	req.Header.Set("If-Match", anyRevision)

	server.handleConfig(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if !applied {
		t.Fatalf("expected applyConfig to be called")
	}

	if appliedCfg == nil || len(appliedCfg.Devices) == 0 || appliedCfg.Devices[0].Name != "core2" {
		t.Fatalf("config not applied: %#v", appliedCfg)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}

	if !strings.Contains(string(data), "core2") {
		t.Fatalf("expected written config to contain updated device, got %s", data)
	}
}

func TestServerHandleAlertsLifecycle(t *testing.T) {
	server, _ := newTestServer(t)

	// GET default
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var resp AlertConfig
	err := json.Unmarshal(rec.Body.Bytes(), &resp)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if resp.PacketsThreshold != 0 || resp.WebhookURL != "" {
		t.Fatalf("unexpected default alert config: %+v", resp)
	}

	// Update
	rec = httptest.NewRecorder()
	body := `{"packetsThreshold":12345,"webhookUrl":"https://hooks.example.com"}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(body))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on update, got %d: %s", rec.Code, rec.Body.String())
	}
	err = json.Unmarshal(rec.Body.Bytes(), &resp)
	if err != nil {
		t.Fatalf("decode updated: %v", err)
	}

	if resp.PacketsThreshold != 12345 || resp.WebhookURL != "https://hooks.example.com" {
		t.Fatalf("alert values not applied: %+v", resp)
	}
}

type stubReplay struct {
	state        ReplayState
	startReq     ReplayRequest
	stopCount    int
	startErr     error
	lastUploaded bool
}

func (s *stubReplay) Status() ReplayState {
	return s.state
}

func (s *stubReplay) Start(req ReplayRequest) (ReplayState, error) {
	if s.startErr != nil {
		return ReplayState{}, s.startErr
	}

	s.startReq = req
	s.lastUploaded = req.Uploaded
	s.state = ReplayState{
		Running:   true,
		File:      req.File,
		LoopMs:    req.LoopMs,
		Scale:     req.Scale,
		StartedAt: time.Now().UTC(),
	}

	return s.state, nil
}

func (s *stubReplay) Stop() (ReplayState, error) {
	s.stopCount++
	s.state.Running = false

	return s.state, nil
}

func TestServerHandleReplayRoutes(t *testing.T) {
	server, configPath := newTestServer(t)
	stub := &stubReplay{
		state: ReplayState{
			Running: false,
		},
	}
	server.cfg.Replay = stub

	// Use the same directory as the config so path validation passes.
	configDir := filepath.Dir(configPath)

	pcapPath := filepath.Join(configDir, "demo.pcap")
	err := os.WriteFile(pcapPath, []byte("pcap"), 0o600)
	if err != nil {
		t.Fatalf("write temp pcap: %v", err)
	}

	// GET status
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/replay", nil)
	admitted(server.handleReplay)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /replay expected 200, got %d", rec.Code)
	}

	// POST start
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(
		http.MethodPost,
		"/api/v1/replay",
		strings.NewReader(fmt.Sprintf(`{"file":%s,"loopMs":500}`, strconvJSON(pcapPath))),
	)
	admitted(server.handleReplay)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /replay expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if stub.startReq.File != pcapPath || stub.startReq.LoopMs != 500 {
		t.Fatalf("start request not captured: %+v", stub.startReq)
	}

	// DELETE stop
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/replay", nil)
	admitted(server.handleReplay)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /replay expected 200, got %d", rec.Code)
	}

	if stub.stopCount != 1 {
		t.Fatalf("expected stop to be called once, got %d", stub.stopCount)
	}
}

func TestServerHandleReplayUpload(t *testing.T) {
	server, _ := newTestServer(t)
	stub := &stubReplay{state: ReplayState{}}
	server.cfg.Replay = stub

	// Create a minimal valid PCAP file with magic number (0xd4c3b2a1 = little-endian microsecond)
	// PCAP header is 24 bytes minimum
	pcapData := []byte{
		0xd4, 0xc3, 0xb2, 0xa1, // Magic number (little-endian)
		0x02, 0x00, 0x04, 0x00, // Version 2.4
		0x00, 0x00, 0x00, 0x00, // Timezone offset
		0x00, 0x00, 0x00, 0x00, // Timestamp accuracy
		0xff, 0xff, 0x00, 0x00, // Snapshot length (65535)
		0x01, 0x00, 0x00, 0x00, // Link-layer header type (1 = Ethernet)
	}

	payload := map[string]string{
		"file": "uploaded.pcap",
		"data": base64.StdEncoding.EncodeToString(pcapData),
	}
	body, _ := json.Marshal(payload)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/replay", strings.NewReader(string(body)))
	admitted(server.handleReplay)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if !stub.lastUploaded {
		t.Fatalf("expected uploaded flag to propagate to replay manager")
	}

	if stub.startReq.File == "" {
		t.Fatalf("expected replay file to be rewritten for upload")
	}
}

func TestServerHandleFilesWalks(t *testing.T) {
	server, _ := newTestServer(t)
	includeDir := t.TempDir()

	walkPath := filepath.Join(includeDir, "router.walk")
	err := os.WriteFile(walkPath, []byte("walk"), 0o600)
	if err != nil {
		t.Fatalf("write walk: %v", err)
	}

	server.cfg.Config.IncludePath = includeDir

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files?kind=walks", nil)
	server.handleFiles(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var entries []FileEntry
	err = json.Unmarshal(rec.Body.Bytes(), &entries)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(entries) != 1 || entries[0].Path != walkPath {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestServerHandleFilesPcaps(t *testing.T) {
	server, configPath := newTestServer(t)
	baseDir := filepath.Dir(configPath)

	pcapPath := filepath.Join(baseDir, "capture.pcap")
	err := os.WriteFile(pcapPath, []byte("pcap"), 0o600)
	if err != nil {
		t.Fatalf("write pcap: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/files?kind=pcaps", nil)
	server.handleFiles(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var entries []FileEntry
	err = json.Unmarshal(rec.Body.Bytes(), &entries)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	found := false

	for _, e := range entries {
		if e.Path == pcapPath {
			found = true

			break
		}
	}

	if !found {
		t.Fatalf("pcap not listed: %+v", entries)
	}
}

func strconvJSON(s string) string {
	b, _ := json.Marshal(s)

	return string(b)
}
