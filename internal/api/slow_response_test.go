package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/api/ratelimit"
	"github.com/MustardSeedNetworks/niac-go/internal/api/tokenstore"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

// slowPreflightDaemon answers a preflight after the server's write timeout has
// passed, as a 300-device pack on a busy host does.
type slowPreflightDaemon struct {
	preflightDaemon

	delay time.Duration
}

func (d *slowPreflightDaemon) PreflightSimulation(req SimulationRequest) (fabric.Report, error) {
	time.Sleep(d.delay)
	return d.preflightDaemon.PreflightSimulation(req)
}

func (d *slowPreflightDaemon) SimulationAttachments(req SimulationRequest) (SimulationAttachments, error) {
	time.Sleep(d.delay)
	return d.preflightDaemon.SimulationAttachments(req)
}

func (d *slowPreflightDaemon) StartSimulation(req SimulationRequest) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.StartSimulation(req)
}

func (d *slowPreflightDaemon) StopSimulation(sessionID string) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.StopSimulation(sessionID)
}

func (d *slowPreflightDaemon) StopSavedSimulation(sessionID string) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.StopSavedSimulation(sessionID)
}

func (d *slowPreflightDaemon) ForgetSavedScenario(sessionID string) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.ForgetSavedScenario(sessionID)
}

func (d *slowPreflightDaemon) SessionScenario(sessionID string) (SessionScenario, error) {
	time.Sleep(d.delay)
	return d.preflightDaemon.SessionScenario(sessionID)
}

func (d *slowPreflightDaemon) SelectSimulation(sessionID string) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.SelectSimulation(sessionID)
}

func (d *slowPreflightDaemon) ForgetSavedSession(sessionID string) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.ForgetSavedSession(sessionID)
}

func (d *slowPreflightDaemon) PinAttachmentClient(sessionID string, pin AttachmentPin) error {
	time.Sleep(d.delay)
	return d.preflightDaemon.PinAttachmentClient(sessionID, pin)
}

// slowCaptureController starts a capture as late as slowPreflightDaemon answers.
type slowCaptureController struct {
	fakeCaptureController

	delay time.Duration
}

func (c slowCaptureController) StartCapture(req CaptureRequest) error {
	time.Sleep(c.delay)
	return c.fakeCaptureController.StartCapture(req)
}

// slowScenarioPaths are the scenario routes that may answer after the server's
// write timeout.
func slowScenarioPaths() []string {
	return []string{
		"/api/v1/simulation/preflight",
		"/api/v1/simulation/attachments",
		"/api/v1/simulation",
	}
}

// newSlowScenarioServer serves handler with the product's write timeout. It
// must run in a synctest bubble: on a real clock a loaded machine can spend a
// short timeout before the handler gets to extend it (G-38).
func newSlowScenarioServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ts := httptest.NewTestServer(t, handler)
	ts.EnableHTTP2 = true
	ts.Config.WriteTimeout = httpWriteTimeout * time.Second
	return ts
}

// postSlowScenario posts a scenario and returns the answer, failing the test if
// the connection was dropped instead.
func postSlowScenario(t *testing.T, ts *httptest.Server, url string, header http.Header) (*http.Response, string) {
	t.Helper()
	return sendSlow(t, ts, http.MethodPost, url, `{"interface":"eth0","configData":"devices: []\n"}`, header)
}

func sendSlow(
	t *testing.T, ts *httptest.Server, method, url, request string, header http.Header,
) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(request))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v (the response was cut off at the write timeout)", method, url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		t.Errorf("%s %s = %d: %s", method, url, resp.StatusCode, body)
	}
	return resp, string(body)
}

// A scenario request that outlasts the server's write timeout still gets its
// answer, instead of a dropped connection the browser reads as "unreachable".
func TestSlowScenarioRequestsOutlastTheWriteTimeout(t *testing.T) {
	for _, path := range slowScenarioPaths() {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server := &Server{daemon: &slowPreflightDaemon{delay: 2 * httpWriteTimeout * time.Second}}
				handler := map[string]http.HandlerFunc{
					"/api/v1/simulation/preflight":   admitted(server.handleSimulationPreflight),
					"/api/v1/simulation/attachments": admitted(server.handleSimulationAttachments),
					"/api/v1/simulation":             admitted(server.handleSimulationStart),
				}[path]
				postSlowScenario(t, newSlowScenarioServer(t, handler), "http://example.com"+path, http.Header{})
			})
		})
	}
}

// The same, through the registered routes (auth, CSRF, limiter and the
// registrar's own response wrapper) on TLS with HTTP/2, which is what the
// browser talks to: a wrapper that hid the connection would make the deadline
// silently unsettable.
func TestSlowScenarioRequestsOutlastTheWriteTimeoutThroughTheRoutes(t *testing.T) {
	for _, path := range slowScenarioPaths() {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, _, token := newTestServerWithAuth(t)
				server.daemon = &slowPreflightDaemon{delay: 2 * httpWriteTimeout * time.Second}
				server.writeLimiter = ratelimit.New(WriteRateLimit, WriteBurst)

				header := http.Header{}
				header.Set("Authorization", "Bearer "+token)
				header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
				resp, body := postSlowScenario(t, newSlowScenarioServer(t, server.apiHandler()),
					"https://example.com"+path, header)
				if resp.ProtoMajor != 2 {
					t.Errorf("POST %s spoke HTTP/%d, want 2", path, resp.ProtoMajor)
				}
				if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
					t.Errorf("POST %s = %d: %s", path, resp.StatusCode, body)
				}
			})
		})
	}
}

// A request that changes a session waits until the saved sessions are back
// after a restart. It still answers when that takes longer than the server's
// write timeout, instead of doing its work and dropping the connection.
func TestSessionChangesOutlastTheWriteTimeout(t *testing.T) {
	for _, tt := range []struct{ name, method, path, body string }{
		{"stop", http.MethodDelete, "/api/v1/simulation?sessionId=hospital", ""},
		{"stop by path", http.MethodDelete, "/api/v1/sessions/hospital", ""},
		{"select", http.MethodPut, "/api/v1/simulation", `{"sessionId":"hospital"}`},
		{"forget", http.MethodDelete, "/api/v1/simulation/recovery?sessionId=hospital", ""},
		{
			"pin", http.MethodPost, "/api/v1/sessions/hospital/pins",
			`{"mac":"00:c0:17:aa:bb:cc","device":"SW01","interface":"Gi1/0/20"}`,
		},
		{"capture", http.MethodPost, "/api/v1/capture", `{"interface":"eth0"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const delay = 2 * httpWriteTimeout * time.Second
				server, _, token := newTestServerWithAuth(t)
				server.SetTokens([]tokenstore.ScopedToken{{Value: token, Scope: tokenstore.ScopeAdmin}})
				server.daemon = &slowPreflightDaemon{delay: delay}
				server.captureController = slowCaptureController{delay: delay}
				server.simulations = serverWithSessions(map[string][]string{"hospital": {"SW01"}}).simulations
				server.writeLimiter = ratelimit.New(WriteRateLimit, WriteBurst)

				header := http.Header{}
				header.Set("Authorization", "Bearer "+token)
				header.Set("X-Csrf-Token", testCSRFToken(t, server, token))
				resp, body := sendSlow(t, newSlowScenarioServer(t, server.apiHandler()), tt.method,
					"https://example.com"+tt.path, tt.body, header)
				if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
					t.Errorf("%s %s = %d: %s", tt.method, tt.path, resp.StatusCode, body)
				}
			})
		})
	}
}
