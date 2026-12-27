package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/niac-go/internal/api/sse"
)

func newAlertTestServer(t *testing.T) *Server {
	t.Helper()
	server, _ := newTestServer(t)
	server.sseHub = sse.NewHub(sse.Config{})
	return server
}

func TestHandleAlertsGetDefault(t *testing.T) {
	server := newAlertTestServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/alerts", nil)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /alerts: status = %d, want %d", rec.Code, http.StatusOK)
	}

	var cfg AlertConfig
	if err := json.NewDecoder(rec.Body).Decode(&cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if cfg.PacketsThreshold != 0 {
		t.Errorf("PacketsThreshold = %d, want 0", cfg.PacketsThreshold)
	}
	if cfg.WebhookURL != "" {
		t.Errorf("WebhookURL = %q, want empty", cfg.WebhookURL)
	}
}

func TestHandleAlertsPutValid(t *testing.T) {
	server := newAlertTestServer(t)

	body := `{"packetsThreshold":5000,"webhookUrl":"https://hooks.example.com/alert"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(body))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /alerts: status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var cfg AlertConfig
	if err := json.NewDecoder(rec.Body).Decode(&cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if cfg.PacketsThreshold != 5000 {
		t.Errorf("PacketsThreshold = %d, want 5000", cfg.PacketsThreshold)
	}
	if cfg.WebhookURL != "https://hooks.example.com/alert" {
		t.Errorf("WebhookURL = %q, want %q", cfg.WebhookURL, "https://hooks.example.com/alert")
	}
}

func TestHandleAlertsPostValid(t *testing.T) {
	server := newAlertTestServer(t)

	body := `{"packetsThreshold":1000,"webhookUrl":"https://example.com/hook"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/alerts", strings.NewReader(body))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /alerts: status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestHandleAlertsInvalidMethod(t *testing.T) {
	server := newAlertTestServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/alerts", nil)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /alerts: status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleAlertsBadJSON(t *testing.T) {
	server := newAlertTestServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader("not json"))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("PUT /alerts bad json: status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestHandleAlertsValidationFailed(t *testing.T) {
	server := newAlertTestServer(t)

	// Use invalid webhook URL (private IP)
	body := `{"packetsThreshold":100,"webhookUrl":"http://192.168.1.1/hook"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/alerts", strings.NewReader(body))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))

	if rec.Code != http.StatusBadRequest {
		t.Errorf("PUT /alerts validation: status = %d, want %d: %s",
			rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestGetAlertConfigThreadSafe(t *testing.T) {
	server := &Server{
		alert:  AlertConfig{PacketsThreshold: 999, WebhookURL: "https://example.com"},
		logger: slog.Default(),
	}

	cfg := server.getAlertConfig()
	if cfg.PacketsThreshold != 999 {
		t.Errorf("PacketsThreshold = %d, want 999", cfg.PacketsThreshold)
	}
}

func TestUpdateAlertConfigRearmsTheAlert(t *testing.T) {
	server, _ := newTestServer(t)
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 100})
	server.evaluateAlertThreshold(150, 100, time.Now())

	server.updateAlertConfig(AlertConfig{PacketsThreshold: 200})

	server.alertMu.RLock()
	defer server.alertMu.RUnlock()
	if server.alertFiring || !server.lastAlertAt.IsZero() || server.lastAlert != 0 {
		t.Errorf("firing=%v lastAlertAt=%v lastAlert=%d after a new threshold, want a fresh alert",
			server.alertFiring, server.lastAlertAt, server.lastAlert)
	}
}

func TestUpdateAlertConfigIdempotent(_ *testing.T) {
	server := &Server{
		cfg:    ServerConfig{},
		logger: slog.Default(),
	}

	// Set and clear multiple times - should not panic
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 100})
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 200})
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 0})
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 0})
}

// startAlertServer runs a server on dataDir until the returned stop is called.
func startAlertServer(t *testing.T, dataDir string) (*Server, func()) {
	t.Helper()
	server := NewServer(ServerConfig{Addr: "127.0.0.1:0", CertDir: t.TempDir(), DataDir: dataDir})
	server.SetDaemonController(&nilDaemonController{})
	if err := server.Start(); err != nil {
		t.Fatalf("Start() = %v", err)
	}
	return server, func() {
		if err := server.Shutdown(t.Context()); err != nil {
			t.Errorf("Shutdown() = %v", err)
		}
	}
}

func callAlerts(server *Server, method, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/v1/alerts", strings.NewReader(body))
	req.Header.Set("If-Match", anyRevision)
	server.handleAlerts(rec, asEditor(req))
	return rec
}

func TestAlertPolicySurvivesRestart(t *testing.T) {
	dataDir := t.TempDir()
	const saved = `{"packetsThreshold":5000,"webhookUrl":"https://hooks.example.com/niac"}`

	server, stop := startAlertServer(t, dataDir)
	if rec := callAlerts(server, http.MethodPut, saved); rec.Code != http.StatusOK {
		t.Fatalf("PUT /alerts = %d: %s", rec.Code, rec.Body)
	}
	// A refused policy must not reach the disk either.
	refused := callAlerts(server, http.MethodPut, `{"webhookUrl":"http://127.0.0.1/x"}`)
	if refused.Code != http.StatusBadRequest {
		t.Fatalf("PUT /alerts with a private webhook = %d", refused.Code)
	}
	stop()

	restarted, stopRestarted := startAlertServer(t, dataDir)
	defer stopRestarted()
	rec := callAlerts(restarted, http.MethodGet, "")
	if got := strings.TrimSuffix(saved, "}"); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), got) {
		t.Errorf("GET /alerts after a restart = %d %s, want %s", rec.Code, rec.Body, saved)
	}

	info, err := os.Stat(filepath.Join(dataDir, alertPolicyName))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != alertPolicyMode {
		t.Errorf("mode = %v, want %v: the webhook address can hold a credential", info.Mode().Perm(), alertPolicyMode)
	}
}

func TestUnusableAlertPolicyIsReported(t *testing.T) {
	for name, content := range map[string]string{
		"damaged":         `{"format":1,"packetsThreshold":`,
		"no number":       `{"packetsThreshold":5}`,
		"a later version": `{"format":2,"rules":[]}`,
		"private webhook": `{"format":1,"packetsThreshold":5,"webhookUrl":"http://127.0.0.1/x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			dataDir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dataDir, alertPolicyName), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			server, stop := startAlertServer(t, dataDir)
			defer stop()

			if rec := callAlerts(server, http.MethodGet, ""); rec.Code != http.StatusInternalServerError ||
				!strings.Contains(rec.Body.String(), "could not be read") {
				t.Errorf("GET /alerts = %d %s, want the failure reported", rec.Code, rec.Body)
			}
			if got := server.getAlertConfig(); got != (AlertConfig{}) {
				t.Errorf("policy in force = %+v, want none", got)
			}
			if _, err := SavedAlertWebhook(dataDir); err == nil {
				t.Error("the support bundle is not told that the webhook is unknown")
			}
			saveOverUnusablePolicy(t, server, dataDir, content)
		})
	}
}

func saveOverUnusablePolicy(t *testing.T, server *Server, dataDir, content string) {
	t.Helper()
	if rec := callAlerts(server, http.MethodPut, `{"packetsThreshold":7}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT /alerts = %d: %s", rec.Code, rec.Body)
	}
	kept := setAside(t, filepath.Join(dataDir, alertPolicyName), content)
	if _, err := SavedAlertWebhook(dataDir); err == nil || !strings.Contains(err.Error(), kept) {
		t.Errorf("the support bundle is told %v, want the kept file", err)
	}
	if rec := callAlerts(server, http.MethodPut, `{"packetsThreshold":8}`); rec.Code != http.StatusOK {
		t.Fatalf("second PUT /alerts = %d: %s", rec.Code, rec.Body)
	}
	setAside(t, filepath.Join(dataDir, alertPolicyName), content) // and no second one
	if rec := callAlerts(server, http.MethodGet, ""); rec.Code != http.StatusOK {
		t.Errorf("GET /alerts after saving again = %d: %s", rec.Code, rec.Body)
	}
}

// setAside returns the only file NIAC set aside beside path, which has to hold content.
func setAside(t *testing.T, path, content string) string {
	t.Helper()
	asides, err := filepath.Glob(path + fileformat.UnreadMark + "*")
	if err != nil || len(asides) != 1 {
		t.Fatalf("set aside = %v, %v; want one file", asides, err)
	}
	if held, readErr := os.ReadFile(asides[0]); readErr != nil || string(held) != content {
		t.Errorf("%s = %q, %v; want %q", asides[0], held, readErr, content)
	}
	return asides[0]
}

func TestAlertPolicyThatCannotBeSavedIsNotApplied(t *testing.T) {
	server, _ := newTestServer(t)
	server.updateAlertConfig(AlertConfig{PacketsThreshold: 1})
	server.cfg.DataDir = filepath.Join(t.TempDir(), "gone")

	if rec := callAlerts(server, http.MethodPut, `{"packetsThreshold":7}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("PUT /alerts = %d: %s", rec.Code, rec.Body)
	}
	if got := server.getAlertConfig().PacketsThreshold; got != 1 {
		t.Errorf("threshold in force = %d after a failed save, want 1", got)
	}
}
