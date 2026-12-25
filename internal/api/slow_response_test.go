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
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url,
		strings.NewReader(`{"interface":"eth0","configData":"devices: []\n"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v (the response was cut off at the write timeout)", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	if resp.StatusCode >= http.StatusInternalServerError {
		t.Errorf("POST %s = %d: %s", url, resp.StatusCode, body)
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
